package infra

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/medilies/nerve/internal/brain/app"
	"github.com/medilies/nerve/internal/brain/domain"
)

func TestMachineFileRoundTripsWithPathsUnderHome(t *testing.T) {
	e := newTestEnv(t)
	files, err := NewMachineFiles()
	if err != nil {
		t.Fatal(err)
	}
	m := domain.Machine{Brain: e.path("brain"), Checkouts: []domain.Checkout{{Path: e.path("dev/app"), Project: "acme/app"}}}

	path, err := files.Create(m)
	if err != nil {
		t.Fatal(err)
	}

	if got := e.read(path); got != `{
  "brain": "~/brain",
  "checkouts": [
    {
      "path": "~/dev/app",
      "project": "acme/app"
    }
  ]
}
` {
		t.Errorf("machine file is:\n%s", got)
	}
	if got, err := files.Load(); err != nil || got.Brain != m.Brain || got.Checkouts[0] != m.Checkouts[0] {
		t.Errorf("read back %+v (%v)", got, err)
	}
	if _, err := files.Create(m); err == nil || !strings.Contains(err.Error(), "exists: edit it instead") {
		t.Errorf("got %v", err)
	}
}

func TestMachineFileKeepsAPathAsItIsWritten(t *testing.T) {
	e := newTestEnv(t)
	e.write(e.path("real-work/app/README"), "x")
	e.link(e.path("work"), e.path("real-work"))
	e.write(e.config("config.json"), `{"brain": "~/brain", "checkouts": [{"path": "~/work/app", "project": "acme/app"}]}`)
	files, _ := NewMachineFiles()

	m, err := files.Load()
	if err != nil {
		t.Fatal(err)
	}
	m.Checkouts = append(m.Checkouts, domain.Checkout{Path: e.path("other"), Project: "acme/other"})
	if err := files.Save(m); err != nil {
		t.Fatal(err)
	}

	if got := e.read(e.config("config.json")); !strings.Contains(got, `"brain": "~/brain"`) || !strings.Contains(got, `"path": "~/work/app"`) {
		t.Errorf("machine file is:\n%s", got)
	}
}

func TestAStateFileNerveCannotReadStopsOnlyItsOwnTree(t *testing.T) {
	e := newTestEnv(t)
	files, _ := NewMachineFiles()
	if err := files.SaveState(domain.TreeState{Path: "/w/other", Project: "acme/other"}); err != nil {
		t.Fatal(err)
	}
	if err := files.SaveState(domain.TreeState{Path: "/w/app", Project: "acme/app"}); err != nil {
		t.Fatal(err)
	}
	e.write(files.statePath("/w/app"), "")

	if all, unreadable, err := files.States(); err != nil || !unreadable || len(all) != 1 || all[0].Path != "/w/other" {
		t.Errorf("states are %+v (%v, unreadable %v), want the other tree's, and some unreadable", all, err, unreadable)
	}
	if _, err := files.State("/w/app"); !errors.Is(err, app.ErrUnreadable) || !strings.Contains(err.Error(), files.statePath("/w/app")) {
		t.Errorf("got %v, want the file named as unreadable", err)
	}
}

func TestAStateFromAnOlderNerveIsReadWithoutTheKeysItNoLongerHas(t *testing.T) {
	e := newTestEnv(t)
	files, _ := NewMachineFiles()
	e.write(files.statePath("/w/app"), `{"path": "/w/app", "project": "acme/app", "settings": {"model": "opus"}, "before": {"model": "sonnet"}}`)

	st, err := files.State("/w/app")

	if err != nil || st.Project != "acme/app" || st.Settings["model"] != "opus" {
		t.Errorf("read %+v (%v), want the state without its old before", st, err)
	}
	if all, unreadable, err := files.States(); err != nil || unreadable || len(all) != 1 {
		t.Errorf("states are %+v (%v, unreadable %v), want the old state read", all, err, unreadable)
	}
}

func TestUserStateStaysOnTheMachine(t *testing.T) {
	newTestEnv(t)
	files, _ := NewMachineFiles()

	if st, err := files.UserState(); err != nil || st.Settings != nil {
		t.Fatalf("a new user state is %+v (%v)", st, err)
	}
	st := domain.FileState{Settings: map[string]any{"cleanupPeriodDays": int64(30)}, Personal: []string{"theme"}}
	if err := files.SaveUserState(st); err != nil {
		t.Fatal(err)
	}

	if got, err := files.UserState(); err != nil || !reflect.DeepEqual(got, st) {
		t.Errorf("read back %+v (%v)", got, err)
	}
	if all, unreadable, _ := files.States(); len(all) > 0 || unreadable {
		t.Errorf("states are %+v (unreadable %v), want the user state not among them", all, unreadable)
	}
}

func TestAUserStateNerveCannotReadSaysSo(t *testing.T) {
	e := newTestEnv(t)
	files, _ := NewMachineFiles()
	e.write(e.config("state/user.json"), "{")

	if _, err := files.UserState(); !errors.Is(err, app.ErrUnreadable) {
		t.Errorf("got %v, want it unreadable", err)
	}
}

func TestStatesReadOnlyFilesNamedLikeAState(t *testing.T) {
	e := newTestEnv(t)
	files, _ := NewMachineFiles()
	if err := files.SaveState(domain.TreeState{Path: "/w/app", Project: "acme/app"}); err != nil {
		t.Fatal(err)
	}
	e.write(e.config("state/stray.json"), "{}")

	if all, unreadable, err := files.States(); err != nil || unreadable || len(all) != 1 || all[0].Path != "/w/app" {
		t.Errorf("states are %+v (%v, unreadable %v)", all, err, unreadable)
	}
}

func TestStatesAreReadUnderAConfigFolderNamedLikeAPattern(t *testing.T) {
	e := newTestEnv(t)
	t.Setenv("XDG_CONFIG_HOME", e.path("c[1]"))
	files, _ := NewMachineFiles()
	if err := files.SaveState(domain.TreeState{Path: "/w/app", Project: "acme/app"}); err != nil {
		t.Fatal(err)
	}

	if all, _, err := files.States(); err != nil || len(all) != 1 {
		t.Errorf("states are %+v (%v)", all, err)
	}
}

func TestMachineFileWritesANewPathUnderALinkedHomeWithTilde(t *testing.T) {
	e := newTestEnv(t)
	real := e.path("real-home")
	e.write(filepath.Join(real, "brain/brain.json"), "")
	e.link(e.path("home"), real)
	t.Setenv("HOME", e.path("home"))
	files, _ := NewMachineFiles()

	if err := files.Save(domain.Machine{Brain: filepath.Join(real, "brain")}); err != nil {
		t.Fatal(err)
	}

	if got := e.read(e.config("config.json")); got != "{\n  \"brain\": \"~/brain\"\n}\n" {
		t.Errorf("machine file is:\n%s", got)
	}
}

func TestMachineFileRefusesWhatItCannotHold(t *testing.T) {
	e := newTestEnv(t)
	files, _ := NewMachineFiles()
	if _, err := files.Load(); err == nil || !strings.Contains(err.Error(), "run nerve init") {
		t.Errorf("got %v without a machine file", err)
	}
	for _, c := range []struct{ content, want string }{
		{`{"brain": "~/b", "config": [{"dir": "~/.claude"}]}`, `unknown key "config"`},
		{`{"brain": "b"}`, `brain "b" must be absolute`},
		{`{"brain": "~/b", "checkouts": [{"path": "~/a", "project": "acme/a"}, {"path": "~/a/", "project": "acme/b"}]}`, "is listed twice"},
		{`{"brain": "~/b", "checkouts": [{"path": "~/a"}]}`, `has no project: add "project": "<owner>/<repo>" to it`},
		{`{"brain": "~/b", "checkouts": [{"path": "~/a", "project": "app"}]}`, `checkout ~/a: project "app" must be <owner>/<repo> in lowercase, such as acme/billing: rename it by hand, here and in brain.json`},
		{`{"brain": "~/b", "checkouts": [{"path": "~/a", "project": "A b"}]}`, `project "A b" must be <owner>/<repo> in lowercase`},
		{`["~/b"]`, "must hold a JSON object"},
		{`{"brain": "~/b"`, "unexpected end of JSON input"},
	} {
		e.write(e.config("config.json"), c.content)
		if _, err := files.Load(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.content, err, c.want)
		}
	}
}

func TestStateStaysOnTheMachine(t *testing.T) {
	newTestEnv(t)
	files, _ := NewMachineFiles()

	st, err := files.State("/w/app")
	if err != nil || st.Path != "/w/app" || st.Links == nil {
		t.Fatalf("a new tree's state is %+v (%v)", st, err)
	}
	link := domain.Link{Kind: "skill", Name: "x", Target: "/brain/skills/x"}
	st.Project, st.Repo, st.Commit, st.Links[".claude/skills/x"] = "acme/app", "/w/app/.git", "abc", link
	st.Settings = map[string]any{"cleanupPeriodDays": int64(30)}
	if err := files.SaveState(st); err != nil {
		t.Fatal(err)
	}
	if got, _ := files.State("/w/app"); got.Project != "acme/app" || got.Repo != "/w/app/.git" || got.Links[".claude/skills/x"] != link || !reflect.DeepEqual(got.Settings, st.Settings) {
		t.Errorf("read back %+v", got)
	}
	if all, _, _ := files.States(); len(all) != 1 || all[0].Path != "/w/app" {
		t.Errorf("states are %+v", all)
	}
	if err := files.DropState("/w/app"); err != nil {
		t.Fatal(err)
	}
	if got, _ := files.State("/w/app"); got.Project != "" {
		t.Errorf("a dropped state reads %+v", got)
	}
}

func TestUserSettingsPathIsInTheHomeClaudeFolderWhateverConfigFolderIsSet(t *testing.T) {
	e := newTestEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", e.path("elsewhere"))
	f, err := NewMachineFiles()
	if err != nil {
		t.Fatal(err)
	}

	if got, err := f.UserSettingsPath(); got != e.path(".claude/settings.json") || err != nil {
		t.Errorf("path %s (%v), want %s", got, err, e.path(".claude/settings.json"))
	}
}

func TestUserSettingsPathWithoutAHomeFolderSaysSo(t *testing.T) {
	newTestEnv(t)
	f, err := NewMachineFiles()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "")

	if got, err := f.UserSettingsPath(); got != "" || err == nil {
		t.Errorf("path %q (%v), want an error", got, err)
	}
}

func TestUserSettingsPathRefusesAHomeFolderThatIsNotAbsolute(t *testing.T) {
	newTestEnv(t)
	f, err := NewMachineFiles()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "rel")

	if got, err := f.UserSettingsPath(); got != "" || err == nil {
		t.Errorf("path %q (%v), want an error", got, err)
	}
}
