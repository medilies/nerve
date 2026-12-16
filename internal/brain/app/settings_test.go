package app_test

import (
	"strings"
	"testing"

	"github.com/medilies/nerve/internal/brain/app"
)

func TestSetSettingInTheProjectOrTheUserSettings(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	r := &recorder{}

	e.must(r, e.app.SetSetting(target("/w/app"), "permissions.deny", []any{"Cron"}, r))
	e.must(r, e.app.SetSetting(userAt("/w/app"), "model", "opus", r))

	if got := jsonText(e.project("acme/app").Settings); got != `{"permissions":{"deny":["Cron"]}}` {
		t.Errorf("project settings are %s", got)
	}
	if got := jsonText(e.brain.m.UserSettings); got != `{"model":"opus"}` {
		t.Errorf("user settings are %s", got)
	}
	contains(t, r, `set      brain.json (project acme/app): permissions.deny = ["Cron"]`, `set      brain.json (user settings): model = "opus"`)
}

func TestSetSettingRefusesASettingNoListAllows(t *testing.T) {
	for _, user := range []bool{false, true} {
		e := newEnv(t)
		e.listed("acme/app", "/w/app")
		r := &recorder{}

		err := e.app.SetSetting(app.ProjectRef{Dir: "/w/app", User: user}, "statusLine.command", "~/bin/line", r)

		file := ".claude/settings.local.json"
		if user {
			file = "~/.claude/settings.json"
		}
		want := "statusLine.command is not an allowed setting: run nerve allow add statusLine.command, or write it in " + file + " yourself, where nerve keeps it as a personal setting"
		if err == nil || err.Error() != want || e.brain.saves != 0 || len(r.events) > 0 {
			t.Errorf("user %v: got %v, %d saves, events:\n%s", user, err, e.brain.saves, r)
		}
	}
}

func TestSetSettingPutsAnAllowedSettingInTheBrain(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.m.AllowedSettings = []string{"statusLine"}

	e.must(&recorder{}, e.app.SetSetting(target("/w/app"), "statusLine.command", "~/bin/line", &recorder{}))

	if got := jsonText(e.project("acme/app").Settings); got != `{"statusLine":{"command":"~/bin/line"}}` {
		t.Errorf("project settings are %s", got)
	}
}

func TestSetSettingReportsTheObjectItSets(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	r := &recorder{}

	e.must(r, e.app.SetSetting(target("/w/app"), "permissions", map[string]any{"defaultMode": "plan"}, r))

	contains(t, r, `set      brain.json (project acme/app): permissions = {"defaultMode":"plan"}`)
}

func TestSetSettingRefusesWhatBrainTomlCannotHold(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	for _, c := range []struct {
		key  string
		v    any
		want string
	}{
		{"model.", "x", "must be keys joined by dots"},
		{"a..b", "x", "must be keys joined by dots"},
		{"foo", nil, "foo cannot hold null: to remove a setting, use setting rm"},
		{"foo", []any{"a", nil}, "cannot hold null"},
	} {
		err := e.app.SetSetting(target("/w/app"), c.key, c.v, &recorder{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s = %v: got %v, want %q", c.key, c.v, err, c.want)
		}
	}
	if e.brain.saves != 0 {
		t.Errorf("a refused setting changed the Brain")
	}
}

func TestSetSettingTakesAQuotedKeyWithDots(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.m.AllowedSettings = []string{"extraKnownMarketplaces"}
	r := &recorder{}

	e.must(r, e.app.SetSetting(target("/w/app"), `extraKnownMarketplaces."acme.tools"`, true, r))

	if got := jsonText(e.project("acme/app").Settings); got != `{"extraKnownMarketplaces":{"acme.tools":true}}` {
		t.Errorf("project settings are %s", got)
	}
	e.must(r, e.app.RemoveSetting(target("/w/app"), `extraKnownMarketplaces."acme.tools"`, r))
	if e.project("acme/app").Settings != nil {
		t.Errorf("the quoted key was not removed: %s", jsonText(e.project("acme/app").Settings))
	}
}

func TestSettingCommandsRefuseTwoPlacesAtOnce(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	acct := app.ProjectRef{Dir: "/w/app", Project: "acme/app"}
	for name, err := range map[string]error{
		"set --user --project":     e.app.SetSetting(app.ProjectRef{Dir: "/w/app", Project: "acme/app", User: true}, "model", "opus", &recorder{}),
		"add --user --project":     e.app.AddSetting(app.ProjectRef{Dir: "/w/app", Project: "acme/app", User: true}, "permissions.deny", "Cron", &recorder{}),
		"rm --user --project":      e.app.RemoveSetting(app.ProjectRef{Dir: "/w/app", Project: "acme/app", User: true}, "model", &recorder{}),
		"skill rm --all --project": e.app.RemoveItem(acct, "skill", []string{"x"}, true, &recorder{}),
	} {
		if err == nil || !strings.Contains(err.Error(), "each say where to act: pass one") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if e.brain.saves != 0 {
		t.Errorf("a refused command changed the Brain")
	}
}

func TestAddSettingAddsOneItemToAList(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"permissions": map[string]any{"allow": []any{"Read"}}, "model": "opus"}
	r := &recorder{}

	e.must(r, e.app.AddSetting(target("/w/app"), "permissions.allow", "Bash(make)", r))
	e.must(r, e.app.AddSetting(target("/w/app"), "permissions.allow", "Bash(make)", r))
	e.must(r, e.app.AddSetting(userAt("/w/app"), "permissions.deny", "Cron", r))

	if got := jsonText(e.project("acme/app").Settings["permissions"]); got != `{"allow":["Read","Bash(make)"]}` {
		t.Errorf("project permissions are %s", got)
	}
	if got := jsonText(e.brain.m.UserSettings); got != `{"permissions":{"deny":["Cron"]}}` {
		t.Errorf("user settings are %s", got)
	}
	contains(t, r,
		`set      brain.json (project acme/app): permissions.allow = ["Read","Bash(make)"] (was ["Read"])`,
		`permissions.allow already holds "Bash(make)" in brain.json (project acme/app)`,
		`set      brain.json (user settings): permissions.deny = ["Cron"]`)
	if err := e.app.AddSetting(target("/w/app"), "model", "x", &recorder{}); err == nil || err.Error() != "model is not a list" {
		t.Errorf("got %v, want a value that is not a list refused", err)
	}
}

func TestRemoveSettingTakesItOutOfTheProjectOrTheUserSettings(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"permissions": map[string]any{"deny": []any{"NotebookEdit", "Cron"}}}
	e.listed("acme/app", "/w/app").Settings = map[string]any{"permissions": map[string]any{"deny": []any{"NotebookEdit"}}, "model": "opus"}
	r := &recorder{}

	e.must(r, e.app.RemoveSetting(userAt("/w"), "permissions.deny=NotebookEdit", r))
	e.must(r, e.app.RemoveSetting(target("/w/app"), "permissions.deny=NotebookEdit", r))
	e.must(r, e.app.RemoveSetting(target("/w/app"), "model", r))

	if got := jsonText(e.brain.m.UserSettings); got != `{"permissions":{"deny":["Cron"]}}` {
		t.Errorf("user settings are %s", got)
	}
	if got := e.project("acme/app").Settings; got != nil {
		t.Errorf("project settings are %s, want none", jsonText(got))
	}
	contains(t, r, "dropped  setting permissions.deny=NotebookEdit from user settings", "dropped  setting permissions.deny=NotebookEdit from project acme/app")
	for _, c := range []struct {
		user bool
		want string
	}{{false, "no project acme/app holds model"}, {true, "the user settings do not hold model"}} {
		if err := e.app.RemoveSetting(app.ProjectRef{Dir: "/w/app", User: c.user}, "model", &recorder{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("got %v, want %q", err, c.want)
		}
	}
}

func TestSetSettingKeepsNoRepeatInAListInTheBrain(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")

	e.must(&recorder{}, e.app.SetSetting(target("/w/app"), "permissions.allow", []any{"a", "a"}, &recorder{}))

	if got := jsonText(e.project("acme/app").Settings); strings.Contains(got, `"a","a"`) {
		t.Errorf("project settings are %s", got)
	}
}

func TestSetSettingNamesHowToShareAPluginOrAHook(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	r := &recorder{}

	err := e.app.SetSetting(target("/w/app"), `enabledPlugins."x@y"`, true, r)

	if want := "enabledPlugins.x@y is not an allowed setting: share a plugin with nerve plugin add, a hook in hooks"; err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestSetSettingForTheUserSaysNerveWritesAPluginOrAHookOnlyInAProject(t *testing.T) {
	e := newEnv(t)
	r := &recorder{}

	err := e.app.SetSetting(userAt("/w"), `enabledPlugins."x@y"`, true, r)

	if want := "enabledPlugins.x@y is not an allowed setting: nerve writes it only in a project, from the plugins and hooks it lists; write it in ~/.claude/settings.json yourself, where nerve keeps it as a personal setting"; err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestSetSettingRefusesAValueClaudeCodeRefuses(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")

	err := e.app.SetSetting(userAt("/w/app"), "cleanupPeriodDays", "abc", &recorder{})

	if err == nil || err.Error() != "cleanupPeriodDays must be a whole number of days, at least 1" || e.brain.saves != 0 {
		t.Errorf("got %v, %d saves", err, e.brain.saves)
	}
}

func TestSetSettingKeepsAValueThatDidNotFitBefore(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": int64(42)}
	r := &recorder{}

	// From outside the checkout, whose sync refuses the value that does not fit.
	e.must(r, e.app.SetSetting(app.ProjectRef{Dir: "/w", Project: "acme/app"}, "outputStyle", "Explanatory", r))
}

func TestSetSettingRefusesAnythingButAListOfTextAtOneOfNervesLists(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")

	for key, v := range map[string]any{"permissions.deny": "Cron", "permissions.allow.x": 1.0} {
		err := e.app.SetSetting(target("/w/app"), key, v, &recorder{})
		if err == nil || !strings.HasSuffix(err.Error(), "must be a list of text, such as [\"Read\"]: nerve setting add adds one item") {
			t.Errorf("%s: got %v", key, err)
		}
	}
	if err := e.app.AddSetting(userAt("/w/app"), "permissions.deny", 1.0, &recorder{}); err == nil {
		t.Errorf("added a number to a list of text")
	}
	if e.brain.saves != 0 {
		t.Errorf("saved the Brain")
	}
}

func TestSettingAValueTheBrainHoldsAlreadyChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	r := &recorder{}

	e.must(r, e.app.SetSetting(target("/w/app"), "model", "opus", r))

	if len(e.brain.manifestPushes) > 0 || strings.Contains(r.String(), "set      brain.json") {
		t.Errorf("pushed %q:\n%s", e.brain.manifestPushes, r)
	}
	contains(t, r, `model already holds "opus" in brain.json (project acme/app)`)
}
