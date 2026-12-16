package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/medilies/nerve/internal/brain/app"
)

func TestAFullSyncWritesTheUserSettingsInTheUsersFile(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.trees.settings[userPath] = map[string]any{"theme": "dark"}

	r := e.must(e.sync("/w", app.SyncOptions{}))

	if got := jsonText(e.userFile()); got != `{"model":"opus","theme":"dark"}` {
		t.Errorf("the user's file holds %s", got)
	}
	contains(t, r, `set      /home/u/.claude/settings.json: model = "opus"`, "synced   user settings in /home/u/.claude/settings.json")
}

func TestAFullSyncMakesTheUsersFileWhenTheBrainHasUserSettings(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}

	e.must(e.sync("/w", app.SyncOptions{}))

	if got := jsonText(e.userFile()); got != `{"model":"opus"}` {
		t.Errorf("the user's file holds %s", got)
	}
}

func TestAFullSyncLeavesTheUsersFileAloneWhenTheBrainHasNoUserSettings(t *testing.T) {
	e := newEnv(t)

	r := e.must(e.sync("/w", app.SyncOptions{}))

	if e.userFile() != nil || strings.Contains(r.String(), "user settings") {
		t.Errorf("the user's file holds %s, events:\n%s", jsonText(e.userFile()), r)
	}
}

func TestASyncOfTheCheckoutHereLeavesTheUsersFileAlone(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.m.UserSettings = map[string]any{"model": "opus"}

	e.must(e.sync("/w/app", app.SyncOptions{Here: true}))

	if e.userFile() != nil {
		t.Errorf("the user's file was written")
	}
}

func TestUserSettingsDoNotReachACheckout(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.m.UserSettings = map[string]any{"model": "opus"}

	e.must(e.sync("/w", app.SyncOptions{}))

	if _, ok := e.settings("/w/app")["model"]; ok {
		t.Errorf("the checkout holds %s", jsonText(e.settings("/w/app")))
	}
}

func TestAFullSyncOverwritesTheUsersDriftAndKeepsTheirOwnSettings(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))
	e.trees.settings[userPath] = map[string]any{"model": "sonnet", "theme": "dark"} // as /model and /config do

	r := e.must(e.sync("/w", app.SyncOptions{}))

	if got := jsonText(e.userFile()); got != `{"model":"opus","theme":"dark"}` {
		t.Errorf("the user's file holds %s", got)
	}
	contains(t, r,
		`set      /home/u/.claude/settings.json: model = "opus" (was "sonnet")`,
		`personal /home/u/.claude/settings.json: theme = "dark": kept, the Brain does not set it`)
}

func TestAUserSettingThatLeftTheBrainGoesFromTheUsersFile(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus", "effortLevel": "high"}
	e.must(e.sync("/w", app.SyncOptions{}))
	e.brain.m.UserSettings = map[string]any{"effortLevel": "high"}

	r := e.must(e.sync("/w", app.SyncOptions{}))

	if got := jsonText(e.userFile()); got != `{"effortLevel":"high"}` {
		t.Errorf("the user's file holds %s", got)
	}
	contains(t, r, `unset    /home/u/.claude/settings.json: model (was "opus")`)
}

func TestAFullSyncOfUnchangedUserSettingsIsUpToDate(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))

	r := e.must(e.sync("/w", app.SyncOptions{}))

	contains(t, r, "user settings are up to date in /home/u/.claude/settings.json")
}

func TestAFullSyncReportsAUsersFileItCannotWriteAndStillSyncsEveryCheckout(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.brain.m.UserSettings = map[string]any{"effortLevel": "high"}
	e.trees.links[userPath] = "/dotfiles/settings.json"

	r, err := e.sync("/w", app.SyncOptions{})

	if err == nil {
		t.Errorf("the sync passed:\n%s", r)
	}
	if e.settings("/w/app")["model"] != "opus" {
		t.Errorf("the checkout did not sync:\n%s", r)
	}
	contains(t, r, "problem  /home/u/.claude/settings.json is a link, so nerve would write elsewhere: make it a plain file")
}

func TestSetSettingForTheUserPushesThenWritesTheUsersFile(t *testing.T) {
	e := newEnv(t)
	r := &recorder{}

	e.must(r, e.app.SetSetting(userAt("/w"), "model", "opus", r))

	if got := jsonText(e.brain.m.UserSettings); got != `{"model":"opus"}` {
		t.Errorf("user settings are %s", got)
	}
	if got := jsonText(e.userFile()); got != `{"model":"opus"}` {
		t.Errorf("the user's file holds %s", got)
	}
	contains(t, r, `set      brain.json (user settings): model = "opus"`, `set      /home/u/.claude/settings.json: model = "opus"`)
	if len(e.brain.manifestPushes) != 1 || e.brain.manifestPushes[0] != "nerve: set model in user settings" {
		t.Errorf("pushes are %v", e.brain.manifestPushes)
	}
}

func TestSetSettingForTheUserLeavesTheCheckoutHereAlone(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.must(e.sync("/w/app", app.SyncOptions{}))
	e.trees.settings["/w/app/.claude/settings.local.json"]["model"] = "sonnet"
	r := &recorder{}

	e.must(r, e.app.SetSetting(userAt("/w/app"), "effortLevel", "high", r))

	if e.settings("/w/app")["model"] != "sonnet" {
		t.Errorf("the checkout here was synced:\n%s", r)
	}
}

func TestASettingCommandForTheUserRefusesAUsersFileItCannotWriteBeforePushing(t *testing.T) {
	e := newEnv(t)
	e.trees.readErr[userPath] = errors.New("/home/u/.claude/settings.json: must hold a JSON object: fix it by hand")

	err := e.app.SetSetting(userAt("/w"), "model", "opus", &recorder{})

	if err == nil || !strings.Contains(err.Error(), "must hold a JSON object") || e.brain.saves > 0 || len(e.brain.manifestPushes) > 0 {
		t.Errorf("got %v, %d saves, pushes %v: want a refusal before anything changes", err, e.brain.saves, e.brain.manifestPushes)
	}
}

func TestRemoveSettingForTheUserTakesItOutOfTheUsersFile(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))
	r := &recorder{}

	e.must(r, e.app.RemoveSetting(userAt("/w"), "model", r))

	if e.brain.m.UserSettings != nil || jsonText(e.userFile()) != `{}` {
		t.Errorf("user settings %s, the user's file %s", jsonText(e.brain.m.UserSettings), jsonText(e.userFile()))
	}
	contains(t, r, "dropped  setting model from user settings", `unset    /home/u/.claude/settings.json: model (was "opus")`)
}

func TestRemoveSettingFromAProjectNamesTheUserSettingsThatHoldIt(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.m.UserSettings = map[string]any{"model": "opus"}

	err := e.app.RemoveSetting(target("/w/app"), "model", &recorder{})

	if err == nil || !strings.Contains(err.Error(), "user settings do: take it out with nerve setting rm --user model") {
		t.Errorf("got %v", err)
	}
}

func TestStatusShowsTheUsersFileWithItsDrift(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))
	e.userFile()["model"] = "sonnet"
	r := &recorder{}

	e.must(r, e.app.Status(target("/w/app"), r))

	contains(t, r,
		"user     /home/u/.claude/settings.json: 1 change waits: nerve sync",
		`drift    /home/u/.claude/settings.json: model is "sonnet" here, "opus" in the Brain: keep it with nerve setting set --user model sonnet, or drop all its drift with nerve sync`)
}

func TestStatusOutsideAListedCheckoutShowsTheUsersFile(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	r := &recorder{}

	e.must(r, e.app.Status(target("/w"), r))

	contains(t, r, "user     /home/u/.claude/settings.json: 1 change waits: nerve sync")
}

func TestStatusOfUserSettingsInStepSaysSo(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))
	r := &recorder{}

	e.must(r, e.app.Status(target("/w"), r))

	contains(t, r, "user     /home/u/.claude/settings.json: in step with the Brain")
}

func TestAFullSyncStartsAgainAUserStateItCannotRead(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.machine.userUnreadable = true

	r := e.must(e.sync("/w", app.SyncOptions{}))

	if jsonText(e.userFile()) != `{"model":"opus"}` || e.machine.userUnreadable {
		t.Errorf("the user's file holds %s, state unreadable %v", jsonText(e.userFile()), e.machine.userUnreadable)
	}
	contains(t, r, "problem  nerve cannot read its state at /cfg/nerve/user.json: nerve starts it again, as at a first sync")
}

func TestAFullSyncStartsAgainAUserStateItCannotReadWhenTheBrainHasNoUserSettings(t *testing.T) {
	e := newEnv(t)
	e.machine.userUnreadable = true
	e.trees.readErr[userPath] = errors.New("read") // the user's file is never read

	e.must(e.sync("/w", app.SyncOptions{}))
	r := e.must(e.sync("/w", app.SyncOptions{}))

	if e.machine.userUnreadable || e.userFile() != nil {
		t.Errorf("state unreadable %v, the user's file holds %s", e.machine.userUnreadable, jsonText(e.userFile()))
	}
	if strings.Contains(r.String(), "problem") {
		t.Errorf("the second sync still reports a problem:\n%s", r)
	}
}

func TestAFullSyncRefusesAUsersFileInALinkedClaudeFolder(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.trees.links["/home/u/.claude"] = "/dotfiles/claude"

	r, err := e.sync("/w", app.SyncOptions{})

	if err == nil || e.userFile() != nil {
		t.Errorf("got %v, the user's file holds %s", err, jsonText(e.userFile()))
	}
	contains(t, r, "problem  /home/u/.claude is a link, so nerve would write elsewhere: make it a plain folder")
}

func TestWithoutAHomeFolderAFullSyncReportsTheUsersFileAndStillSyncsEveryCheckout(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.brain.m.UserSettings = map[string]any{"effortLevel": "high"}
	e.machine.noHome = true

	r, err := e.sync("/w", app.SyncOptions{})

	if err == nil || e.settings("/w/app")["model"] != "opus" {
		t.Errorf("got %v, the checkout holds %s", err, jsonText(e.settings("/w/app")))
	}
	contains(t, r, "problem  ~/.claude/settings.json: $HOME is not defined")
}

func TestASettingCommandForTheUserWithoutAHomeFolderRefusesBeforePushing(t *testing.T) {
	e := newEnv(t)
	e.machine.noHome = true

	err := e.app.SetSetting(userAt("/w"), "model", "opus", &recorder{})

	if err == nil || err.Error() != "~/.claude/settings.json: $HOME is not defined" || len(e.brain.manifestPushes) > 0 {
		t.Errorf("got %v, pushes %v", err, e.brain.manifestPushes)
	}
}

func TestAFullSyncReportsAUserStateItCannotSaveAndStillSyncsEveryCheckout(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.brain.m.UserSettings = map[string]any{"effortLevel": "high"}
	e.machine.fail["SaveUserState"] = errors.New("disk full")

	r, err := e.sync("/w", app.SyncOptions{})

	if err == nil || !strings.Contains(err.Error(), "the user settings did not sync") || e.settings("/w/app")["model"] != "opus" {
		t.Errorf("got %v, the checkout holds %s", err, jsonText(e.settings("/w/app")))
	}
	contains(t, r, "problem  disk full")
}

func TestStatusOfAUserStateItCannotReadSaysSo(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.machine.userUnreadable = true
	r := &recorder{}

	e.must(r, e.app.Status(target("/w"), r))

	contains(t, r,
		"user     /home/u/.claude/settings.json: state unknown until nerve sync",
		"problem  nerve cannot read its state at /cfg/nerve/user.json: nerve sync replaces it")
}

func TestStatusReportsAUsersFileItCannotRead(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.trees.readErr[userPath] = errors.New("/home/u/.claude/settings.json: must hold a JSON object: fix it by hand")
	r := &recorder{}

	e.must(r, e.app.Status(target("/w"), r))

	contains(t, r, "problem  /home/u/.claude/settings.json: must hold a JSON object: fix it by hand")
}

func TestStatusAfterTheBrainDropsEveryUserSettingShowsWhatWaits(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))
	e.brain.m.UserSettings = nil
	r := &recorder{}

	e.must(r, e.app.Status(target("/w"), r))

	contains(t, r, "user     /home/u/.claude/settings.json: 1 change waits: nerve sync")
}

func TestStatusOfAUserFileSyncedBeforeDoesNotSayItNeverWas(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))
	e.brain.m.UserSettings = nil
	e.must(e.sync("/w", app.SyncOptions{}))
	e.brain.m.UserSettings = map[string]any{"effortLevel": "high"}
	r := &recorder{}

	e.must(r, e.app.Status(target("/w"), r))

	if strings.Contains(r.String(), "never synced") {
		t.Errorf("status says the file was never synced:\n%s", r)
	}
}

func TestStatusOfAnUnreadableUserStateLeavesAFileTheBrainNeverGaveAnyAlone(t *testing.T) {
	e := newEnv(t)
	e.machine.userUnreadable = true
	e.trees.links["/home/u/.claude"] = "/dotfiles/claude"
	r := &recorder{}

	e.must(r, e.app.Status(target("/w"), r))

	if strings.Contains(r.String(), "is a link") {
		t.Errorf("status looked at the user's file:\n%s", r)
	}
	contains(t, r, "user     /home/u/.claude/settings.json: state unknown until nerve sync")
}

func TestASettingCommandForTheUserWritesNothingTheBrainRefuses(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus", "enabledPlugins": map[string]any{"a@b": true}}

	err := e.app.RemoveSetting(userAt("/w"), "model", &recorder{})

	if err == nil || !strings.Contains(err.Error(), "are refused") || e.userFile() != nil {
		t.Errorf("got %v, the user's file holds %s", err, jsonText(e.userFile()))
	}
}

func TestRemoveSettingForTheUserRefusesAUsersFileItCannotWriteBeforePushing(t *testing.T) {
	for name, setup := range map[string]func(e *env){
		"bad file": func(e *env) {
			e.trees.readErr[userPath] = errors.New("/home/u/.claude/settings.json: must hold a JSON object: fix it by hand")
		},
		"no home": func(e *env) { e.machine.noHome = true },
	} {
		e := newEnv(t)
		e.brain.m.UserSettings = map[string]any{"model": "opus"}
		setup(e)

		err := e.app.RemoveSetting(userAt("/w"), "model", &recorder{})

		if err == nil || len(e.brain.manifestPushes) > 0 || e.brain.m.UserSettings == nil {
			t.Errorf("%s: got %v, pushes %v: want a refusal before anything changes", name, err, e.brain.manifestPushes)
		}
	}
}

func TestSetSettingForTheUserOfAValueTheBrainHoldsBringsTheUsersFileBack(t *testing.T) {
	e := newEnv(t)
	e.brain.m.UserSettings = map[string]any{"model": "opus"}
	e.must(e.sync("/w", app.SyncOptions{}))
	e.userFile()["model"] = "sonnet"
	r := &recorder{}

	e.must(r, e.app.SetSetting(userAt("/w"), "model", "opus", r))

	if got := jsonText(e.userFile()); got != `{"model":"opus"}` || len(e.brain.manifestPushes) > 0 {
		t.Errorf("the user's file holds %s, pushes %v", got, e.brain.manifestPushes)
	}
	contains(t, r, `set      /home/u/.claude/settings.json: model = "opus" (was "sonnet")`)
}

func TestRemoveSettingForTheUserNamesTheProjectsThatHoldIt(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}
	e.listed("acme/web", "/w/web").Settings = map[string]any{"model": "haiku"}

	err := e.app.RemoveSetting(userAt("/w"), "model", &recorder{})

	if want := "the user settings do not hold model, projects acme/app and acme/web do: take it out with nerve setting rm --project acme/app model, or nerve setting rm --project acme/web model"; err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestRemoveSettingForTheUserNamesTheOneProjectThatHoldsIt(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app").Settings = map[string]any{"model": "opus"}

	err := e.app.RemoveSetting(userAt("/w"), "model", &recorder{})

	if want := "the user settings do not hold model, project acme/app does: take it out with nerve setting rm --project acme/app model"; err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestRemoveSettingFromAProjectNamesARunnableCommandForAKeyWithALeadingDash(t *testing.T) {
	e := newEnv(t)
	e.listed("acme/app", "/w/app")
	e.brain.m.UserSettings = map[string]any{"-x": "a"}

	err := e.app.RemoveSetting(target("/w/app"), "-x", &recorder{})

	if err == nil || !strings.HasSuffix(err.Error(), "take it out with nerve setting rm --user -- -x") {
		t.Errorf("got %v", err)
	}
}
