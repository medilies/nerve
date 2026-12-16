package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medilies/nerve/internal/brain/domain"
)

// Status says where the Brain is and what it holds that is not pushed, how
// the user's settings file stands, and how the target project stands: what
// waits for a sync, links, the team's skills, and drift. Outside a listed
// checkout, it lists the projects instead. It changes nothing.
func (a App) Status(ref ProjectRef, r Reporter) error {
	machine, err := a.Machine.Load()
	if err != nil {
		return err
	}
	m, err := a.Brain.Load()
	if err != nil {
		return err
	}
	if m.Projects == nil {
		m.Projects = map[string]*domain.Project{}
	}
	brain := Event{Kind: EvBrain, Path: a.Brain.Root(), Detail: a.Brain.State()}
	if unpushed.MatchString(brain.Detail) {
		brain.Fix = "nerve push"
	}
	r.Add(brain)
	if err := a.userStatus(m, r); err != nil {
		return err
	}
	l := loaded{machine: machine, m: m}
	tree, name, err := a.here(machine, ref.Dir)
	dirs := []string{tree.Top}
	if ref.Project != "" {
		if _, err := m.Project(ref.Project); err != nil {
			return err
		}
		name, err, dirs = ref.Project, nil, nil
		for _, c := range machine.Checkouts {
			if c.Project == name {
				dirs = append(dirs, c.Path)
			}
		}
	}
	if err != nil {
		a.listProjects(l, r)
		return nil
	}
	p := m.Projects[name]
	if p == nil {
		r.Add(Event{Kind: EvProblem, Path: tree.Top, Detail: fmt.Sprintf("project %s left the Brain: sync cleans this checkout", name)})
		return nil
	}
	r.Add(Event{Kind: EvProject, Project: name, Detail: m.Describe(p)})
	for _, dir := range dirs {
		if err := a.treeStatus(m, name, p, dir, dir == tree.Top, r); err != nil {
			return err
		}
	}
	return nil
}

// unpushed matches a Brain state that holds work push sends.
var unpushed = regexp.MustCompile(`(^|, )(uncommitted changes|\d+ commits? not pushed)`)

// treeStatus says how one checkout of project name stands: its sync state
// and what waits for sync, the command that syncs it, links that are not
// as they should be, the team's skills and agents, and drift. here says
// whether it is the checkout around the working directory.
func (a App) treeStatus(m domain.Manifest, name string, p *domain.Project, dir string, here bool, r Reporter) error {
	st, err := a.Machine.State(dir)
	if errors.Is(err, ErrUnreadable) {
		// Whose links and settings are there is unknown until a sync
		// starts the state again.
		r.Add(Event{Kind: EvCheckout, Path: dir, Project: name, Detail: "state unknown until nerve sync"})
		r.Add(Event{Kind: EvProblem, Path: dir, Detail: err.Error() + ": nerve sync replaces it"})
		return nil
	}
	if err != nil {
		return err
	}
	var events []Event
	pending := 0 // links and settings a sync would change
	wanted := map[string]bool{"skill nerve": true}
	for _, kind := range []string{"skill", "agent"} {
		for _, n := range *p.List(kind) {
			wanted[kind+" "+n] = true
		}
	}
	linked := map[string]bool{}
	for _, rel := range domain.SortedKeys(st.Links) {
		l := st.Links[rel]
		linked[l.Item()] = true
		path := filepath.Join(dir, rel)
		switch {
		case !a.Trees.Present(path) && !wanted[l.Item()]: // gone, and nerve would take it out anyway
		case !a.Trees.Present(path):
			pending++
			events = append(events, Event{Kind: EvItem, Project: name, Item: l.Item(), Detail: "gone from " + rel + ": nerve sync makes it again"})
		case a.ours(dir, rel, l) && !a.Trees.Exists(path):
			pending++
			events = append(events, Event{Kind: EvProblem, Path: path, Detail: fmt.Sprintf("it points at %s, which is gone: nerve sync makes it again, or says why not", l.Target)})
		case !wanted[l.Item()]:
			pending++
		}
	}
	// A listed item with nothing in its place waits for a sync, which links
	// it or says why not. One the team has in its place is a problem, as
	// sync reports it.
	for _, kind := range []string{"skill", "agent"} {
		for _, n := range append(slices.Clone(*p.List(kind)), "nerve") {
			l := domain.Link{Kind: kind, Name: n}
			if n == "nerve" && kind == "agent" || linked[l.Item()] {
				continue
			}
			path := filepath.Join(dir, l.Rel())
			_, isLink := a.Trees.LinkTarget(path)
			switch {
			case !a.Trees.Present(path):
				pending++
			case !isLink:
				events = append(events, teamHas(path, l))
			}
		}
	}
	for _, kind := range []string{"skill", "agent"} {
		for _, e := range a.othersItems(dir, kind, st) {
			e.Project = name
			events = append(events, e)
		}
	}
	cmd, err := a.Self.Command()
	if err != nil {
		return err
	}
	file := settingsPath(dir)
	rc, err := a.reconcile(file, domain.Want(m, p, cmd, a.Brain.Root()), st.FileState)
	if err != nil {
		return err
	}
	pending += len(rc.Changes)
	e := Event{Kind: EvCheckout, Path: dir, Project: name, Detail: syncState(st, a.Brain.Head())}
	switch {
	case pending == 0 && st.Commit != "": // behind only by pushes that change nothing here
		e.Detail = "synced at " + Short(st.Commit) + ", in step with the Brain"
	case pending > 0:
		e.Detail += "; " + waiting(pending)
	}
	if pending > 0 {
		e.Fix = "nerve sync"
		if here {
			e.Fix += " --here"
		}
	}
	r.Add(e)
	for _, e := range events {
		r.Add(e)
	}
	flag := ""
	if !here {
		flag = "--project " + name
	}
	for _, d := range rc.Drift {
		r.Add(driftEvent(d, file, flag))
	}
	return nil
}

// userStatus says how the user's settings file stands: what waits for a
// sync, and its drift. It says nothing of a file the Brain never gave any.
func (a App) userStatus(m domain.Manifest, r Reporter) error {
	st, err := a.Machine.UserState()
	if errors.Is(err, ErrUnreadable) {
		// What nerve wrote there is unknown until a sync starts the state
		// again, so status leaves the file alone.
		e := Event{Kind: EvUser, Path: domain.UserSettingsFile, Detail: "state unknown until nerve sync"}
		if path, perr := a.Machine.UserSettingsPath(); perr == nil {
			e.Path = path
		}
		r.Add(e)
		r.Add(Event{Kind: EvProblem, Detail: err.Error() + ": nerve sync replaces it"})
		return nil
	}
	if err != nil {
		return err
	}
	path, want, ok, err := a.userTarget(m, st)
	if !ok {
		if err != nil {
			r.Add(Event{Kind: EvProblem, Detail: err.Error()})
		}
		return nil
	}
	rc, err := a.reconcile(path, want, st)
	if err != nil {
		r.Add(Event{Kind: EvProblem, Detail: err.Error()})
		return nil
	}
	e := Event{Kind: EvUser, Path: path, Detail: "in step with the Brain"}
	if n := len(rc.Changes); n > 0 {
		e.Detail, e.Fix = waiting(n), "nerve sync"
	}
	r.Add(e)
	for _, d := range rc.Drift {
		r.Add(driftEvent(d, path, "--user"))
	}
	return nil
}

// waiting says how many changes wait for a sync.
func waiting(n int) string {
	if n == 1 {
		return "1 change waits"
	}
	return fmt.Sprintf("%d changes wait", n)
}

// driftEvent reports drift d in the settings file at path, with the
// command that keeps the change in the Brain, where one does, and the one
// that drops all drift there. flag is what a setting command takes to act
// there: "" for the checkout here, "--project <name>" or "--user".
func driftEvent(d domain.Drift, path, flag string) Event {
	drop := "drop all its drift by running nerve sync --here in it"
	switch flag {
	case "":
		drop = "drop all drift here with nerve sync --here"
	case "--user":
		drop = "drop all its drift with nerve sync"
	}
	key := domain.Dotted(d.Leaf)
	e := Event{Kind: EvDrift, Path: path, Key: key, Local: d.File, Brain: d.Brain, Fix: drop}
	if d.Item { // an item the Brain has, gone from here: one only here is personal
		e.Item = d.Brain
	}
	if domain.WrittenByNerve(d.Leaf) { // from a plugin or hook the project lists: no setting keeps it
		return e
	}
	verb, words := "set", []string{key, valueText(d.File)}
	switch {
	case d.Item:
		verb, words = "rm", []string{key + "=" + valueText(d.Brain)}
	case d.File == "unset":
		verb, words = "rm", []string{key}
	}
	e.Fix = "keep it with " + settingCommand(verb, flag, words) + ", or " + drop
	return e
}

// settingCommand is nerve setting verb with flag, then words, each as one
// shell word, after -- when one starts with -.
func settingCommand(verb, flag string, words []string) string {
	cmd := "nerve setting " + verb
	if flag != "" {
		cmd += " " + flag
	}
	if slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, "-") }) {
		cmd += " --"
	}
	for _, w := range words {
		cmd += " " + domain.ShellWord(w)
	}
	return cmd
}

// valueText is a value shown as JSON, as a user writes it on the command
// line: text that reads back as itself bare, else its JSON.
func valueText(shown string) string {
	var s string
	if json.Unmarshal([]byte(shown), &s) == nil && domain.ParseValue(s) == any(s) {
		return s
	}
	return shown
}
