package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/medilies/nerve/internal/brain/domain"
)

// settingKey reads a key the way a user writes it.
func settingKey(key string) ([]string, error) {
	path, err := domain.ParseKey(key)
	if err != nil {
		return nil, fmt.Errorf("setting %q %w", key, err)
	}
	return path, nil
}

// SetSetting sets a value in the target project's entry, or in the user
// settings. It refuses a setting the Brain does not allow.
func (a App) SetSetting(ref ProjectRef, key string, v any, r Reporter) error {
	return a.changeSetting(ref, key, v, "set", r, func(obj map[string]any, path []string) (map[string]any, error) {
		obj, err := domain.SetPath(obj, path, v)
		if err != nil {
			return nil, fmt.Errorf("%s %w", key, err)
		}
		return obj, nil
	})
}

// AddSetting adds one item to the list at key in the target project's entry,
// or in the user settings. It refuses a setting the Brain does not allow.
func (a App) AddSetting(ref ProjectRef, key string, item any, r Reporter) error {
	return a.changeSetting(ref, key, item, "add an item to", r, func(obj map[string]any, path []string) (map[string]any, error) {
		obj, added, err := domain.AddPath(obj, path, item)
		switch {
		case err != nil:
			return nil, fmt.Errorf("%s %w", key, err)
		case !added:
			return nil, errAlready
		}
		return obj, nil
	})
}

// errAlready is a list that holds the item already: nothing to save.
var errAlready = errors.New("already there")

// changeSetting changes the settings of a project or the user settings, as
// change does, and reports it, then syncs the file the change reaches; verb
// names the change in the commit message.
func (a App) changeSetting(ref ProjectRef, key string, v any, verb string, r Reporter, change func(map[string]any, []string) (map[string]any, error)) error {
	path, err := settingKey(key)
	if err != nil {
		return err
	}
	if domain.HasNull(v) {
		return fmt.Errorf("%s cannot hold null: to remove a setting, use setting rm", key)
	}
	here, err := a.settingPrecheck(ref)
	if err != nil {
		return err
	}
	l, err := a.fresh(r)
	if err != nil {
		return err
	}
	k := domain.LeafKey(path)
	shown := domain.Dotted(k)
	if why := l.m.SettingRefusal(k, v); why != "" {
		return refusal(k, why, ref.User)
	}
	project, settings, err := a.settingsOf(&l, ref)
	if err != nil {
		return err
	}
	before := *settings
	after, err := change(copySettings(before), path)
	if err == nil {
		err = misfit(before, after)
	}
	if err == nil && showAt(before, path) == showAt(after, path) {
		err = errAlready
	}
	file := domain.ManifestFile + " (" + place(project) + ")"
	if errors.Is(err, errAlready) {
		r.Add(Event{Kind: EvOK, Detail: fmt.Sprintf("%s already holds %s in %s", shown, domain.ShowValue(v), file)})
		return a.syncSetting(ref, here, l.m, r)
	}
	if err != nil {
		return err
	}
	*settings = after
	if err := a.pushManifest(l.m, fmt.Sprintf("%s %s in %s", verb, shown, place(project)), r); err != nil {
		return err
	}
	r.Add(Event{Kind: EvSetting, Path: file, Key: shown, Local: showAt(before, path), Brain: showAt(after, path)})
	return a.syncSetting(ref, here, l.m, r)
}

// refusal says why the Brain cannot hold the setting at leaf key k, and
// what to do instead; user says it was meant for the user settings.
func refusal(k, why string, user bool) error {
	shown := domain.Dotted(k)
	switch cause := domain.NerveWritesIt(k, user); {
	case cause != "" && user:
		return fmt.Errorf("%s is %s: %s; write it in %s yourself, where nerve keeps it as a personal setting", shown, why, cause, domain.UserSettingsFile)
	case cause != "":
		return fmt.Errorf("%s is %s: %s", shown, why, cause)
	}
	file := domain.LocalSettings
	if user {
		file = domain.UserSettingsFile
	}
	return fmt.Errorf("%s is %s: run nerve allow add %s, or write it in %s yourself, where nerve keeps it as a personal setting", shown, why, domain.ShellWord(shown), file)
}

// misfit says which value after holds that Claude Code would refuse, and
// before did not: one that did not fit before stays for nerve check to
// report.
func misfit(before, after map[string]any) error {
	was := domain.Misfits(before)
	for _, f := range domain.Misfits(after) {
		switch {
		case slices.Contains(was, f):
		case f.Detail == domain.ListOfText:
			return fmt.Errorf("%s %s: nerve setting add adds one item", f.Key, f.Detail)
		default:
			return fmt.Errorf("%s %s", f.Key, f.Detail)
		}
	}
	return nil
}

// settingPrecheck refuses a setting command told to act in two places, or
// whose sync would refuse the file it reaches, before anything changes. It
// returns the listed checkout around the working directory that a change
// to a project reaches, if any.
func (a App) settingPrecheck(ref ProjectRef) (string, error) {
	if !ref.User {
		return a.reachedHere(ref, false)
	}
	if ref.Project != "" {
		return "", errors.New("--project and --user each say where to act: pass one")
	}
	path, err := a.userFile()
	if err != nil {
		return "", err
	}
	_, err = a.Trees.ReadSettings(path)
	return "", err
}

// syncSetting syncs the file a setting command changed, once it has
// pushed: the user's file, or the checkout here it reached.
func (a App) syncSetting(ref ProjectRef, here string, m domain.Manifest, r Reporter) error {
	if ref.User {
		if err := refused(m, r); err != nil {
			return err
		}
		return a.syncUser(m, r)
	}
	return a.syncHere(here, r)
}

// settingsOf returns the project a setting command acts on, "" for the user
// settings, and the settings there.
func (a App) settingsOf(l *loaded, ref ProjectRef) (string, *map[string]any, error) {
	if ref.User {
		return "", &l.m.UserSettings, nil
	}
	name, p, err := a.project(*l, ref)
	if err != nil {
		return "", nil, err
	}
	return name, &p.Settings, nil
}

// place names the settings of project as messages say it: "" is the user
// settings.
func place(project string) string {
	if project == "" {
		return "user settings"
	}
	return "project " + project
}

// showAt shows the value at a path of keys in settings, an object included,
// as JSON, or "unset".
func showAt(settings map[string]any, path []string) string {
	var v any = settings
	for _, key := range path {
		o, _ := v.(map[string]any)
		x, ok := o[key]
		if !ok {
			return "unset"
		}
		v = x
	}
	return domain.ShowValue(v)
}

// copySettings deep-copies settings, so a change that fails leaves them
// as they were.
func copySettings(s map[string]any) map[string]any {
	if s == nil {
		return nil
	}
	return domain.Unflatten(domain.Leaves(s))
}

// RemoveSetting removes a key, or with key=value one item of a list, from
// the target project or the user settings, then syncs the file the change
// reaches.
func (a App) RemoveSetting(ref ProjectRef, arg string, r Reporter) error {
	key, raw, hasValue := domain.CutItem(arg)
	path, err := settingKey(key)
	if err != nil {
		return err
	}
	var item any
	shown := domain.Dotted(domain.LeafKey(path))
	if hasValue {
		item = domain.ParseValue(raw)
		shown += "=" + raw
	}
	here, err := a.settingPrecheck(ref)
	if err != nil {
		return err
	}
	l, err := a.fresh(r)
	if err != nil {
		return err
	}
	project, settings, err := a.settingsOf(&l, ref)
	if err != nil {
		return err
	}
	if *settings == nil || !domain.RemovePath(*settings, path, item, hasValue) {
		if u := copySettings(l.m.UserSettings); !ref.User && u != nil && domain.RemovePath(u, path, item, hasValue) {
			return fmt.Errorf("%s does not hold %s, the user settings do: take it out with %s", place(project), shown, settingCommand("rm", "--user", []string{arg}))
		}
		if ref.User {
			return notInUser(l.m, shown, arg, path, item, hasValue)
		}
		return fmt.Errorf("no %s holds %s", place(project), shown)
	}
	if len(*settings) == 0 {
		*settings = nil
	}
	if err := a.pushManifest(l.m, fmt.Sprintf("remove %s from %s", shown, place(project)), r); err != nil {
		return err
	}
	r.Add(Event{Kind: EvDropped, Project: project, Item: "setting " + shown})
	return a.syncSetting(ref, here, l.m, r)
}

// notInUser says the user settings do not hold shown, and names the
// projects that do, with the command that takes it out of each.
func notInUser(m domain.Manifest, shown, arg string, path []string, item any, hasValue bool) error {
	var names, cmds []string
	for _, name := range domain.SortedKeys(m.Projects) {
		if s := copySettings(m.Projects[name].Settings); s != nil && domain.RemovePath(s, path, item, hasValue) {
			names = append(names, name)
			cmds = append(cmds, settingCommand("rm", "--project "+name, []string{arg}))
		}
	}
	switch len(names) {
	case 0:
		return fmt.Errorf("the user settings do not hold %s", shown)
	case 1:
		return fmt.Errorf("the user settings do not hold %s, project %s does: take it out with %s", shown, names[0], cmds[0])
	}
	who := strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	return fmt.Errorf("the user settings do not hold %s, projects %s do: take it out with %s", shown, who, strings.Join(cmds, ", or "))
}
