package infra

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medilies/nerve/internal/brain/domain"
)

func TestWriteFileReplacesWhatALinkPointsTo(t *testing.T) {
	e := newTestEnv(t)
	real := e.path("dotfiles/settings.json")
	e.write(real, "old")
	link := e.path("app/.claude/settings.local.json")
	e.link(link, "../../dotfiles/settings.json")

	if err := writeFile(link, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if !isLink(link) || e.read(real) != "new" {
		t.Errorf("the link was replaced, or its file holds %q", e.read(real))
	}
}

func TestWriteFileCreatesTheFileADanglingLinkPointsTo(t *testing.T) {
	e := newTestEnv(t)
	real := e.path("dotfiles/app/settings.json")
	link := e.path("app/.claude/settings.local.json")
	e.link(link, real)

	if err := writeFile(link, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if !isLink(link) || e.read(real) != "new" {
		t.Errorf("the link was replaced by a file")
	}
}

func TestWriteFileFollowsARelativeLinkFromWhereItReallyIs(t *testing.T) {
	e := newTestEnv(t)
	e.write(e.path("shared/x.json"), "old")
	e.link(e.path("shared/claude/settings.local.json"), "../x.json")
	e.link(e.path("proj/.claude"), e.path("shared/claude")) // .claude is itself a link

	if err := writeFile(e.path("proj/.claude/settings.local.json"), []byte("new")); err != nil {
		t.Fatal(err)
	}

	if got := e.read(e.path("shared/x.json")); got != "new" {
		t.Errorf("the link's target holds %q", got)
	}
	if _, err := os.Stat(e.path("proj/x.json")); err == nil {
		t.Errorf("wrote proj/x.json, as if the link were relative to proj/.claude as written")
	}
}

func TestWriteFileKeepsTheFilesMode(t *testing.T) {
	e := newTestEnv(t)
	path := e.path("app/settings.json")
	e.write(path, "old")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := writeFile(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode is %v (%v)", fi.Mode(), err)
	}
}

func TestATempFileHasItsFilesModeBeforeItHoldsAnything(t *testing.T) {
	e := newTestEnv(t)
	path := e.path("app/overlay.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	f, err := newTemp(path, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	if fi, err := f.Stat(); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode is %v (%v)", fi.Mode(), err)
	}
}

func TestWriteFileLeavesTheFilesBesideIt(t *testing.T) {
	e := newTestEnv(t)
	path := e.path("app/.claude/settings.local.json")
	old := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{".settings.local.json.bak", ".settings.local.json.abc123"} {
		e.write(e.path("app/.claude/"+name), "{}")
		if err := os.Chtimes(e.path("app/.claude/"+name), old, old); err != nil {
			t.Fatal(err)
		}
	}

	if err := writeFile(path, []byte("{}")); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{".settings.local.json.bak", ".settings.local.json.abc123"} {
		if !fileExists(e.path("app/.claude/" + name)) {
			t.Errorf("%s, which nerve did not make here, is gone", name)
		}
	}
}

func TestAPrivateFileIsForTheUserOnlyWhateverTheUmask(t *testing.T) {
	e := newTestEnv(t)
	defer syscall.Umask(syscall.Umask(0o022))
	path := e.path("cfg/nerve/overlays/app.json")
	e.write(path, "{}") // as an earlier nerve left it: 0644

	if err := replace(path, []byte("{}"), private); err != nil {
		t.Fatal(err)
	}
	if err := replace(e.path("cfg/nerve/state/x.json"), []byte("{}"), private); err != nil {
		t.Fatal(err)
	}

	for p, want := range map[string]os.FileMode{path: 0o600, e.path("cfg/nerve/state/x.json"): 0o600, e.path("cfg/nerve/state"): 0o700} {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: mode %v (%v), want %v", p, fi.Mode().Perm(), err, want)
		}
	}
}

func TestWriteFileFailsWithoutTouchingTheFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in a read-only folder")
	}
	e := newTestEnv(t)
	dir := e.path("app")
	e.write(filepath.Join(dir, "settings.json"), "old")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	if err := writeFile(filepath.Join(dir, "settings.json"), []byte("new")); err == nil {
		t.Errorf("wrote in a read-only folder")
	}
	if got := e.read(filepath.Join(dir, "settings.json")); got != "old" {
		t.Errorf("the file holds %q", got)
	}
}

func TestWriteObjectRefusesWhatJSONCannotHoldAndKeepsTheFile(t *testing.T) {
	e := newTestEnv(t)
	path := e.path("app/settings.json")
	e.write(path, `{"model": "opus"}`)

	if err := writeObject(path, map[string]any{"x": math.Inf(1)}, anyone); err == nil {
		t.Errorf("wrote inf")
	}
	if got := e.read(path); got != `{"model": "opus"}` {
		t.Errorf("the file holds %q", got)
	}
}

func TestSettingsKeepTheirTextAndEveryDigit(t *testing.T) {
	e := newTestEnv(t)
	path := e.path("app/settings.json")
	e.write(path, `{"command": "a && b > c", "big": 9007199254740993, "f": 1.5}`)

	obj, err := readObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeObject(path, obj, anyone); err != nil {
		t.Fatal(err)
	}

	got := e.read(path)
	for _, want := range []string{`"a && b > c"`, `9007199254740993`, `1.5`} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %s:\n%s", want, got)
		}
	}
	if !reflect.DeepEqual(obj["big"], domain.ParseValue("9007199254740993")) {
		t.Errorf("a number read from a file differs from the same number typed: %T", obj["big"])
	}
}

func TestGitNeverRunsAnAskpassHelper(t *testing.T) {
	e := newTestEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	asked := e.path("asked")
	helper := e.path("askpass.sh")
	e.write(helper, "#!/bin/sh\necho asked >> "+asked+"\necho secret\n")
	if err := os.Chmod(helper, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_ASKPASS", helper) // as VS Code sets it
	t.Setenv("SSH_ASKPASS", helper)
	config := e.path("gitconfig")
	e.write(config, "[core]\n\taskPass = "+helper+"\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config) // as a user may set it

	_, err := git(e.home, "ls-remote", srv.URL+"/private/repo.git")

	if err == nil {
		t.Errorf("ls-remote passed")
	}
	if _, serr := os.Stat(asked); serr == nil {
		t.Errorf("git ran the askpass helper: %s", e.read(asked))
	}
}

// stallingRemote is a URL of repo whose first stalls connections never
// answer, as a network that drops some of them.
func (e *testEnv) stallingRemote(repo string, stalls int) string {
	e.t.Helper()
	e.t.Setenv("GIT_CONFIG_COUNT", "2")
	e.t.Setenv("GIT_CONFIG_KEY_1", "protocol.ext.allow")
	e.t.Setenv("GIT_CONFIG_VALUE_1", "always")
	script := e.path("stalling.sh")
	e.write(script, `n=$(cat "$1" 2>/dev/null || echo 0)
echo $((n + 1)) > "$1"
[ "$n" -lt "$2" ] && exec sleep 30
exec git "$3" "$4"
`)
	return "ext::sh " + script + " " + e.path("connections") + " " + strconv.Itoa(stalls) + " %s " + repo
}

func TestGitTriesAgainWhenARemoteDoesNotAnswer(t *testing.T) {
	defer func(d time.Duration) { attemptTimeout = d }(attemptTimeout)
	attemptTimeout = 500 * time.Millisecond

	t.Run("ls-remote", func(t *testing.T) {
		e := newTestEnv(t)
		head := e.published()

		out, err := gitWithin(10*time.Second, e.home, "ls-remote", e.stallingRemote(e.path("brain.git"), 1), "HEAD")

		if err != nil || !strings.HasPrefix(out, head) {
			t.Errorf("got %q, %v, want %s", out, err, head)
		}
	})
	t.Run("fetch", func(t *testing.T) {
		e := newTestEnv(t)
		head := e.published()

		_, err := gitWithin(10*time.Second, e.path("brain"), "fetch", "-q", e.stallingRemote(e.path("brain.git"), 1), "main")

		if err != nil || e.git(e.path("brain"), "rev-parse", "FETCH_HEAD") != head {
			t.Errorf("got %v, and the Brain lacks %s", err, head)
		}
	})
	t.Run("push", func(t *testing.T) {
		e := newTestEnv(t)
		e.published()
		e.write(e.path("other/new"), "")
		head := e.commit(e.path("other"))

		_, err := gitWithin(10*time.Second, e.path("other"), "push", "-q", e.stallingRemote(e.path("brain.git"), 1), "HEAD:main")

		if err != nil || e.git(e.path("brain.git"), "rev-parse", "main") != head {
			t.Errorf("got %v, and the remote lacks %s", err, head)
		}
	})
}

// slowPackRemote is a URL of the published Brain's remote that sends its
// refs at once, and its pack after seconds.
func (e *testEnv) slowPackRemote(seconds int) string {
	e.t.Helper()
	e.t.Setenv("GIT_CONFIG_COUNT", "2")
	e.t.Setenv("GIT_CONFIG_KEY_1", "protocol.ext.allow")
	e.t.Setenv("GIT_CONFIG_VALUE_1", "always")
	slow := e.path("slow-pack.sh")
	e.write(slow, "sleep "+strconv.Itoa(seconds)+"\nexec \"$@\"\n")
	return "ext::git -c uploadpack.packObjectsHook=sh% " + slow + " %s " + e.path("brain.git")
}

func TestGitTriesAgainWhenTheUserTracesGitToTheSameDescriptor(t *testing.T) {
	defer func(d time.Duration) { attemptTimeout = d }(attemptTimeout)
	attemptTimeout = 500 * time.Millisecond
	for name, trace := range map[string]func(t *testing.T, e *testEnv){
		"variables": func(t *testing.T, _ *testEnv) {
			t.Setenv("GIT_TRACE", "3")
			t.Setenv("GIT_TRACE2_EVENT", "3")
		},
		"git config": func(t *testing.T, e *testEnv) {
			config := e.path("gitconfig")
			e.write(config, "[trace2]\n\teventTarget = 3\n\tnormalTarget = 3\n\tperfTarget = 3\n")
			t.Setenv("GIT_CONFIG_GLOBAL", config)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newTestEnv(t)
			head := e.published()
			trace(t, e)

			out, err := gitWithin(10*time.Second, e.home, "ls-remote", e.stallingRemote(e.path("brain.git"), 2), "HEAD")

			if err != nil || !strings.HasPrefix(out, head) {
				t.Errorf("got %q, %v, want %s", out, err, head)
			}
		})
	}
}

func TestGitLetsARemoteThatAnsweredTakeTheWholeBudget(t *testing.T) {
	e := newTestEnv(t)
	head := e.published()
	defer func(d time.Duration) { attemptTimeout = d }(attemptTimeout)
	attemptTimeout = time.Second

	_, err := gitWithin(3*time.Second, e.path("brain"), "fetch", "-q", e.slowPackRemote(2), "main")

	if err != nil || e.git(e.path("brain"), "rev-parse", "FETCH_HEAD") != head {
		t.Errorf("got %v, and the Brain lacks %s", err, head)
	}
}

func TestGitSaysWhenARemoteThatAnsweredWasNotDone(t *testing.T) {
	e := newTestEnv(t)
	e.published()
	defer func(d time.Duration) { attemptTimeout = d }(attemptTimeout)
	attemptTimeout = 200 * time.Millisecond

	_, err := gitWithin(time.Second, e.path("brain"), "fetch", "-q", e.slowPackRemote(10), "main")

	if err == nil || err.Error() != "git fetch: not done after 1s" {
		t.Errorf("got %v", err)
	}
}

func TestGitSaysHowOftenARemoteDidNotAnswer(t *testing.T) {
	e := newTestEnv(t)
	e.published()
	defer func(d time.Duration) { attemptTimeout = d }(attemptTimeout)
	attemptTimeout = 200 * time.Millisecond

	_, err := gitWithin(3*time.Second, e.home, "ls-remote", e.stallingRemote(e.path("brain.git"), 100))

	if err == nil || err.Error() != "git ls-remote: no answer from the remote in 3s, over 3 attempts" {
		t.Errorf("got %v", err)
	}
}

func TestGitRunsACommandThatNeedsNoRemoteOnce(t *testing.T) {
	e := newTestEnv(t)
	defer func(d time.Duration) { attemptTimeout = d }(attemptTimeout)
	attemptTimeout = 200 * time.Millisecond

	_, err := gitWithin(time.Second, e.home, "-c", "alias.wait=!sleep 10", "wait")

	if err == nil || err.Error() != "git wait: no answer after 1s" {
		t.Errorf("got %v", err)
	}
}

func TestGitIgnoresTheRepoAGitHookPointsAt(t *testing.T) {
	e := newTestEnv(t)
	outer := e.repo(e.path("outer"))
	inner := e.repo(e.path("inner"))
	t.Setenv("GIT_DIR", filepath.Join(outer, ".git"))

	top, err := git(inner, "rev-parse", "--show-toplevel")
	if err != nil || trim(top) != inner {
		t.Errorf("git ran in %q (%v), want %s", trim(top), err, inner)
	}
}

func TestGitStatusLeavesTheIndexUnwritten(t *testing.T) {
	e := newTestEnv(t)
	repo := e.repo(e.path("brain"))
	e.write(filepath.Join(repo, "brain.json"), "{}\n")
	e.commit(repo)
	index := filepath.Join(repo, ".git", "index")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(index, old, old); err != nil {
		t.Fatal(err)
	}
	touched := time.Now().Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(repo, "brain.json"), touched, touched); err != nil {
		t.Fatal(err)
	}

	if _, err := git(repo, "status", "--porcelain"); err != nil {
		t.Fatal(err)
	}

	if fi, err := os.Stat(index); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("git status wrote the index (%v)", err)
	}
}

func TestShortenHomeShortensAFolderWhoseNameStartsWithTwoDots(t *testing.T) {
	e := newTestEnv(t)

	if got := shortenHome(e.path("..x/y")); got != "~/..x/y" {
		t.Errorf("shortened to %s", got)
	}
	if got := shortenHome(filepath.Dir(e.home)); got == "~" || strings.HasPrefix(got, "~/") {
		t.Errorf("the folder above home shortened to %s", got)
	}
}
