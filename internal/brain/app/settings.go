package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/medilies/nerve/internal/brain/domain"
)

// onePlace refuses a use case told to act in two places at once: a named
// project, common, or common and every project.
func onePlace(project string, common, all bool) error {
	n := 0
	for _, set := range []bool{project != "", common, all} {
		if set {
			n++
		}
	}
	if n > 1 {
		return errors.New("--project, --common and --all each say where to act: pass one")
	}
	return nil
}

// settingKey reads a key the way a user writes it.
func settingKey(key string) ([]string, error) {
	path, err := domain.ParseKey(key)
	if err != nil {
		return nil, fmt.Errorf("setting %q %w", key, err)
	}
	return path, nil
}

// SetSetting sets a value in the target project's entry, or with common in
// common. It refuses a setting the Brain does not allow.
func (a App) SetSetting(ref ProjectRef, key string, v any, common bool, r Reporter) error {
	return a.changeSetting(ref, key, v, common, false, r, func(obj map[string]any, path []string) (map[string]any, error) {
		obj, err := domain.SetPath(obj, path, v)
		if err != nil {
			return nil, fmt.Errorf("%s %w", key, err)
		}
		return obj, nil
	})
}

// AddSetting adds one item to the list at key in the target project's entry,
// or with common in common. It refuses a setting the Brain does not allow.
func (a App) AddSetting(ref ProjectRef, key string, item any, common bool, r Reporter) error {
	return a.changeSetting(ref, key, item, common, true, r, func(obj map[string]any, path []string) (map[string]any, error) {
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

// changeSetting changes the settings of a project or common,
// as change does to one of them, and reports it, then syncs the listed
// checkout around the working directory when the change reaches it; item
// says change adds to a list.
func (a App) changeSetting(ref ProjectRef, key string, v any, common, item bool, r Reporter, change func(map[string]any, []string) (map[string]any, error)) error {
	if err := onePlace(ref.Project, common, false); err != nil {
		return err
	}
	here, err := a.reachedHere(ref, common)
	if err != nil {
		return err
	}
	if err := a.changeOneSetting(ref, key, v, common, item, r, change); err != nil {
		return err
	}
	return a.syncHere(here, r)
}

func (a App) changeOneSetting(ref ProjectRef, key string, v any, common, item bool, r Reporter, change func(map[string]any, []string) (map[string]any, error)) error {
	path, err := settingKey(key)
	if err != nil {
		return err
	}
	if domain.HasNull(v) {
		return fmt.Errorf("%s cannot hold null: to remove a setting, use setting rm", key)
	}
	changeAny := change
	change = func(obj map[string]any, path []string) (map[string]any, error) {
		was := domain.Misfits(obj)
		obj, err := changeAny(obj, path)
		if err != nil {
			return nil, err
		}
		for _, f := range domain.Misfits(obj) {
			switch {
			case slices.Contains(was, f): // a value that did not fit before stays for nerve check to report
			case f.Detail == domain.ListOfText:
				return nil, fmt.Errorf("%s %s: nerve setting add adds one item", f.Key, f.Detail)
			default:
				return nil, fmt.Errorf("%s %s", f.Key, f.Detail)
			}
		}
		return obj, nil
	}
	l, err := a.fresh(r)
	if err != nil {
		return err
	}
	k := domain.LeafKey(path)
	shown := domain.Dotted(k)
	message := func(where string) string {
		if item {
			return fmt.Sprintf("add an item to %s in %s", shown, where)
		}
		return fmt.Sprintf("set %s in %s", shown, where)
	}
	switch why := l.m.SettingRefusal(k, v); {
	case why == "":
	case domain.WrittenByNerve(k):
		return fmt.Errorf("%s is %s: %s", shown, why, domain.ShareNerves)
	default:
		return fmt.Errorf("%s is %s: run nerve allow add %s, or write it in %s yourself, where nerve keeps it as a personal setting", shown, why, domain.ShellWord(shown), domain.LocalSettings)
	}
	where, settings := "common", &l.m.Common
	if !common {
		project, p, err := a.project(l, ref)
		if err != nil {
			return err
		}
		where, settings = "project "+project, &p.Settings
	}
	before := *settings
	after, err := change(copySettings(before), path)
	if err == nil && showAt(before, path) == showAt(after, path) {
		err = errAlready
	}
	file := domain.ManifestFile + " (" + where + ")"
	if errors.Is(err, errAlready) {
		r.Add(Event{Kind: EvOK, Detail: fmt.Sprintf("%s already holds %s in %s", shown, domain.ShowValue(v), file)})
		return nil
	}
	if err != nil {
		return err
	}
	*settings = after
	if err := a.pushManifest(l.m, message(where), r); err != nil {
		return err
	}
	r.Add(Event{Kind: EvSetting, Path: file, Key: shown, Local: showAt(before, path), Brain: showAt(after, path)})
	return nil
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
// the target project, from common, or from common and every project.
func (a App) RemoveSetting(ref ProjectRef, arg string, common, all bool, r Reporter) error {
	if err := onePlace(ref.Project, common, all); err != nil {
		return err
	}
	here, err := a.reachedHere(ref, common || all)
	if err != nil {
		return err
	}
	if err := a.removeSetting(ref, arg, common, all, r); err != nil {
		return err
	}
	return a.syncHere(here, r)
}

func (a App) removeSetting(ref ProjectRef, arg string, common, all bool, r Reporter) error {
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
	l, err := a.fresh(r)
	if err != nil {
		return err
	}
	type layer struct {
		project  string // "" for common
		settings *map[string]any
	}
	var layers []layer
	if all || common {
		layers = append(layers, layer{"", &l.m.Common})
	}
	if all {
		for _, name := range domain.SortedKeys(l.m.Projects) {
			layers = append(layers, layer{name, &l.m.Projects[name].Settings})
		}
	} else if !common {
		name, p, err := a.project(l, ref)
		if err != nil {
			return err
		}
		layers = append(layers, layer{name, &p.Settings})
	}
	var dropped []Event
	for _, ly := range layers {
		if *ly.settings == nil || !domain.RemovePath(*ly.settings, path, item, hasValue) {
			continue
		}
		if len(*ly.settings) == 0 {
			*ly.settings = nil
		}
		dropped = append(dropped, Event{Kind: EvDropped, Project: ly.project, Item: "setting " + shown})
	}
	if len(dropped) == 0 {
		where := "common"
		switch {
		case all:
			where = "project nor common"
		case !common:
			where = "project " + layers[0].project
			if c := copySettings(l.m.Common); c != nil && domain.RemovePath(c, path, item, hasValue) {
				return fmt.Errorf("project %s does not hold %s, common does: take it out of every project with nerve setting rm --common %s", layers[0].project, shown, domain.ShellWord(arg))
			}
		}
		return fmt.Errorf("no %s holds %s", where, shown)
	}
	where := "common"
	switch {
	case all:
		where = "common and every project"
	case !common:
		where = "project " + layers[0].project
	}
	if err := a.pushManifest(l.m, fmt.Sprintf("remove %s from %s", shown, where), r); err != nil {
		return err
	}
	for _, e := range dropped {
		r.Add(e)
	}
	return nil
}
