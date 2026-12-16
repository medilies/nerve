package app_test

import (
	"strings"
	"testing"

	"github.com/medilies/nerve/internal/brain/app"
	"github.com/medilies/nerve/internal/brain/domain"
)

// A line that needs action ends with the commands that resolve it.

func TestStatusEndsAWaitingCheckoutWithTheSyncThatResolvesIt(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	contains(t, r, "checkout /w/app (acme/app): never synced; 2 changes wait: nerve sync --here")
}

func TestStatusOfAnotherProjectsCheckoutEndsWithAFullSync(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.listed("acme/other", "/w/other")
	r := &recorder{}

	e.must(r, e.app.Status(app.ProjectRef{Dir: "/w/app", Project: "acme/other"}, r))

	contains(t, r, "checkout /w/other (acme/other): never synced; 2 changes wait: nerve sync")
}

func TestStatusEndsABrainWithWorkNotPushedWithPush(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.state = "1 commit not pushed"
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	contains(t, r, "brain    /brain (1 commit not pushed): nerve push")
}

func TestStatusDoesNotListWhatIsLinkedAsItShouldBe(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("go-stack")
	e.listed("acme/app", "/w/app").Skills = []string{"go-stack"}
	e.must(e.sync("/w/app", app.SyncOptions{}))
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	if strings.Contains(r.String(), "linked as") {
		t.Errorf("status lists links in order:\n%s", r)
	}
}

func TestDriftEndsWithTheCommandsThatKeepOrDropIt(t *testing.T) {
	for _, c := range []struct {
		name  string
		drift func(settings map[string]any)
		want  string
	}{
		{"a value changed", func(s map[string]any) { s["model"] = "sonnet" },
			`model is "sonnet" here, "opus" in the Brain: keep it with nerve setting set model sonnet, or drop all drift here with nerve sync --here`},
		{"a value that reads as JSON", func(s map[string]any) { s["model"] = "true" },
			`keep it with nerve setting set model '"true"', or`},
		{"a key removed", func(s map[string]any) { delete(s, "model") },
			`keep it with nerve setting rm model, or`},
		{"an item removed", func(s map[string]any) { s["permissions"] = map[string]any{"allow": []any{}} },
			`keep it with nerve setting rm permissions.allow=Read, or`},
		{"a value that starts with -", func(s map[string]any) { s["model"] = "-x" },
			`keep it with nerve setting set -- model -x, or`},
	} {
		e := newEnv(t)
		e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus", "permissions": map[string]any{"allow": []any{"Read"}}}
		e.must(e.sync("/w/app", app.SyncOptions{}))
		c.drift(e.trees.settings["/w/app/.claude/settings.local.json"])
		r := &recorder{}

		e.must(r, e.app.Status(target("/w/app"), r))

		if !strings.Contains(r.String(), c.want) {
			t.Errorf("%s: events lack %q:\n%s", c.name, c.want, r)
		}
	}
}

func TestDriftOfARemovedKeyIsKeptByRemovingItFromTheProject(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.must(e.sync("/w/app", app.SyncOptions{}))
	delete(e.settings("/w/app"), "model")
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	contains(t, r, `keep it with nerve setting rm model, or`)
}

func TestDriftInAnotherCheckoutNamesItsProject(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.listed("acme/other", "/w/other").Settings = map[string]any{"model": "opus"}
	e.must(e.sync("/w/app", app.SyncOptions{}))
	e.settings("/w/other")["model"] = "sonnet"
	r := &recorder{}

	e.must(r, e.app.Status(app.ProjectRef{Dir: "/w/app", Project: "acme/other"}, r))

	contains(t, r, "keep it with nerve setting set --project acme/other model sonnet, or drop all its drift by running nerve sync --here in it")
}

func TestDriftOfWhatNerveWritesForAPluginOffersTheDropOnly(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Plugins = []string{"x@y"}
	e.must(e.sync("/w/app", app.SyncOptions{}))
	e.settings("/w/app")["enabledPlugins"] = map[string]any{"x@y": false}
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	contains(t, r, `enabledPlugins.x@y is false here, true in the Brain: drop all drift here with nerve sync --here`)
	if strings.Contains(r.String(), "keep it") {
		t.Errorf("a keep fix for a plugin's setting:\n%s", r)
	}
}

func TestStatusOffersAPushOnlyForWorkNotPushed(t *testing.T) {
	for state, fix := range map[string]bool{
		"uncommitted changes":                       true,
		"2 commits not pushed":                      true,
		"no commits yet":                            false,
		"cannot count the commits not pushed: oops": false,
	} {
		e := newEnv(t)
		e.listed("acme/app", "/w/app")
		e.brain.state = state
		r := &recorder{}

		e.must(r, e.app.Status(target("/w/app"), r))

		if got := strings.Contains(r.String(), "): nerve push"); got != fix {
			t.Errorf("%s: push offered %v:\n%s", state, got, r)
		}
	}
}

func TestStatusSaysACheckoutIsInStepWhenNothingWaits(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.listed("acme/other", "/w/other")
	e.must(e.sync("/w/app", app.SyncOptions{}))
	e.brain.head = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" // a push for another project
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	contains(t, r, "checkout /w/app (acme/app): synced at aaaaaaa, in step with the Brain")
	if strings.Contains(r.String(), "behind") {
		t.Errorf("a checkout with nothing waiting is behind:\n%s", r)
	}
}

func TestStatusSaysACheckoutIsBehindWhenChangesWait(t *testing.T) {
	e := newEnv(t)
	p := e.listed("acme/app", "/w/app")
	e.must(e.sync("/w/app", app.SyncOptions{}))
	p.Settings = map[string]any{"model": "opus"}
	e.brain.head = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	contains(t, r, "checkout /w/app (acme/app): synced at aaaaaaa, behind the Brain at bbbbbbb; 1 change waits: nerve sync --here")
}

func TestChangedSkillNamesItsFolderAtTheTip(t *testing.T) {
	e := newEnv(t)
	e.brain.m.Sources = []domain.Source{{Repo: "acme/up", SHA: pinA, Skills: []string{"grilling"}}}
	e.sources.tips["acme/up"] = pinB
	e.sources.skills["acme/up@"+pinB+"/grilling"] = domain.Skill{}
	e.sources.files["acme/up@"+pinB+"/grilling"] = []app.FileChange{{Path: "SKILL.md", Added: 1}}
	r := &recorder{}

	e.must(r, e.app.Update("/w", "", false, true, r))

	contains(t, r, "changed  skill grilling: SKILL.md +1 -0 (at /cache/acme/up/"+pinB+"/grilling)")
}
