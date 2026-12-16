package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/medilies/nerve/internal/brain/app"
	"github.com/medilies/nerve/internal/brain/domain"
)

func TestAddProjectListsTheCheckoutAndRecordsNoneOfItsSettings(t *testing.T) {
	e := newEnv(t)
	e.checkout("/w/app")
	e.trees.settings["/w/app/.claude/settings.local.json"] = map[string]any{"model": "opus", "env": map[string]any{"TOKEN": "x"}}
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/app/src", "acme/app", r))

	if got := e.project("acme/app"); got == nil || got.Settings != nil {
		t.Errorf("project is %+v, want an empty entry", got)
	}
	if got := e.machine.machine.Checkouts; len(got) != 1 || got[0] != (domain.Checkout{Path: "/w/app", Project: "acme/app"}) {
		t.Errorf("checkouts are %v", got)
	}
	if got := e.settings("/w/app"); got["model"] != "opus" || got["env"] == nil {
		t.Errorf("settings are %s, want the checkout's own kept", jsonText(got))
	}
	contains(t, r,
		"project  acme/app: added to brain.json",
		"checkout /w/app (acme/app): listed")
}

func TestRemovingAProjectKeepsTheSettingsItsCheckoutHadBefore(t *testing.T) {
	e := newEnv(t)
	e.checkout("/w/app")
	e.trees.settings["/w/app/.claude/settings.local.json"] = map[string]any{"model": "opus", "env": map[string]any{"TOKEN": "x"}}
	e.must(&recorder{}, e.app.AddProject("/w/app", "acme/app", &recorder{}))
	if _, err := e.sync("/w/app", app.SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	if got := jsonText(e.settings("/w/app")); got != `{"env":{"TOKEN":"x"},"model":"opus"}` {
		t.Errorf("settings are %s, want the checkout's own kept", got)
	}
}

func TestAddProjectFromAWorktreeListsTheWorktree(t *testing.T) {
	e := newEnv(t)
	e.worktree("/w/app-feature", "/w/app")
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/app-feature", "acme/app", r))

	if got := e.machine.machine.Checkouts[0].Path; got != "/w/app-feature" {
		t.Errorf("listed %s, want the worktree", got)
	}
}

func TestAddProjectWithNoNameInAListedCheckoutSaysSoAndSyncsIt(t *testing.T) {
	e := newEnv(t)
	e.listed("me/alone", "/w/alone") // named by hand: no origin
	e.listed("acme/old", "/w/moved")
	e.trees.origins["/w/moved/.git"] = "git@github.com:acme/new.git" // its repo renamed since

	for dir, project := range map[string]string{"/w/alone": "me/alone", "/w/moved": "acme/old"} {
		r := &recorder{}
		e.must(r, e.app.AddProject(dir, "", r))
		contains(t, r, "checkout "+dir+" ("+project+"): already listed", "synced   "+project+" at aaaaaaa in "+dir)
	}
	if e.brain.saves != 0 || e.project("acme/new") != nil {
		t.Errorf("the Brain changed: %d saves, projects %v", e.brain.saves, e.brain.m.Projects)
	}
}

func TestAddProjectJoinsAnExistingOneOrRefuses(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.checkout("/w/app2")
	e.checkout("/w/app3")
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/app2", "acme/app", r))

	contains(t, r, "project  acme/app: already in the Brain: this checkout joins it")
	if e.brain.saves != 0 {
		t.Errorf("joining a project changed the Brain")
	}
	for _, c := range []struct{ dir, name, want string }{
		{"/w/app", "acme/app", "already listed"},
		{"/w/app", "acme/other", "/w/app is listed as project acme/app"},
		{"/w/app3", "Acme/App", "must be <owner>/<repo> in lowercase"},
		{"/w/app3", "app", "must be <owner>/<repo> in lowercase"},
		{"/w/app3", "acme/..", "must be <owner>/<repo> in lowercase"},
		{"/w/app3", "-a/b", "must be <owner>/<repo> in lowercase"},
	} {
		name, want := c.name, c.want
		r := &recorder{}
		err := e.app.AddProject(c.dir, name, r)
		if !strings.Contains(r.String()+errText(err), want) {
			t.Errorf("adding %s: got %v\n%s", name, err, r)
		}
	}
	if err := e.app.AddProject("/elsewhere", "x", &recorder{}); err == nil || !strings.Contains(err.Error(), "git finds no working tree: fatal: not a git repository") {
		t.Errorf("got %v outside a repo", err)
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestListProjectsShowsEachCheckoutsSyncState(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Skills = []string{"a", "b"}
	e.machine.machine.Checkouts = append(e.machine.machine.Checkouts, domain.Checkout{Path: "/w/gone", Project: "acme/gone"})
	e.machine.states["/w/app"] = domain.TreeState{Path: "/w/app", Commit: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Links: map[string]domain.Link{"x": {Kind: "skill", Name: "a"}}}
	r := &recorder{}

	e.must(r, e.app.ListProjects(r))

	contains(t, r,
		"project  acme/app: 2 skills",
		"checkout /w/app (acme/app): synced at bbbbbbb, behind the Brain at aaaaaaa",
		"checkout /w/gone (acme/gone): its project left the Brain: sync cleans it")
}

func TestRemoveProjectCleansItsTreesAndDropsIt(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("go-stack")
	p := e.listed("acme/app", "/w/app")
	p.Skills, p.Settings = []string{"go-stack"}, map[string]any{"model": "opus"}
	e.listed("acme/other", "/w/other")
	e.must(e.sync("/w", appSyncAll()))
	r := &recorder{}

	e.must(r, e.app.RemoveProject("acme/app", r))

	if _, ok := e.brain.m.Projects["acme/app"]; ok {
		t.Errorf("the project is still in the Brain")
	}
	if len(e.machine.machine.Checkouts) != 1 || jsonText(e.settings("/w/app")) != "{}" {
		t.Errorf("checkouts %v, settings %v", e.machine.machine.Checkouts, e.settings("/w/app"))
	}
	for link := range e.trees.links {
		if strings.HasPrefix(link, "/w/app/") {
			t.Errorf("%s is left", link)
		}
	}
	if got := e.trees.excludes["/w/app"]; got != nil {
		t.Errorf("the exclude block is left: %v", got)
	}
	if _, ok := e.trees.links["/w/other/.claude/skills/nerve"]; !ok {
		t.Errorf("another project was cleaned")
	}
	contains(t, r, "cleaned  /w/app: project acme/app removed", "project  acme/app: dropped from brain.json")
	if err := e.app.RemoveProject("acme/app", &recorder{}); err == nil {
		t.Errorf("removing it again passed")
	}
}

func TestRemoveProjectLeavesTheFoldersAndTheSettingsFileItLeftEmpty(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("go-stack")
	e.listed("acme/app", "/w/app").Skills = []string{"go-stack"}
	e.must(e.sync("/w/app", app.SyncOptions{}))

	r := e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	for _, dir := range []string{"/w/app/.claude/skills", "/w/app/.claude"} {
		if !e.trees.dirs[dir] {
			t.Errorf("%s is gone: nerve never deletes a folder left empty", dir)
		}
	}
	if jsonText(e.settings("/w/app")) != "{}" {
		t.Errorf("want settings.local.json kept as {}, never deleted")
	}
	if strings.Contains(r.String(), "removed  /w/app/.claude/skills\n") {
		t.Errorf("reported a folder removed:\n%s", r)
	}
}

func TestInitNamesTheBrainOnce(t *testing.T) {
	e := newEnv(t)
	e.machine.missing = true
	r := &recorder{}

	e.trees.dirs["/brain/.git"] = true
	e.must(r, e.app.Init(r))

	if e.machine.machine.Brain != "/brain" {
		t.Errorf("machine names %q", e.machine.machine.Brain)
	}
	if err := e.app.Init(&recorder{}); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Errorf("got %v", err)
	}
}

func TestInitRefusesABrainThatIsNotAGitRepo(t *testing.T) {
	e := newEnv(t)
	e.machine.missing = true

	err := e.app.Init(&recorder{})

	if err == nil || !strings.Contains(err.Error(), "/brain is not a git repo") {
		t.Errorf("got %v", err)
	}
	if !e.machine.missing {
		t.Errorf("init wrote the machine file")
	}
}

func TestRemovingAProjectWhoseBrainSaveFailsKeepsItsCheckoutListed(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.must(e.sync("/w/app", app.SyncOptions{}))
	e.brain.failSaves = 1

	if err := e.app.RemoveProject("acme/app", &recorder{}); err == nil {
		t.Fatal("remove passed")
	}

	if got := e.machine.machine.Checkouts; len(got) != 1 {
		t.Errorf("checkouts are %v, want /w/app kept while app is in the Brain", got)
	}
}

func TestRemoveProjectRefusesANameThatIsAPath(t *testing.T) {
	e := newEnv(t)

	err := e.app.RemoveProject("../../victim", &recorder{})

	if want := `no project "../../victim" here or in the Brain`; err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestRemovingAProjectFromAMovedCheckoutNeverSyncedTakesOutWhatNerveMade(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("go-stack")
	e.listed("acme/app", "/w/old").Skills = []string{"go-stack"}
	e.must(e.sync("/w/old", app.SyncOptions{}))
	links, settings := e.trees.links, e.settings("/w/old") // as moved, with .git, to /w/new
	e.trees.links = map[string]string{}
	for p, target := range links {
		e.trees.links[strings.Replace(p, "/w/old", "/w/new", 1)] = target
	}
	settings["outputStyle"] = "terse" // the user's own
	e.trees.settings["/w/new/.claude/settings.local.json"] = settings
	e.checkout("/w/new")
	e.machine.machine.Checkouts = []domain.Checkout{{Path: "/w/new", Project: "acme/app"}}

	e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	if len(e.trees.links) > 0 || jsonText(e.settings("/w/new")) != `{"outputStyle":"terse"}` {
		t.Errorf("links %v, settings %s: want only the user's own left", e.trees.links, jsonText(e.settings("/w/new")))
	}
}

func TestRemovingAProjectFromAMovedCheckoutSyncedSinceTakesOutWhatNerveMade(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("go-stack")
	e.listed("acme/app", "/w/old").Skills = []string{"go-stack"}
	e.project("acme/app").Settings = map[string]any{"model": "opus"}
	e.must(e.sync("/w/old", app.SyncOptions{}))
	links, settings := e.trees.links, e.settings("/w/old") // as moved, with .git, to /w/new
	e.trees.links = map[string]string{}
	for p, target := range links {
		e.trees.links[strings.Replace(p, "/w/old", "/w/new", 1)] = target
	}
	settings["outputStyle"] = "terse" // the user's own
	e.trees.settings["/w/new/.claude/settings.local.json"] = settings
	e.checkout("/w/new")
	e.machine.machine.Checkouts = []domain.Checkout{{Path: "/w/new", Project: "acme/app"}}
	e.must(e.sync("/w/new", app.SyncOptions{}))

	e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	if len(e.trees.links) > 0 || jsonText(e.settings("/w/new")) != `{"outputStyle":"terse"}` {
		t.Errorf("links %v, settings %s: want only the user's own left", e.trees.links, jsonText(e.settings("/w/new")))
	}
}

func TestRemovingAProjectTakesOutWhatItsCheckoutHadAsTheBrainSetsIt(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus", "permissions": map[string]any{"allow": []any{"Read", "Edit"}}}
	e.trees.settings["/w/app/.claude/settings.local.json"] = map[string]any{"model": "opus", "permissions": map[string]any{"allow": []any{"Read"}}}
	if _, err := e.sync("/w/app", app.SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	if got := jsonText(e.settings("/w/app")); got != `{}` {
		t.Errorf("settings are %s, want what the Brain set taken out, since the Brain sets it", got)
	}
}

func TestRemovingAProjectNeverSyncedLeavesItsCheckoutsSettings(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.trees.settings["/w/app/.claude/settings.local.json"] = map[string]any{"model": "opus"}

	e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	if got := jsonText(e.settings("/w/app")); got != `{"model":"opus"}` {
		t.Errorf("settings are %s, want the file nerve never wrote left as it is", got)
	}
}

func TestAddProjectWhoseBrainSaveFailsListsNothing(t *testing.T) {
	e := newEnv(t)
	e.checkout("/w/app")
	e.brain.failSaves = 1
	r := &recorder{}

	if err := e.app.AddProject("/w/app", "acme/app", r); err == nil {
		t.Fatal("add passed")
	}

	if len(e.machine.machine.Checkouts) > 0 || len(r.events) > 0 {
		t.Errorf("checkouts %v, events:\n%s", e.machine.machine.Checkouts, r)
	}
}

func TestAddProjectWhoseMachineSaveFailsJoinsTheBrainsEntryOnARetry(t *testing.T) {
	e := newEnv(t)
	e.checkout("/w/app")
	e.machine.fail["Save"] = errors.New("config.json: read-only")
	if err := e.app.AddProject("/w/app", "acme/app", &recorder{}); err == nil {
		t.Fatal("add passed")
	}
	delete(e.machine.fail, "Save")
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/app", "acme/app", r))

	contains(t, r, "project  acme/app: already in the Brain: this checkout joins it")
	if len(e.machine.machine.Checkouts) != 1 {
		t.Errorf("checkouts are %v", e.machine.machine.Checkouts)
	}
}

func TestRemoveProjectCleansACheckoutWhoseStateItCannotRead(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("mine")
	e.listed("acme/app", "/w/app").Skills = []string{"mine"}
	e.listedWorktree("/w/app-feature", "/w/app")
	e.must(e.sync("/w", app.SyncOptions{}))
	e.machine.unreadable["/w/app-feature"] = true
	r := &recorder{}

	e.must(r, e.app.RemoveProject("acme/app", r))

	for link := range e.trees.links {
		t.Errorf("%s is left", link)
	}
	contains(t, r, "problem  /w/app-feature: nerve cannot read its state", "cleaned  /w/app-feature: project acme/app removed")
}

func TestRemoveProjectKeepsASettingsFileTheCheckoutHadEmpty(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.trees.settings["/w/app/.claude/settings.local.json"] = map[string]any{}
	e.must(e.sync("/w/app", app.SyncOptions{}))

	e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	if got, ok := e.trees.settings["/w/app/.claude/settings.local.json"]; !ok || len(got) > 0 {
		t.Errorf("settings are %v, want the checkout's own {} kept", got)
	}
}

func TestRemoveProjectChecksEveryCheckoutBeforeCleaningAny(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("go-stack")
	e.listed("acme/app", "/w/a").Skills = []string{"go-stack"}
	e.checkout("/w/b")
	e.machine.machine.Checkouts = append(e.machine.machine.Checkouts, domain.Checkout{Path: "/w/b", Project: "acme/app"})
	e.must(e.sync("/w", app.SyncOptions{}))
	e.trees.links["/w/b/.claude"] = "/elsewhere"

	err := e.app.RemoveProject("acme/app", &recorder{})

	if err == nil || !strings.Contains(err.Error(), "/w/b: .claude is a link") {
		t.Errorf("got %v", err)
	}
	if _, ok := e.trees.links["/w/a/.claude/skills/go-stack"]; !ok {
		t.Errorf("cleaned /w/a before refusing /w/b")
	}
}

func TestRemoveProjectWhosePushFailsLeavesItsCheckoutsAsTheyAre(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("go-stack")
	e.listed("acme/app", "/w/app").Skills = []string{"go-stack"}
	e.must(e.sync("/w/app", app.SyncOptions{}))
	e.brain.manifestPushErr = errors.New("git push: rejected")

	if err := e.app.RemoveProject("acme/app", &recorder{}); err == nil {
		t.Fatal("no error")
	}

	if _, ok := e.trees.links["/w/app/.claude/skills/go-stack"]; !ok || len(e.machine.machine.Checkouts) != 1 {
		t.Errorf("cleaned a checkout of a project still on the remote: links %v", e.trees.links)
	}
}

func TestRemoveProjectTakesNoLinkOfACheckoutNerveNeverSynced(t *testing.T) {
	e := newEnv(t)
	e.ownSkill("mine")
	e.listed("acme/app", "/w/app")
	e.trees.links["/w/app/.claude/skills/mine"] = "/brain/skills/mine" // made by hand
	e.trees.dirs["/w/app/.claude/skills"] = true

	e.must(&recorder{}, e.app.RemoveProject("acme/app", &recorder{}))

	if _, ok := e.trees.links["/w/app/.claude/skills/mine"]; !ok {
		t.Errorf("removed a link the user made")
	}
}

func TestRemoveProjectRefusesADamagedExcludeBlockBeforePushing(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.must(e.sync("/w/app", app.SyncOptions{}))
	e.trees.damaged["/w/app"] = true

	err := e.app.RemoveProject("acme/app", &recorder{})

	if err == nil || !strings.Contains(err.Error(), "damaged") || len(e.brain.manifestPushes) > 0 {
		t.Errorf("got %v, pushed %q", err, e.brain.manifestPushes)
	}
}

func TestAddProjectWithNoNameNamesItAfterItsOriginRemote(t *testing.T) {
	e := newEnv(t)
	e.cloned("/w/work", "git@github.com:Acme/Billing.git")
	e.worktree("/w/work-feature", "/w/work")
	e.cloned("/w/elsewhere", "https://github.com/acme/billing")
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/work", "", r))
	e.must(r, e.app.AddProject("/w/work-feature", "", r))
	e.must(r, e.app.AddProject("/w/elsewhere/src", "", r))

	if len(e.brain.m.Projects) != 1 || e.project("acme/billing") == nil {
		t.Errorf("projects are %v, want acme/billing alone", e.brain.m.Projects)
	}
	contains(t, r,
		"project  acme/billing: added to brain.json",
		"checkout /w/work-feature (acme/billing): listed",
		"checkout /w/elsewhere (acme/billing): listed")
}

func TestAddProjectWithNoNameAsksForOneWhenItsRepoHasNoOriginRemote(t *testing.T) {
	e := newEnv(t)
	e.checkout("/w/billing")

	err := e.app.AddProject("/w/billing", "", &recorder{})

	if want := "/w/billing has no origin remote to name its project after: name it, as in nerve project add <owner>/<repo>"; err == nil || err.Error() != want {
		t.Errorf("err is %v, want %s", err, want)
	}
	if len(e.brain.m.Projects) > 0 || e.brain.saves > 0 || len(e.brain.manifestPushes) > 0 {
		t.Errorf("projects are %v after %d saves and pushes %v, want none", e.brain.m.Projects, e.brain.saves, e.brain.manifestPushes)
	}
}

func TestAddProjectWithNoNameAsksForOneWhenItsOriginNamesNoOwnerAndRepo(t *testing.T) {
	e := newEnv(t)
	e.cloned("/w/billing", "https://me:secret@example.org/billing.git")

	err := e.app.AddProject("/w/billing", "", &recorder{})

	if want := "the origin remote of /w/billing names no <owner>/<repo>: name the project, as in nerve project add <owner>/<repo>"; err == nil || err.Error() != want {
		t.Errorf("err is %v, want %s", err, want)
	}
	if len(e.brain.m.Projects) > 0 {
		t.Errorf("projects are %v, want none", e.brain.m.Projects)
	}
}

func TestAddProjectTakesTheNameGivenOverItsOriginRemote(t *testing.T) {
	e := newEnv(t)
	e.cloned("/w/fork", "git@github.com:me/billing.git")
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/fork", "acme/billing", r))

	if e.project("acme/billing") == nil {
		t.Errorf("projects are %v, want acme/billing", e.brain.m.Projects)
	}
}

func TestAddProjectSyncsTheCheckout(t *testing.T) {
	e := newEnv(t)
	e.checkout("/w/app")
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/app", "acme/app", r))

	if _, ok := e.trees.links["/w/app/.claude/skills/nerve"]; !ok {
		t.Errorf("links are %v, want the nerve skill", e.trees.links)
	}
	contains(t, r, "checkout /w/app (acme/app): listed")
}

func TestAddProjectRefusesACheckoutSyncWouldRefuseAndChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.checkout("/w/app")
	e.trees.unignored["/w/app"] = true

	err := e.app.AddProject("/w/app", "acme/app", &recorder{})

	if err == nil {
		t.Fatal("project add listed a checkout sync refuses")
	}
	if len(e.brain.m.Projects) > 0 || len(e.machine.machine.Checkouts) > 0 {
		t.Errorf("projects %v, checkouts %v: want none", e.brain.m.Projects, e.machine.machine.Checkouts)
	}
}

func TestAddProjectOnAListedCheckoutSyncsItAgain(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	r := &recorder{}

	e.must(r, e.app.AddProject("/w/app", "acme/app", r))

	contains(t, r, "checkout /w/app (acme/app): already listed", "synced   acme/app at aaaaaaa in /w/app")
}
