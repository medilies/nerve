// Package infra holds nerve's adapters: the JSON files it reads and
// writes, git, the source cache, links, its own skill and version, and
// how it prints reports.
package infra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/medilies/nerve/internal/brain/domain"
)

// access says who a file nerve writes is for.
type access int

const (
	// anyone: a new file gets 0644 less the umask, as os.WriteFile gives,
	// and an existing one keeps its mode.
	anyone access = iota
	// mine: a new file is for the user only, 0600, since the user may keep
	// secrets in it; an existing one keeps its mode.
	mine
	// private: for the user only whatever the umask: the file 0600, and the
	// folders it makes 0700. This machine's files may hold secrets.
	private
)

// writeFile replaces path's content all at once, so Claude Code never reads
// it half written. A path that is a link keeps the link and replaces what it
// points to, even a file that does not exist yet.
func writeFile(path string, b []byte) error { return replace(path, b, anyone) }

func replace(path string, b []byte, who access) error {
	path, err := linkEnd(path)
	if err != nil {
		return err
	}
	folders, perm := fs.FileMode(0o755), fs.FileMode(0o644)
	switch who {
	case mine:
		perm = 0o600
	case private:
		folders, perm = 0o700, 0o600
	}
	if err := os.MkdirAll(filepath.Dir(path), folders); err != nil {
		return err
	}
	fi, err := os.Stat(path)
	if err == nil && who != private {
		perm = fi.Mode().Perm()
	}
	f, err := newTemp(path, perm)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // a no-op once renamed
	if fi != nil || who == private {           // the exact mode, before it holds anything
		if err := f.Chmod(perm); err != nil {
			_ = f.Close()
			return err
		}
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil { // whole on disk before it takes the name
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// newTemp creates a file of its own next to path, as os.CreateTemp does,
// but with perm less the umask, as os.WriteFile gives, since it replaces
// path.
func newTemp(path string, perm fs.FileMode) (*os.File, error) {
	for range 100 {
		name := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"."+strconv.FormatUint(rand.Uint64(), 36))
		f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, perm)
		if !errors.Is(err, fs.ErrExist) {
			return f, err
		}
	}
	return nil, fmt.Errorf("%s: no free name for a temp file", path)
}

// linkEnd follows path while it is a link, to the file it ends at, which
// may not exist. A relative link is read from the folder it really is in,
// its own folder's links followed.
func linkEnd(path string) (string, error) {
	for range 40 {
		target, err := os.Readlink(path)
		if err != nil {
			return path, nil // not a link, or nothing there
		}
		if !filepath.IsAbs(target) {
			dir := filepath.Dir(path)
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
			target = filepath.Join(dir, target)
		}
		path = target
	}
	return "", fmt.Errorf("%s: too many links", path)
}

// readObject reads a JSON object, or returns nil when the file is missing.
// People edit such files, so one that is blank, or starts with a byte order
// mark, reads too. Numbers are read as domain.Numbers makes them, so they
// keep every digit.
func readObject(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) { // a file where a folder of the path should be
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	var obj map[string]any
	if len(bytes.TrimSpace(b)) > 0 {
		var notObject *json.UnmarshalTypeError
		if err := decodeJSON(b, &obj); errors.As(err, &notObject) {
			return nil, fmt.Errorf("%s: must hold a JSON object: fix it by hand", path)
		} else if err != nil {
			return nil, fmt.Errorf("%s: %w: fix it by hand", path, err)
		}
	}
	if obj == nil {
		obj = map[string]any{}
	}
	domain.Numbers(obj)
	return obj, nil
}

// decodeJSON reads one JSON value into v, numbers as json.Number.
func decodeJSON(b []byte, v any) error {
	if err := json.Unmarshal(b, new(json.RawMessage)); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}

// writeObject writes a JSON object, for who.
func writeObject(path string, obj map[string]any, who access) error {
	if obj == nil {
		obj = map[string]any{}
	}
	if err := writeJSON(path, obj, who); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// readStrict reads the JSON object at path into v, refusing keys v has no
// field for. People edit such files, so one that is blank, or starts with
// a byte order mark, reads too. Numbers are read as json.Number.
func readStrict(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, new(json.RawMessage)); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	d.DisallowUnknownFields()
	err = d.Decode(v)
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &typ) && typ.Field == "":
		return errors.New("must hold a JSON object")
	case errors.As(err, &typ):
		key := typ.Field[strings.LastIndex(typ.Field, ".")+1:] // the path leaves out map keys, such as a project's name
		return fmt.Errorf("%q cannot be a %s", key, typ.Value)
	case err != nil && strings.HasPrefix(err.Error(), "json: unknown field "):
		return errors.New("unknown key " + strings.TrimPrefix(err.Error(), "json: unknown field "))
	}
	return err
}

// readJSON reads path into v, leaving v alone when the file is missing.
func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = decodeJSON(b, v)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// writeJSON writes v indented, with &, < and > as they are, for the user
// only when private.
func writeJSON(path string, v any, who access) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return replace(path, buf.Bytes(), who)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// expandHome expands a leading ~ in path.
func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~")), nil
}

// shortenHome writes a path under the home folder as ~/…, so a file reads
// the same for anyone. A home folder that is a link counts under its own
// path too.
func shortenHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	homes := []string{home}
	if real, err := filepath.EvalSymlinks(home); err == nil && real != home {
		homes = append(homes, real)
	}
	for _, home := range homes {
		if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if rel == "." {
				return "~"
			}
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return path
}

// gitTimeout bounds one git command, so a stalled network never holds a
// run for long.
const gitTimeout = 2 * time.Minute

// attemptTimeout bounds how long an attempt of a git command that talks to
// a remote waits for the remote's first answer.
var attemptTimeout = 15 * time.Second

// repoEnv are the variables that point git at one repo, as a git hook sets
// them; nerve names each repo by its folder instead.
var repoEnv = []string{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_DIR", "GIT_GRAFT_FILE", "GIT_IMPLICIT_WORK_TREE",
	"GIT_INDEX_FILE", "GIT_NAMESPACE", "GIT_NO_REPLACE_OBJECTS", "GIT_OBJECT_DIRECTORY", "GIT_PREFIX",
	"GIT_REPLACE_REF_BASE", "GIT_SHALLOW_FILE", "GIT_WORK_TREE",
}

// askEnv are the variables that let git, ssh or a credential helper ask
// for a password: a program to ask with, as an editor such as VS Code sets
// one, or a display to open a dialog on.
var askEnv = []string{"GIT_ASKPASS", "SSH_ASKPASS", "DISPLAY", "WAYLAND_DISPLAY"}

// gitError is a git command that failed, with its exit code.
type gitError struct {
	code int
	msg  string
}

func (e *gitError) Error() string { return e.msg }

// exitCode is the exit code of a git command that failed, or -1 when it
// did not run to its end.
func exitCode(err error) int {
	var ge *gitError
	if errors.As(err, &ge) {
		return ge.code
	}
	return -1
}

// git runs git in dir, and returns what it printed, even when it fails. It
// never asks for a password: it has no terminal or display, and runs no
// askpass helper, nor ssh's, so a remote that needs one fails. The user's own ssh command is kept. It
// stops after gitTimeout, as gitWithin does.
func git(dir string, args ...string) (string, error) { return gitWithin(gitTimeout, dir, args...) }

// remoteCommands are the git commands that talk to a remote.
var remoteCommands = []string{"fetch", "push", "ls-remote"}

// errNoAnswer is a git command stopped at its bound before a remote
// answered, and errNotDone one stopped after.
var (
	errNoAnswer = errors.New("no answer")
	errNotDone  = errors.New("not done")
)

// gitWithin runs git as git does, stopping after timeout. A command that
// talks to a remote gets up to three attempts within it, since a network
// may drop one connection and take the next: git cannot bound a connect
// itself. The first two stop when the remote has not answered within
// attemptTimeout; once it answers, an attempt may take what is left. Trying
// again is safe: an attempt with no answer sent nothing.
func gitWithin(timeout time.Duration, dir string, args ...string) (string, error) {
	name := subcommand(args)
	if !slices.Contains(remoteCommands, name) {
		out, err := gitOnce(timeout, 0, dir, args...)
		if errors.Is(err, errNoAnswer) {
			return out, fmt.Errorf("git %s: no answer after %s", name, timeout)
		}
		return out, err
	}
	deadline := time.Now().Add(timeout)
	for attempts := 1; ; attempts++ {
		left := time.Until(deadline)
		answerWithin := attemptTimeout
		if attempts == 3 || answerWithin >= left {
			answerWithin = 0
		}
		out, err := gitOnce(left, answerWithin, dir, args...)
		switch {
		case errors.Is(err, errNotDone):
			return out, fmt.Errorf("git %s: not done after %s", name, timeout)
		case !errors.Is(err, errNoAnswer):
			return out, err
		case answerWithin == 0:
			noun := "attempts"
			if attempts == 1 {
				noun = "attempt"
			}
			return out, fmt.Errorf("git %s: no answer from the remote in %s, over %d %s", name, timeout, attempts, noun)
		}
	}
}

// gitOnce runs git once, stopping after timeout, or after answerWithin when
// it is not zero and no remote has answered by then. A stop returns
// errNotDone once a remote has answered, else errNoAnswer. A remote has
// answered once git traces its first packet, which over HTTPS and
// ssh is the remote's. Over git:// it is git's own request, so an attempt
// there is never tried again, and takes the whole budget. gitOnce takes no
// optional lock, so a git status never writes the index under the user's own
// git commands.
func gitOnce(timeout, answerWithin time.Duration, dir string, args ...string) (out string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.askPass="}, args...)...)
	cmd.Dir = dir
	// The user's traces go too: one aimed at fd 3 would look like the
	// remote's first answer, and one aimed at stderr would end up in nerve's
	// messages. The GIT_TRACE2 variables set to 0 also turn off a git
	// config's trace2 targets.
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(repoEnv, name) || slices.Contains(askEnv, name) || strings.HasPrefix(name, "GIT_TRACE")
	}), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never",
		"GIT_TRACE2=0", "GIT_TRACE2_EVENT=0", "GIT_TRACE2_PERF=0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) } // ssh too
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var heard atomic.Bool
	var trace *os.File
	if slices.Contains(remoteCommands, subcommand(args)) {
		r, w, err := os.Pipe()
		if err != nil {
			return "", err
		}
		defer func() { _ = r.Close() }()
		trace = w
		cmd.ExtraFiles = []*os.File{w} // fd 3
		cmd.Env = append(cmd.Env, "GIT_TRACE_PACKET=3")
		go func() {
			buf := make([]byte, 32<<10)
			for {
				n, err := r.Read(buf)
				if n > 0 {
					heard.Store(true)
				}
				if err != nil {
					return
				}
			}
		}()
		if answerWithin > 0 {
			t := time.AfterFunc(answerWithin, func() {
				if !heard.Load() {
					cancel()
				}
			})
			defer t.Stop()
		}
	}
	err = cmd.Start()
	if trace != nil {
		_ = trace.Close() // git holds its own copy
	}
	if err == nil {
		err = cmd.Wait()
	}
	if err != nil {
		if ctx.Err() != nil {
			if heard.Load() {
				return stdout.String(), errNotDone
			}
			return stdout.String(), errNoAnswer
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return stdout.String(), err
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = fmt.Sprintf("git %s: %v", subcommand(args), err)
		}
		return stdout.String(), &gitError{code: exit.ExitCode(), msg: msg}
	}
	return stdout.String(), nil
}

// subcommand is the git command args run, past the -c options before it.
func subcommand(args []string) string {
	for len(args) > 2 && args[0] == "-c" {
		args = args[2:]
	}
	return args[0]
}

// firstLine is the first line of an error, which for git says what failed.
func firstLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

func trim(s string) string { return strings.TrimSpace(s) }
