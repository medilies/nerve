package domain_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/medilies/nerve/internal/brain/domain"
)

// obj reads a JSON object, as settings files hold them.
func obj(t *testing.T, s string) map[string]any {
	if t != nil {
		t.Helper()
	}
	if s == "" {
		return nil
	}
	o, ok := domain.ParseValue(s).(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object", s)
	}
	return o
}

func text(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func driftKeys(drift []domain.Drift) []string {
	var k []string
	for _, d := range drift {
		k = append(k, domain.Dotted(d.Leaf))
	}
	return k
}

func keys(changes []domain.Change) []string {
	var k []string
	for _, c := range changes {
		k = append(k, c.Key)
	}
	return k
}

func TestReconcileOverwritesDriftAndSaysWhich(t *testing.T) {
	current := obj(t, `{"model": "sonnet", "permissions": {"allow": ["Bash(make)"]}}`) // changed here since
	last := obj(t, `{"model": "opus", "permissions": {"allow": ["Read"]}}`)
	want := obj(t, `{"model": "opus", "effortLevel": "high", "permissions": {"allow": ["Read"]}}`) // the Brain added a key

	rc := domain.Reconcile(current, last, want)

	if got := text(rc.Result); got != `{"effortLevel":"high","model":"opus","permissions":{"allow":["Bash(make)","Read"]}}` {
		t.Errorf("result is %s, want the Brain's values over the drift, and the approval kept", got)
	}
	if got := text(rc.Next); got != text(want) {
		t.Errorf("next is %s, want what the Brain wants", got)
	}
	if got := driftKeys(rc.Drift); !reflect.DeepEqual(got, []string{"model", "permissions.allow"}) {
		t.Errorf("drift is %v", got)
	}
	if d := rc.Drift[0]; d.Brain != `"opus"` || d.File != `"sonnet"` {
		t.Errorf("model drifts from %s to %s, want from the Brain's to the file's", d.Brain, d.File)
	}
	if got := keys(rc.Changes); !reflect.DeepEqual(got, []string{"effortLevel", "model", "permissions.allow"}) || !rc.Write {
		t.Errorf("changes are %v (write %v)", got, rc.Write)
	}
}

func TestReconcileOverwritesAtNervesFirstWrite(t *testing.T) {
	current := obj(t, `{"model": "sonnet", "outputStyle": "terse"}`)

	rc := domain.Reconcile(current, nil, obj(t, `{"model": "opus"}`))

	if got := text(rc.Result); got != `{"model":"opus","outputStyle":"terse"}` {
		t.Errorf("result is %s, want the Brain's model and the file's own key", got)
	}
	if len(rc.Changes) != 1 || rc.Changes[0] != (domain.Change{Key: "model", Before: `"sonnet"`, After: `"opus"`}) {
		t.Errorf("changes are %+v, want model with the value it had", rc.Changes)
	}
}

func TestReconcileKeepsAsPersonalASettingThatLeftTheBrainChanged(t *testing.T) {
	rc := domain.Reconcile(obj(t, `{"model": "sonnet"}`), obj(t, `{"model": "opus"}`), map[string]any{})

	if text(rc.Result) != `{"model":"sonnet"}` || text(rc.Personal) != `{"model":"sonnet"}` || rc.Write || len(rc.Drift) > 0 {
		t.Errorf("result %s, personal %s, write %v, drift %v: want the changed value kept as personal", text(rc.Result), text(rc.Personal), rc.Write, rc.Drift)
	}
}

func TestReconcileKeepsPersonalSettingsAndSaysWhich(t *testing.T) {
	current := obj(t, `{"outputStyle": "terse", "permissions": {"allow": ["Read", "Bash(make)"]}}`)
	written := obj(t, `{"permissions": {"allow": ["Read"]}}`)

	rc := domain.Reconcile(current, written, written)

	if len(rc.Drift) > 0 || rc.Write || text(rc.Next) != text(written) {
		t.Errorf("drift %v, write %v, next %s: want the personal settings left out of both", rc.Drift, rc.Write, text(rc.Next))
	}
	if got := text(rc.Personal); got != `{"outputStyle":"terse","permissions":{"allow":["Bash(make)"]}}` {
		t.Errorf("personal is %s", got)
	}
}

func TestReconcileRevokesWhatLeftTheBrain(t *testing.T) {
	written := obj(t, `{"model": "opus", "permissions": {"deny": ["Cron"]}}`)

	rc := domain.Reconcile(written, written, obj(t, `{"model": "opus"}`))

	if text(rc.Result) != `{"model":"opus"}` || !rc.Write || rc.Next == nil {
		t.Errorf("result is %s (write %v), want the deny list revoked", text(rc.Result), rc.Write)
	}
	if got := rc.Changes; len(got) != 1 || got[0].After != "unset" {
		t.Errorf("changes are %v, want permissions.deny unset", got)
	}
}

func TestReconcileLeavesAMatchingFileAlone(t *testing.T) {
	same := obj(t, `{"model": "opus"}`)
	if rc := domain.Reconcile(same, same, same); rc.Write || len(rc.Changes)+len(rc.Drift) > 0 {
		t.Errorf("a file that matches is rewritten: %+v", rc)
	}
	if rc := domain.Reconcile(nil, nil, map[string]any{}); rc.Write || rc.Next != nil {
		t.Errorf("an empty file is created: %+v", rc)
	}
	if rc := domain.Reconcile(nil, nil, same); !rc.Write {
		t.Errorf("a missing file is not written")
	}
}

func TestStripTakesOnlyWhatNerveWroteUnchanged(t *testing.T) {
	current := obj(t, `{"model": "sonnet", "effortLevel": "high", "outputStyle": "terse"}`)
	last := obj(t, `{"model": "opus", "effortLevel": "high"}`)

	rest, changed := domain.Strip(current, last)

	if text(rest) != `{"model":"sonnet","outputStyle":"terse"}` || !changed {
		t.Errorf("left %s (changed %v), want the user's own and the drifted key", text(rest), changed)
	}
	if _, changed := domain.Strip(obj(t, `{"a": 1}`), nil); changed {
		t.Errorf("Strip took keys nerve never wrote")
	}
}

func TestReconcileTakesAnEmptyObjectForNoSetting(t *testing.T) {
	current := obj(t, `{"permissions": {}}`)

	rc := domain.Reconcile(current, nil, obj(t, `{"permissions": {"deny": ["X"]}}`))

	if len(rc.Drift) > 0 || text(rc.Result) != `{"permissions":{"deny":["X"]}}` {
		t.Errorf("drift %v, result %s", rc.Drift, text(rc.Result))
	}
	if text(current) != `{"permissions":{}}` {
		t.Errorf("Reconcile changed the file it read: %s", text(current))
	}
	if rc := domain.Reconcile(current, nil, nil); len(rc.Drift)+len(rc.Changes) > 0 || rc.Write {
		t.Errorf("an empty object the Brain lacks drifts: %+v", rc)
	}
}

// TestReconcileProperties checks Reconcile on every file, last write and
// Brain made of a few values, as a property: it is idempotent and leaves no
// drift, it keeps the file's own settings and items, it writes what a fresh
// file gets plus the personal settings, and Strip leaves only personal
// settings.
func TestReconcileProperties(t *testing.T) {
	checkReconcile(t,
		[]string{"", `1`, `2`, `["p"]`, `["p","q"]`, `{}`, `{"c":1}`},
		[]string{"", `[]`, `["p"]`, `["q","p"]`, `[{"h":1},"p"]`})
}

// TestReconcilePropertiesWithNestedKeys checks the same properties on
// settings nested a level or two, as permissions and hooks are.
func TestReconcilePropertiesWithNestedKeys(t *testing.T) {
	checkReconcile(t,
		[]string{"", `1`, `{"c":1}`, `{"c":2}`, `{"c":["p"]}`, `{"c":["q","p"]}`, `{"c":{"d":1}}`, `{"c":{}}`, `{"c":1,"e":["p"]}`, `{"c":1,"f":2}`},
		[]string{"", `{"c":["p"]}`, `{"c":{"d":["p","q"]}}`})
}

// checkReconcile checks the properties of TestReconcileProperties on every
// triple of layers that hold a, b, both or neither, with a and b taking each
// of their values.
func checkReconcile(t *testing.T, aValues, bValues []string) {
	t.Helper()
	var as, bs []any
	for _, v := range aValues {
		as = append(as, value(t, v))
	}
	for _, v := range bValues {
		bs = append(bs, value(t, v))
	}
	var layers []map[string]any
	for _, a := range as {
		for _, b := range bs {
			l := map[string]any{}
			if a != nil {
				l["a"] = a
			}
			if b != nil {
				l["b"] = b
			}
			layers = append(layers, l)
		}
	}
	layers = append(layers, nil) // no file at all
	for _, current := range layers {
		for _, last := range layers {
			for _, want := range layers {
				name := text(current) + " " + text(last) + " " + text(want)
				rc := domain.Reconcile(copyObj(current), last, want)

				written := current
				if rc.Write {
					written = rc.Result
				}
				again := domain.Reconcile(copyObj(written), rc.Next, want)
				if again.Write || len(again.Changes) > 0 || len(again.Drift) > 0 || text(again.Next) != text(rc.Next) || text(again.Personal) != text(rc.Personal) {
					t.Fatalf("%s: not idempotent: %+v, then %+v", name, rc, again)
				}

				keepsTheFilesOwn(t, name, current, last, want, written)

				fresh := domain.Reconcile(nil, nil, want)
				if wantResult := domain.Merge(fresh.Result, rc.Personal); text(unordered(rc.Result)) != text(unordered(wantResult)) {
					t.Fatalf("%s: wrote %s, want %s", name, text(rc.Result), text(wantResult))
				}

				rest, _ := domain.Strip(written, rc.Next)
				personal := domain.Leaves(rc.Personal)
				for k := range domain.Leaves(rest) {
					if _, mine := personal[k]; !emptyLeaf(rest, k) && !mine {
						t.Fatalf("%s: Strip left %s, which is not personal", name, domain.Dotted(k))
					}
				}
			}
		}
	}
}

// value reads JSON as a settings file holds it, or nil for "".
func value(t *testing.T, s string) any {
	t.Helper()
	if s == "" {
		return nil
	}
	return domain.ParseValue(s)
}

// unordered sorts every list in v, since the order of a list's items is
// the file's.
func unordered(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range t {
			out[k] = unordered(x)
		}
		return out
	case []any:
		out := slices.Clone(t)
		slices.SortFunc(out, func(a, b any) int { return strings.Compare(text(a), text(b)) })
		return out
	}
	return v
}

func copyObj(o map[string]any) map[string]any {
	if o == nil {
		return nil
	}
	return obj(nil, text(o))
}

// keepsTheFilesOwn checks that written keeps each setting and list item of
// current that neither last nor want holds, and each setting changed since
// last that want does not set. It skips what the Brain replaces: a leaf
// want sets as a value, one on the path of one of want's, and one Reconcile
// takes as a whole since last held another shape there.
func keepsTheFilesOwn(t *testing.T, name string, current, last, want, written map[string]any) {
	t.Helper()
	have, prev, goal, kept := domain.Leaves(current), domain.Leaves(last), domain.Leaves(want), domain.Leaves(written)
	for k, v := range have {
		if o, ok := v.(map[string]any); (ok && len(o) == 0) || onPathOf(k, goal) {
			continue
		}
		w, inWant := goal[k]
		l, inLast := prev[k]
		wantList, wantIsList := w.([]any)
		lastList, lastIsList := l.([]any)
		list, isList := v.([]any)
		keptList, _ := kept[k].([]any)
		switch {
		case replacedWhole(k, prev, goal):
			continue
		case isList && len(list) == 0 && !inWant && !inLast:
			if _, ok := kept[k]; !ok {
				t.Fatalf("%s: dropped the file's own empty list %s", name, domain.Dotted(k))
			}
		case isList && (!inWant || wantIsList) && (!inLast || lastIsList):
			for _, x := range list {
				if !hasItem(lastList, x) && !hasItem(wantList, x) && !hasItem(keptList, x) {
					t.Fatalf("%s: dropped the file's own item %s of %s", name, text(x), domain.Dotted(k))
				}
			}
		case !inWant && (!inLast || !reflect.DeepEqual(v, l)) && !reflect.DeepEqual(kept[k], v):
			t.Fatalf("%s: dropped the file's own %s", name, domain.Dotted(k))
		}
	}
}

// onPathOf says whether a leaf of layer lies on k's path, above or below it.
func onPathOf(k string, layer map[string]any) bool {
	for j := range layer {
		if strings.HasPrefix(k, j+domain.Sep) || strings.HasPrefix(j, k+domain.Sep) {
			return true
		}
	}
	return false
}

// replacedWhole says whether a leaf of last lies on k's path, so that
// Reconcile takes the setting above both as a whole, and want sets it.
func replacedWhole(k string, last, want map[string]any) bool {
	for j := range last {
		root := ""
		switch {
		case strings.HasPrefix(k, j+domain.Sep):
			root = j
		case strings.HasPrefix(j, k+domain.Sep):
			root = k
		default:
			continue
		}
		for g := range want {
			if g == root || strings.HasPrefix(g, root+domain.Sep) {
				return true
			}
		}
	}
	return false
}

func hasItem(l []any, x any) bool {
	return slices.ContainsFunc(l, func(y any) bool { return reflect.DeepEqual(x, y) })
}

func emptyLeaf(o map[string]any, k string) bool {
	v, ok := domain.Leaves(o)[k].(map[string]any)
	return ok && len(v) == 0
}

func TestReconcileTakesAValueAndAnObjectAtOneKeyAsAWhole(t *testing.T) {
	rc := domain.Reconcile(obj(t, `{"a": 1}`), nil, obj(t, `{"a": {"b": 2}}`))

	if text(rc.Result) != `{"a":{"b":2}}` || len(rc.Drift) != 1 || rc.Drift[0] != (domain.Drift{Leaf: "a", Brain: `{"b":2}`, File: "1"}) {
		t.Errorf("result %s, drift %+v, want the Brain's object over the file's value, as drift of a", text(rc.Result), rc.Drift)
	}
	written := obj(t, `{"a": {"b": 2}}`)
	rc = domain.Reconcile(written, written, obj(t, `{"a": 1}`))
	if text(rc.Result) != `{"a":1}` || len(rc.Drift) > 0 || len(rc.Changes) != 1 || rc.Changes[0].Key != "a" {
		t.Errorf("result %s, drift %v, changes %+v", text(rc.Result), rc.Drift, rc.Changes)
	}
}

func TestMergeLaysObjectsJoinsArraysAndLetsLaterValuesWin(t *testing.T) {
	got := domain.Merge(
		obj(t, `{"model": "opus", "permissions": {"deny": ["A", "B"], "ask": ["X"]}}`),
		obj(t, `{"model": "sonnet", "permissions": {"deny": ["B", "C"]}}`),
	)
	if text(got) != `{"model":"sonnet","permissions":{"ask":["X"],"deny":["A","B","C"]}}` {
		t.Errorf("merged %s", text(got))
	}
}

func TestWantLaysTheProjectThenNerveAndLeavesUserSettingsOut(t *testing.T) {
	m := domain.Manifest{
		UserSettings: obj(t, `{"effortLevel": "high", "permissions": {"deny": ["NotebookEdit"]}}`),
		Hooks:        map[string]domain.Hook{"fmt": {Event: "PostToolUse", Matcher: "Edit", Command: "{{brain}}/hooks/fmt.sh"}},
	}
	p := &domain.Project{
		Settings: obj(t, `{"model": "sonnet", "permissions": {"deny": ["Cron"]}}`),
		Hooks:    []string{"fmt"},
		Plugins:  []string{"gopls@claude-plugins-official"},
	}

	got := domain.Want(m, p, "nerve status --hook", "/b")

	want := `{"enabledPlugins":{"gopls@claude-plugins-official":true},` +
		`"hooks":{"PostToolUse":[{"hooks":[{"command":"/b/hooks/fmt.sh","type":"command"}],"matcher":"Edit"}],` +
		`"SessionStart":[{"hooks":[{"command":"nerve status --hook","type":"command"}]}]},` +
		`"model":"sonnet","permissions":{"deny":["Cron"]}}`
	if text(got) != want {
		t.Errorf("want is\n%s\nnot\n%s", text(got), want)
	}
}

func TestUserWantIsTheBrainsUserSettingsWithTheBrainFilledIn(t *testing.T) {
	m := domain.Manifest{UserSettings: obj(t, `{"model": "opus", "statusLine": {"command": "{{brain}}/line.sh"}}`)}

	if got := text(domain.UserWant(m, "/b")); got != `{"model":"opus","statusLine":{"command":"/b/line.sh"}}` {
		t.Errorf("user want is %s", got)
	}
	if got := domain.UserWant(domain.Manifest{}, "/b"); got != nil {
		t.Errorf("a Brain without user settings wants %v, want nothing", got)
	}
}

func TestMergeLeavesNoRepeatsInAListUnderANewKey(t *testing.T) {
	got := domain.Merge(nil, obj(t, `{"permissions": {"allow": ["a", "a"]}}`))
	if text(got) != `{"permissions":{"allow":["a"]}}` {
		t.Errorf("merged to %s", text(got))
	}
}

func TestPersonalKeysNameAnItemApartFromAKeyLikeIt(t *testing.T) {
	names, shown := domain.PersonalKeys(obj(t, `{"a": [1], "a 1": true, "a=1": true}`))
	var keys []string
	for _, n := range names {
		keys = append(keys, fmt.Sprintf("%s|%v", shown[n].Key, shown[n].Item))
	}
	slices.Sort(keys)
	if want := []string{`"a=1"|false`, "a 1|false", "a|true"}; !slices.Equal(keys, want) || len(names) != 3 {
		t.Errorf("personal keys %q, want %q", keys, want)
	}
}

func TestRemovePathTakesAKeyOrAnItemAndEmptyObjects(t *testing.T) {
	s := obj(t, `{"model": "opus", "permissions": {"deny": ["A", "B"]}}`)

	if !domain.RemovePath(s, []string{"permissions", "deny"}, "A", true) || text(s) != `{"model":"opus","permissions":{"deny":["B"]}}` {
		t.Errorf("removing an item left %s", text(s))
	}
	if !domain.RemovePath(s, []string{"permissions", "deny"}, "B", true) || text(s) != `{"model":"opus"}` {
		t.Errorf("removing the last item left %s, want the emptied objects gone", text(s))
	}
	if domain.RemovePath(s, []string{"model"}, "x", true) || domain.RemovePath(s, []string{"nope"}, nil, false) {
		t.Errorf("RemovePath removed what is not there")
	}
	if !domain.RemovePath(s, []string{"model"}, nil, false) || len(s) != 0 {
		t.Errorf("removing a key left %s", text(s))
	}
}

func TestSetPathKeepsAnEmptyListAList(t *testing.T) {
	if got, err := domain.SetPath(nil, []string{"a"}, []any{}); err != nil || text(got) != `{"a":[]}` {
		t.Errorf("set %s (%v)", text(got), err)
	}
}

func TestMergeLeavesNoRepeatsInAList(t *testing.T) {
	if got := domain.Merge(obj(t, `{"a": [1, 1]}`), obj(t, `{"a": [2, 2], "b": [3, 3]}`)); text(got) != `{"a":[1,2],"b":[3]}` {
		t.Errorf("merged %s", text(got))
	}
}

func TestSetPathMakesObjectsOnTheWay(t *testing.T) {
	if got, err := domain.SetPath(nil, []string{"a", "b"}, 1.0); err != nil || text(got) != `{"a":{"b":1}}` {
		t.Errorf("set %s (%v)", text(got), err)
	}
}

func TestSetPathRefusesAPathThroughAValue(t *testing.T) {
	got, err := domain.SetPath(obj(t, `{"k": {"a": 2}}`), []string{"k", "a", "b"}, int64(2))

	if err == nil || text(got) != `{"k":{"a":2}}` {
		t.Errorf("set %s (%v), want k.a kept and refused, as AddPath does", text(got), err)
	}
}

func TestLeafPathsKeepDottedKeysWhole(t *testing.T) {
	l := domain.Leaves(obj(t, `{"enabledPlugins": {"x.y@z": true}}`))
	for k := range l {
		if domain.Dotted(k) != `enabledPlugins."x.y@z"` || len(l) != 1 {
			t.Errorf("leaf %q", k)
		}
	}
	if got := domain.Unflatten(l); text(got) != `{"enabledPlugins":{"x.y@z":true}}` {
		t.Errorf("unflattened %s", text(got))
	}
}

func TestParseValueReadsJSONElseText(t *testing.T) {
	for in, want := range map[string]string{`["a"]`: `["a"]`, `true`: `true`, `30`: `30`, `opus`: `"opus"`, `9007199254740993`: `9007199254740993`, `1.5`: `1.5`} {
		if got := text(domain.ParseValue(in)); got != want {
			t.Errorf("%s reads as %s, want %s", in, got, want)
		}
	}
	if !reflect.DeepEqual(domain.ParseValue("1.0"), domain.ParseValue("1")) {
		t.Errorf("1.0 and 1 differ")
	}
}

func TestShowValueKeepsWhatJSONNeedNotEscape(t *testing.T) {
	if got := domain.ShowValue("a && b > c"); got != `"a && b > c"` {
		t.Errorf("shows %s", got)
	}
}

func TestParseValueKeepsEveryDigitOfAWholeNumberBeyondInt64(t *testing.T) {
	if got := text(domain.ParseValue("12345678901234567890")); got != "12345678901234567890" {
		t.Errorf("reads back as %s", got)
	}
}

func TestParseKeyReadsWhatDottedWrites(t *testing.T) {
	for _, path := range [][]string{{"model"}, {"permissions", "deny"}, {"enabledPlugins", "x@y.z"}, {"a=b", "c"}, {`a"b`}, {`a\b`}, {`x"y.z\`}} {
		shown := domain.Dotted(domain.LeafKey(path))
		got, err := domain.ParseKey(shown)
		if err != nil || !reflect.DeepEqual(got, path) {
			t.Errorf("%v shows as %s, which reads as %v (%v)", path, shown, got, err)
		}
	}
}

func TestParseKeyRefusesWhatIsNotAKey(t *testing.T) {
	for _, key := range []string{"", ".model", "model.", "a..b", `a."b`, `a"b".c`, `"a"b`, `"a\"`} {
		if path, err := domain.ParseKey(key); err == nil {
			t.Errorf("%q reads as %v", key, path)
		}
	}
}

func TestParseKeySaysWhyItRefusesAKey(t *testing.T) {
	for key, want := range map[string]string{
		"model=opus":   "holds = outside double quotes",
		`""`:           "has an empty key",
		`a."".b`:       "has an empty key",
		"a\x1fb":       "holds a control character",
		"\"a\x1fb\".c": "holds a control character",
	} {
		if path, err := domain.ParseKey(key); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q reads as %v, %v, want %q", key, path, err, want)
		}
	}
	if path, err := domain.ParseKey(`env."A=B"`); err != nil || !reflect.DeepEqual(path, []string{"env", "A=B"}) {
		t.Errorf("a quoted key holding = reads as %v, %v", path, err)
	}
}

func TestCutItemSplitsAtTheFirstEqualsOutsideQuotes(t *testing.T) {
	for arg, want := range map[string][3]any{
		"permissions.deny=Bash(x=1)": {"permissions.deny", "Bash(x=1)", true},
		`env."A=B"=1`:                {`env."A=B"`, "1", true},
		`env."A\"=B"=1`:              {`env."A\"=B"`, "1", true},
		"model":                      {"model", "", false},
	} {
		key, value, ok := domain.CutItem(arg)
		if key != want[0] || value != want[1] || ok != want[2] {
			t.Errorf("%s cuts to %q, %q, %v", arg, key, value, ok)
		}
	}
}

func TestReconcileTakesAListItemByItem(t *testing.T) {
	last := obj(t, `{"permissions": {"allow": ["Read"], "deny": ["Cron", "Old"]}}`)
	current := obj(t, `{"permissions": {"allow": ["Read", "Bash(make)"], "deny": ["Old"]}}`) // an approval, and a deny removed
	want := obj(t, `{"permissions": {"allow": ["Read", "Edit"], "deny": ["Cron"]}}`)         // the Brain adds Edit and revokes Old

	rc := domain.Reconcile(current, last, want)

	if got := text(rc.Result); got != `{"permissions":{"allow":["Read","Bash(make)","Edit"],"deny":["Cron"]}}` {
		t.Errorf("result is %s, want the approval kept, Edit added, Cron back and Old revoked", got)
	}
	wantDrift := []domain.Drift{{Item: true, Brain: `"Cron"`, File: "unset", Leaf: domain.LeafKey([]string{"permissions", "deny"})}}
	if !reflect.DeepEqual(rc.Drift, wantDrift) {
		t.Errorf("drift is %+v", rc.Drift)
	}
	if got := text(rc.Personal); got != `{"permissions":{"allow":["Bash(make)"]}}` {
		t.Errorf("personal is %s, want the approval", got)
	}
}

func TestReconcilePutsBackAnItemTheUserRemoved(t *testing.T) {
	last := obj(t, `{"permissions": {"allow": ["Read"]}}`)
	current := obj(t, `{"permissions": {"allow": ["Bash(make)"]}}`) // Read removed, an approval added

	rc := domain.Reconcile(current, last, last)

	if text(rc.Result) != `{"permissions":{"allow":["Bash(make)","Read"]}}` || len(rc.Drift) != 1 {
		t.Errorf("result %s, drift %v", text(rc.Result), rc.Drift)
	}
}

func TestReconcileWritesAgainAListTheUserEmptiedOrDeleted(t *testing.T) {
	last := obj(t, `{"permissions": {"deny": ["Cron"]}}`)
	for _, current := range []string{`{"permissions": {"deny": []}}`, `{}`} {
		rc := domain.Reconcile(obj(t, current), last, last)
		if text(rc.Result) != text(last) || len(rc.Drift) != 1 || !rc.Write {
			t.Errorf("%s became %s (write %v), drift %v", current, text(rc.Result), rc.Write, rc.Drift)
		}
	}
}

func TestStripTakesNervesItemsFromAListTheUserAddedTo(t *testing.T) {
	current := obj(t, `{"permissions": {"allow": ["Read", "Bash(make)"], "deny": ["Cron"]}}`)
	last := obj(t, `{"permissions": {"allow": ["Read"], "deny": ["Cron"]}}`)

	rest, changed := domain.Strip(current, last)

	if text(rest) != `{"permissions":{"allow":["Bash(make)"]}}` || !changed {
		t.Errorf("left %s (changed %v), want only the user's item", text(rest), changed)
	}
}

func TestAddPathAddsOneItemToAList(t *testing.T) {
	s, added, err := domain.AddPath(nil, []string{"permissions", "allow"}, "Read")
	if err != nil || !added || text(s) != `{"permissions":{"allow":["Read"]}}` {
		t.Errorf("made %s (%v, %v)", text(s), added, err)
	}
	if s, added, _ = domain.AddPath(s, []string{"permissions", "allow"}, "Edit"); !added || text(s) != `{"permissions":{"allow":["Read","Edit"]}}` {
		t.Errorf("appended to %s", text(s))
	}
	if _, added, err = domain.AddPath(s, []string{"permissions", "allow"}, "Read"); added || err != nil {
		t.Errorf("added an item already there (%v)", err)
	}
	for _, path := range [][]string{{"model"}, {"model", "x"}} {
		if _, _, err := domain.AddPath(obj(t, `{"model": "opus"}`), path, "x"); err == nil {
			t.Errorf("added to %v, which is not a list", path)
		}
	}
}

func TestHasNullFindsNullAnywhere(t *testing.T) {
	for _, v := range []any{nil, []any{"a", nil}, map[string]any{"a": map[string]any{"b": nil}}} {
		if !domain.HasNull(v) {
			t.Errorf("%v has no null", v)
		}
	}
	if domain.HasNull(map[string]any{"a": []any{1.0, "x"}}) {
		t.Errorf("found a null in a value without one")
	}
}

func TestMisfitsNameEachSettingNerveAllowsHeldAsClaudeCodeRefusesIt(t *testing.T) {
	for _, c := range []struct{ settings, want string }{
		{`{"alwaysThinkingEnabled": "maybe"}`, "alwaysThinkingEnabled: must be true or false"},
		{`{"spinnerTipsEnabled": 1}`, "spinnerTipsEnabled: must be true or false"},
		{`{"model": {"a": 1}}`, "model: must be text"},
		{`{"outputStyle": 2}`, "outputStyle: must be text"},
		{`{"cleanupPeriodDays": 0}`, "cleanupPeriodDays: must be a whole number of days, at least 1"},
		{`{"cleanupPeriodDays": 1.5}`, "cleanupPeriodDays: must be a whole number of days, at least 1"},
		{`{"cleanupPeriodDays": "30"}`, "cleanupPeriodDays: must be a whole number of days, at least 1"},
		{`{"permissions": {"deny": "Cron"}}`, `permissions.deny: must be a list of text, such as ["Read"]`},
		{`{"permissions": {"allow": {"x": 1}}}`, `permissions.allow: must be a list of text, such as ["Read"]`},
		{`{"enabledMcpjsonServers": ["a", 1]}`, `enabledMcpjsonServers: must be a list of text, such as ["Read"]`},
		{`{"permissions": {"defaultMode": "bogus"}}`, `permissions.defaultMode: must be one of "default", "acceptEdits", "plan", "dontAsk" or "manual"`},
		{`{"permissions": {"defaultMode": "bypassPermissions"}}`, `permissions.defaultMode: "bypassPermissions" is a mode Claude Code takes only from your own ~/.claude/settings.json: nerve does not hold it, so write it there yourself`},
		{`{"attribution": true}`, "attribution: must be false, or hold commit and pr as text and sessionUrl as true or false"},
		{`{"attribution": {"commit": false}}`, "attribution: must be false, or hold commit and pr as text and sessionUrl as true or false"},
		{`{"attribution": {"sessionUrl": "no"}}`, "attribution: must be false, or hold commit and pr as text and sessionUrl as true or false"},
		{`{"attribution": {"other": ""}}`, "attribution: must be false, or hold commit and pr as text and sessionUrl as true or false"},
		{`{"enableArtifact": "no"}`, "enableArtifact: must be true or false"},
		{`{"disableBundledSkills": 1}`, "disableBundledSkills: must be true or false"},
		{`{"disableWorkflows": "yes"}`, "disableWorkflows: must be true or false"},
		{`{"effortLevel": "max"}`, `effortLevel: must be one of "low", "medium", "high" or "xhigh"`},
		{`{"modelSettings": "high"}`, `modelSettings: must hold, for each model, an object whose effortLevel is one of "low", "medium", "high" or "xhigh"`},
		{`{"modelSettings": {"claude-opus-5-5": "high"}}`, `modelSettings: must hold, for each model, an object whose effortLevel is one of "low", "medium", "high" or "xhigh"`},
		{`{"modelSettings": {"claude-opus-5-5": {"effortLevel": "max"}}}`, `modelSettings: must hold, for each model, an object whose effortLevel is one of "low", "medium", "high" or "xhigh"`},
	} {
		var got []string
		for _, p := range domain.Misfits(obj(t, c.settings)) {
			got = append(got, p.Key+": "+p.Detail)
		}
		if !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: got %q, want %q", c.settings, got, c.want)
		}
	}
}

func TestMisfitsLeaveWhatClaudeCodeTakes(t *testing.T) {
	fits := `{
		"alwaysThinkingEnabled": false, "spinnerTipsEnabled": true, "syncClaudeAiSkills": false,
		"enableAllProjectMcpServers": true, "model": "opus", "outputStyle": "Explanatory",
		"cleanupPeriodDays": 3650, "enabledMcpjsonServers": [], "disabledMcpjsonServers": ["x"],
		"permissions": {"allow": ["Read"], "ask": [], "deny": ["Cron"], "defaultMode": "manual"},
		"attribution": {"commit": "", "pr": "", "sessionUrl": false},
		"enableArtifact": false, "disableBundledSkills": true, "disableWorkflows": false,
		"effortLevel": "xhigh",
		"modelSettings": {"claude-opus-5-5": {"effortLevel": "low", "autoCompactWindow": "auto"}, "claude-sonnet-5-5": {}},
		"statusLine": {"anything": [1, true]}
	}`
	if got := domain.Misfits(obj(t, fits)); len(got) > 0 {
		t.Errorf("got %v", got)
	}
	if got := domain.Misfits(obj(t, `{"attribution": false}`)); len(got) > 0 {
		t.Errorf("attribution false: got %v", got)
	}
}

func TestReconcileLeavesAListOnlyTheFileHasAsItIsDuplicatesIncluded(t *testing.T) {
	current := obj(t, `{"a": ["x", "x"], "b": 1}`)
	want := obj(t, `{"b": 2}`)

	first := domain.Reconcile(current, nil, want)
	second := domain.Reconcile(first.Result, first.Next, want)

	if got := text(first.Result["a"]); got != `["x","x"]` {
		t.Errorf("the file's list became %s", got)
	}
	if text(first.Personal) != text(second.Personal) {
		t.Errorf("personal went from %s to %s", text(first.Personal), text(second.Personal))
	}
}

func TestPersonalKeysNamesARepeatedItemOnce(t *testing.T) {
	names, _ := domain.PersonalKeys(obj(t, `{"a": ["x", "x"]}`))

	if len(names) != 1 || names[0] != `a="x"` {
		t.Errorf("names are %q", names)
	}
}
