package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/medilies/nerve/internal/brain/domain"
)

// SyncOptions say which checkouts a sync carries the Brain to, and how.
type SyncOptions struct {
	Dir   string // the working directory
	Here  bool   // only the checkout around Dir
	Force bool   // drop the Brain's work not pushed

	brainAsIs bool // carry the Brain as it is, without making it its remote's
}

// syncer carries one Brain to checkouts.
type syncer struct {
	App
	m    domain.Manifest
	r    Reporter
	self domain.Skill
	cmd  string
	here string // the checkout around the working directory, if any
}

// Sync makes the Brain equal to its remote, then carries it to the user's
// settings file and every checkout this machine lists, or only to the
// checkout around the working directory. A checkout that fails is
// reported, and the others still sync; what the run changed on this
// machine is saved either way. A sync that cannot run leaves the Brain as
// it is.
func (a App) Sync(o SyncOptions, r Reporter) error {
	// This machine's file names the Brain, and the checkout here.
	machine, err := a.Machine.Load()
	if err != nil {
		return err
	}
	var here domain.Checkout
	if o.Here {
		t, name, err := a.here(machine, o.Dir)
		if err != nil {
			return err
		}
		// A checkout it would refuse, it refuses before the Brain changes.
		if err := a.precheck(t); err != nil {
			return fmt.Errorf("%s: %w", t.Top, err)
		}
		here = domain.Checkout{Path: t.Top, Project: name}
	}
	if !o.brainAsIs {
		if err := a.Brain.Sync(o.Force, r); err != nil {
			return err
		}
	}
	l, err := a.load()
	if err != nil {
		return err
	}
	if err := refused(l.m, r); err != nil {
		return err
	}
	self, err := a.Self.Skill()
	if err != nil {
		return err
	}
	cmd, err := a.Self.Command()
	if err != nil {
		return err
	}
	s := &syncer{App: a, m: l.m, r: r, self: self, cmd: cmd, here: here.Path}
	checkouts := []domain.Checkout{here}
	var gone []Event // checkouts unlisted, reported once the machine file is saved
	if !o.Here {
		checkouts, gone = a.present(&l.machine)
		if t, err := a.Trees.Locate(o.Dir); err == nil {
			s.here = t.Top
		}
	}
	var errs []error
	if !o.Here {
		if err := a.syncUser(l.m, r); err != nil {
			r.Add(Event{Kind: EvProblem, Detail: err.Error()})
			errs = append(errs, errors.New("the user settings did not sync"))
		}
	}
	failed := 0
	for _, c := range checkouts {
		p := l.m.Projects[c.Project]
		if p == nil {
			why := fmt.Sprintf("project %s left the Brain", c.Project)
			if err := a.adopt(l.m, &domain.Project{}, c.Path, r); err != nil {
				r.Add(Event{Kind: EvProblem, Path: c.Path, Detail: err.Error()})
				failed++
				continue
			}
			if err := a.clean(c.Path, why, r); err != nil {
				r.Add(Event{Kind: EvProblem, Path: c.Path, Detail: err.Error()})
				failed++
				continue
			}
			l.machine.Checkouts = slices.DeleteFunc(l.machine.Checkouts, func(x domain.Checkout) bool { return x.Path == c.Path })
			gone = append(gone, Event{Kind: EvUnlisted, Project: c.Project, Path: c.Path, Detail: why, Fix: "nerve project add " + c.Project + ", in it, lists it again"})
			continue
		}
		if err := s.syncTree(c.Project, p, c.Path); err != nil {
			r.Add(Event{Kind: EvProblem, Path: c.Path, Detail: err.Error()})
			failed++
		}
	}
	if len(gone) > 0 {
		err := a.Machine.Save(l.machine)
		for _, e := range gone {
			if err != nil {
				break
			}
			// Its state goes once it is unlisted: a checkout still listed
			// keeps what nerve knows of it.
			if err = a.Machine.DropState(e.Path); err == nil {
				r.Add(e)
			}
		}
		errs = append(errs, err)
	}
	if failed > 0 {
		errs = append(errs, fmt.Errorf("%d of %d checkouts did not sync", failed, len(checkouts)))
	}
	return errors.Join(errs...)
}

// Push commits everything in the Brain with message, and pushes it to its
// upstream, once the Brain holds nothing check would report: other
// machines sync what it pushes. It refuses when the remote has commits the
// Brain lacks, unless force says to overwrite them.
func (a App) Push(message string, force bool, r Reporter) error {
	m, err := a.Brain.Load()
	if err != nil {
		return err
	}
	p, err := a.problems(m)
	if err != nil {
		return err
	}
	for _, e := range p {
		r.Add(problemEvent(e))
	}
	if len(p) > 0 {
		what := fmt.Sprintf("%d problems", len(p))
		if len(p) == 1 {
			what = "1 problem"
		}
		return fmt.Errorf("the Brain has %s, so nothing is pushed: fix each as it says; while brain.json has changes not pushed, edit it by hand", what)
	}
	return a.Brain.Push(message, force, r)
}

// refused reports each setting of m no list allows, and fails when there
// are any.
func refused(m domain.Manifest, r Reporter) error {
	p := m.Refusals()
	for _, e := range p {
		r.Add(problemEvent(e))
	}
	if len(p) > 0 {
		return fmt.Errorf("%d values in %s are refused: take each out as its problem says", len(p), domain.ManifestFile)
	}
	return nil
}

// present lists the checkouts machine lists that are still there. It
// unlists those that are gone, returning their events.
func (a App) present(machine *domain.Machine) ([]domain.Checkout, []Event) {
	var kept []domain.Checkout
	var gone []Event
	for _, c := range machine.Checkouts {
		if a.Trees.Exists(c.Path) {
			kept = append(kept, c)
			continue
		}
		gone = append(gone, Event{Kind: EvUnlisted, Project: c.Project, Path: c.Path})
	}
	machine.Checkouts = kept
	return slices.Clone(kept), gone
}

func problemEvent(p domain.Problem) Event {
	return Event{Kind: EvProblem, Path: p.Path, Key: p.Key, Detail: p.Detail}
}

// syncTree carries one project to one working tree and records what it did,
// even when a step fails part way.
func (s *syncer) syncTree(name string, p *domain.Project, dir string) (err error) {
	if err := s.refusals(s.m, p); err != nil {
		return err
	}
	tree, err := s.Trees.Locate(dir)
	if err != nil {
		return fmt.Errorf("git cannot locate it, so nerve leaves it as it is: %w; make it a git repo again, or move the folder away for nerve to unlist it", err)
	}
	if filepath.Clean(tree.Top) != filepath.Clean(dir) { // its links would sit below the exclude block's
		return fmt.Errorf("it is inside the git repo at %s, not its top: list %s in the machine file instead", tree.Top, tree.Top)
	}
	st, err := s.state(dir, s.r)
	if err != nil {
		return err
	}
	saved := false
	save := func() error {
		saved = true
		return s.Machine.SaveState(st)
	}
	defer func() {
		if !saved {
			if serr := save(); err == nil {
				err = serr
			}
		}
	}()
	st.Project, st.Repo = name, tree.Repo
	r := s.r
	c := &changes{Reporter: r}
	s.r = c
	defer func() { s.r = r }()
	if err := s.throughLink(dir); err != nil {
		return err
	}
	if err := s.Trees.CheckIgnored(dir); err != nil {
		return err
	}
	// A damaged block refuses the tree before any link is made.
	if err := s.exclude(tree, st.Links); err != nil {
		return err
	}
	links := []domain.Link{{Kind: "skill", Name: "nerve", Target: s.self.Dir}}
	for _, n := range p.Skills {
		l := domain.Link{Kind: "skill", Name: n}
		sk, err := s.skill(s.m, n)
		if err != nil {
			// One skill that cannot be had, say from a source offline,
			// costs only that skill, which keeps the link it had.
			why := "not linked: "
			if old, ok := st.Links[l.Rel()]; ok {
				links = append(links, old)
				why = "left as last linked: "
			}
			s.r.Add(Event{Kind: EvProblem, Path: filepath.Join(dir, l.Rel()), Detail: why + err.Error()})
			continue
		}
		l.Target = sk.Dir
		links = append(links, l)
	}
	for _, n := range p.Agents {
		file, _ := s.Brain.AgentFile(n)
		links = append(links, domain.Link{Kind: "agent", Name: n, Target: file})
	}
	// Whatever link did, even part way, git must not see it.
	excluded := false
	defer func() {
		if !excluded {
			if xerr := s.exclude(tree, st.Links); err == nil {
				err = xerr
			}
		}
	}()
	// A tree nerve has no state for, that already holds its links, is a
	// checkout that moved: what nerve linked there for a project before,
	// which may list other items, is nerve's, so the links no longer listed
	// go.
	if len(st.Links) == 0 && st.Settings == nil {
		left, err := s.leftLinks(dir)
		if err != nil {
			return err
		}
		for rel, l := range left {
			st.Links[rel] = l
		}
	}
	if err := s.link(dir, links, &st); err != nil {
		return err
	}
	excluded = true
	if err := s.exclude(tree, st.Links); err != nil {
		return err
	}
	want := domain.Want(s.m, p, s.cmd, s.Brain.Root())
	if err := s.writeSettings(settingsPath(dir), want, &st.FileState, s.r); err != nil {
		return err
	}
	st.Commit = s.Brain.Head()
	if err := save(); err != nil {
		return err
	}
	if c.n > 0 {
		s.r.Add(Event{Kind: EvSynced, Project: name, Path: dir, Target: st.Commit})
	} else {
		s.r.Add(Event{Kind: EvUpToDate, Project: name, Path: dir, Target: st.Commit})
	}
	return nil
}

// changes passes events on, counting those that say something changed.
type changes struct {
	Reporter
	n int
}

func (c *changes) Add(e Event) {
	if e.Kind != EvProblem && e.Kind != EvPersonal {
		c.n++
	}
	c.Reporter.Add(e)
}

// refusals says what a project lists that the Brain cannot give it, as
// check does, or nil.
func (a App) refusals(m domain.Manifest, p *domain.Project) error {
	var why []string
	for _, kind := range domain.ItemKinds {
		for _, item := range *p.List(kind) {
			if w := a.offers(m, kind, item); w != "" {
				why = append(why, w)
			}
		}
	}
	if len(why) == 0 {
		return nil
	}
	return errors.New(strings.Join(why, "; "))
}

// exclude keeps out of git the links of every working tree that shares
// tree's info/exclude: links, this tree's, and those nerve made in the
// repo's other worktrees. While some state cannot be read, the block keeps
// every line it has, since one may be that tree's.
func (a App) exclude(tree domain.Tree, links map[string]domain.Link) error {
	return a.Trees.SyncExclude(tree.Top, func(current []string) ([]string, error) {
		rels := map[string]bool{}
		for rel := range links {
			rels[rel] = true
		}
		states, unreadable, err := a.Machine.States()
		if err != nil {
			return nil, err
		}
		if unreadable {
			for _, rel := range current {
				rels[rel] = true
			}
		}
		for _, st := range states {
			if filepath.Clean(st.Path) == filepath.Clean(tree.Top) || st.Repo != tree.Repo || !a.Trees.Exists(st.Path) {
				continue
			}
			for rel := range st.Links {
				rels[rel] = true
			}
		}
		return domain.SortedKeys(rels), nil
	})
}

// reconcile reads the settings file at path, and works out what it should
// hold to match want, given what nerve last did to it.
func (a App) reconcile(path string, want map[string]any, st domain.FileState) (domain.Reconciliation, error) {
	current, err := a.Trees.ReadSettings(path)
	if err != nil {
		return domain.Reconciliation{}, err
	}
	return domain.Reconcile(current, st.Settings, want), nil
}

// writeSettings writes the settings file at path as the Brain wants it,
// over drift, and keeps personal settings. It reports each key it changes,
// with the value it had, and each personal setting the first time it sees
// it.
func (a App) writeSettings(path string, want map[string]any, st *domain.FileState, r Reporter) error {
	rc, err := a.reconcile(path, want, *st)
	if err != nil {
		return err
	}
	if rc.Write {
		if err := a.Trees.WriteSettings(path, rc.Result); err != nil {
			return err
		}
	}
	for _, c := range rc.Changes {
		r.Add(Event{Kind: EvSetting, Path: path, Key: c.Key, Local: c.Before, Brain: c.After})
	}
	names, shown := domain.PersonalKeys(rc.Personal)
	for _, n := range names {
		if slices.Contains(st.Personal, n) {
			continue
		}
		e := Event{Kind: EvPersonal, Path: path, Key: shown[n].Key, Local: shown[n].After}
		if shown[n].Item {
			e.Item = shown[n].After
		}
		r.Add(e)
	}
	st.Settings, st.Personal = rc.Next, names
	return nil
}

// userFile is where the user's own settings file is. It refuses one nerve
// would write somewhere else: a link, or one in a linked folder.
func (a App) userFile() (string, error) {
	path, err := a.Machine.UserSettingsPath()
	if err != nil {
		return "", fmt.Errorf("%s: %w", domain.UserSettingsFile, err)
	}
	paths := []string{filepath.Dir(path), path}
	if i := a.firstLink(paths); i >= 0 {
		return "", fmt.Errorf("%s is a link, so nerve would write elsewhere: make it a plain %s", paths[i], []string{"folder", "file"}[i])
	}
	return path, nil
}

// userTarget is the user's file and what the Brain wants there, given st,
// what nerve last did to it. ok is false when nerve leaves the file alone,
// as the Brain gives it nothing and nerve never wrote there, or when err
// says why nerve cannot write it.
func (a App) userTarget(m domain.Manifest, st domain.FileState) (path string, want map[string]any, ok bool, err error) {
	want = domain.UserWant(m, a.Brain.Root())
	if want == nil && st.Settings == nil {
		return "", nil, false, nil
	}
	if path, err = a.userFile(); err != nil {
		return "", nil, false, err
	}
	return path, want, true, nil
}

// firstLink is the index of the first of paths that is a link, through
// which nerve would write somewhere else; -1 when none is.
func (a App) firstLink(paths []string) int {
	for i, p := range paths {
		if _, ok := a.Trees.LinkTarget(p); ok {
			return i
		}
	}
	return -1
}

// userState is what nerve last did to the user's file. A state it cannot
// read is reported and started again, as at a first sync.
func (a App) userState(r Reporter) (domain.FileState, error) {
	st, err := a.Machine.UserState()
	if !errors.Is(err, ErrUnreadable) {
		return st, err
	}
	st = domain.FileState{}
	if err := a.Machine.SaveUserState(st); err != nil {
		return st, err
	}
	r.Add(Event{Kind: EvProblem, Detail: err.Error() + ": nerve starts it again, as at a first sync"})
	return st, nil
}

// syncUser carries the Brain's user settings to the user's file, and
// records what it did. It leaves alone a file the Brain never gave any.
func (a App) syncUser(m domain.Manifest, r Reporter) error {
	st, err := a.userState(r)
	if err != nil {
		return err
	}
	path, want, ok, err := a.userTarget(m, st)
	if !ok {
		return err
	}
	c := &changes{Reporter: r}
	if err := a.writeSettings(path, want, &st, c); err != nil {
		return err
	}
	if err := a.Machine.SaveUserState(st); err != nil {
		return err
	}
	kind := EvUserUpToDate
	if c.n > 0 {
		kind = EvUserSynced
	}
	r.Add(Event{Kind: kind, Path: path})
	return nil
}

// ours says whether the link at rel in dir is still the one nerve made: a
// link that points where nerve pointed it.
func (a App) ours(dir, rel string, l domain.Link) bool {
	target, ok := a.Trees.LinkTarget(filepath.Join(dir, rel))
	return ok && target == l.Target
}

// link makes dir hold each link, and removes the links nerve made that are
// no longer wanted. A link that is gone is made again. Where the team
// already has a skill or agent of that name, it leaves it, skips that item,
// and says so; a link someone pointed elsewhere is theirs, and left alone. A link that already
// points where nerve would point it, as one left by a checkout that moved,
// becomes nerve's.
func (s *syncer) link(dir string, links []domain.Link, st *domain.TreeState) error {
	ours := func(rel string) bool {
		l, ok := st.Links[rel]
		return ok && s.ours(dir, rel, l)
	}
	same := func(rel string, l domain.Link) bool {
		target, ok := s.Trees.LinkTarget(filepath.Join(dir, rel))
		return ok && target == l.Target
	}
	taken := func(rel string, l domain.Link) bool {
		return s.Trees.Present(filepath.Join(dir, rel)) && !ours(rel) && !same(rel, l)
	}
	next := map[string]domain.Link{}
	for _, l := range links {
		rel := l.Rel()
		path := filepath.Join(dir, rel)
		if taken(rel, l) {
			if _, isLink := s.Trees.LinkTarget(path); !isLink { // a link someone pointed elsewhere is theirs, left alone
				s.r.Add(teamHas(path, l))
			}
			continue
		}
		switch {
		case !same(rel, l):
			if err := s.Trees.Link(path, l.Target); err != nil {
				return err
			}
			s.r.Add(Event{Kind: EvLinked, Path: path, Target: l.Target})
		}
		next[rel] = l
		st.Links[rel] = l // ours from here on, should a later link collide
	}
	for _, rel := range domain.SortedKeys(st.Links) {
		if _, ok := next[rel]; ok || !ours(rel) {
			continue
		}
		path := filepath.Join(dir, rel)
		if err := s.Trees.Remove(path); err != nil {
			return err
		}
		s.r.Add(Event{Kind: EvRemoved, Path: path})
	}
	st.Links = next
	return nil
}

// teamHas is the problem of an item the team has where nerve would link
// one of the Brain's.
func teamHas(path string, l domain.Link) Event {
	if l.Kind == "skill" && l.Name == "nerve" {
		return Event{Kind: EvProblem, Path: path, Detail: "the team has a skill named nerve, so nerve's own is not linked here"}
	}
	return Event{Kind: EvProblem, Path: path, Detail: fmt.Sprintf("the team has it, so %s %s is not linked here: rename yours in the Brain to use it", l.Kind, l.Name)}
}

// precheck refuses, writing nothing, a working tree a sync or a clean
// would refuse part way: a link where nerve writes, a settings file git
// sees, or an exclude block someone damaged.
func (a App) precheck(t domain.Tree) error {
	if err := a.throughLink(t.Top); err != nil {
		return err
	}
	if err := a.Trees.CheckIgnored(t.Top); err != nil {
		return err
	}
	return a.Trees.SyncExclude(t.Top, func(current []string) ([]string, error) { return current, nil })
}

// throughLink refuses a tree where a folder or file nerve writes is a link:
// nerve would write outside the tree, and git would see what it made.
func (a App) throughLink(dir string) error {
	rels := append(slices.Clone(domain.TreeFolders), domain.LocalSettings)
	paths := make([]string, len(rels))
	for i, rel := range rels {
		paths[i] = filepath.Join(dir, rel)
	}
	i := a.firstLink(paths)
	if i < 0 {
		return nil
	}
	what := "folder"
	if rels[i] == domain.LocalSettings {
		what = "file"
	}
	return fmt.Errorf("%s is a link, so nerve would write outside the tree: make it a plain %s", rels[i], what)
}

// clean takes out of a working tree what nerve put there: its links that
// still point where it pointed them, its share of the exclude block, and
// the settings it wrote that were not changed since. Folders and the
// settings file stay, even left empty.
func (a App) clean(dir, why string, r Reporter) error {
	st, err := a.state(dir, r)
	if err != nil {
		return err
	}
	if a.Trees.Exists(dir) {
		if err := a.throughLink(dir); err != nil {
			return err
		}
		for _, rel := range domain.SortedKeys(st.Links) {
			if !a.ours(dir, rel, st.Links[rel]) {
				continue
			}
			path := filepath.Join(dir, rel)
			if err := a.Trees.Remove(path); err != nil {
				return err
			}
			r.Add(Event{Kind: EvRemoved, Path: path})
		}
		tree, err := a.Trees.Locate(dir)
		switch {
		case err == nil:
			if err := a.exclude(tree, nil); err != nil {
				return err
			}
		case st.Repo != "" && a.Trees.Exists(st.Repo): // its block is still there
			r.Add(Event{Kind: EvProblem, Path: dir, Detail: fmt.Sprintf("git cannot locate it, so nerve's lines for it stay in %s: %v", filepath.Join(st.Repo, "info", "exclude"), err)})
		}
		path := settingsPath(dir)
		current, err := a.Trees.ReadSettings(path)
		if err != nil {
			return err
		}
		// The file stays, if only as {}: nerve never deletes it.
		if rest, changed := domain.Strip(current, st.Settings); current != nil && changed {
			if rest == nil {
				rest = map[string]any{}
			}
			if err := a.Trees.WriteSettings(path, rest); err != nil {
				return err
			}
			was, now := domain.Leaves(current), domain.Leaves(rest)
			for _, k := range domain.SortedKeys(was) {
				e := Event{Kind: EvSetting, Path: path, Key: domain.Dotted(k), Local: domain.ShowValue(was[k]), Brain: "unset"}
				if v, ok := now[k]; ok {
					if reflect.DeepEqual(v, was[k]) {
						continue
					}
					e.Brain = domain.ShowValue(v)
				}
				r.Add(e)
			}
		}
	}
	if err := a.Machine.DropState(dir); err != nil {
		return err
	}
	r.Add(Event{Kind: EvCleaned, Path: dir, Detail: why})
	return nil
}
