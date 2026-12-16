package infra

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/medilies/nerve/internal/brain/app"
)

func TestTextReportPrintsEachEventAsItComes(t *testing.T) {
	var out bytes.Buffer
	r := NewReport(&out, AsText)

	r.Add(app.Event{Kind: app.EvWrote, Path: "/x"})

	if out.String() != "wrote    /x\n" || r.Finish(errors.New("boom")) {
		t.Errorf("printed %q", out.String())
	}
}

func hookDoc(t *testing.T, events []app.Event, err error) map[string]any {
	t.Helper()
	var out bytes.Buffer
	r := NewReport(&out, AsHook)
	for _, e := range events {
		r.Add(e)
	}
	r.Finish(err)
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("not JSON: %s", out.String())
	}
	return doc
}

func TestTextReportShowsNoControlCharacter(t *testing.T) {
	var out bytes.Buffer
	r := NewReport(&out, AsText)

	r.Add(app.Event{Kind: app.EvItem, Item: "skill evil\x1b[2Jx", Detail: "the team's"})

	if out.String() != "skill evil[2Jx the team's\n" {
		t.Errorf("printed %q", out.String())
	}
}

func TestHookReportSaysHowTheCheckoutStandsItsDriftAndProblems(t *testing.T) {
	doc := hookDoc(t, []app.Event{
		{Kind: app.EvBrain, Path: "/brain"},
		{Kind: app.EvProject, Project: "acme/app", Detail: "1 skill"},
		{Kind: app.EvCheckout, Path: "/w/app", Project: "acme/app", Detail: "synced at abcdef0; 1 change waits", Fix: "nerve sync --here"},
		{Kind: app.EvItem, Item: "skill nerve", Detail: "linked as .claude/skills/nerve"},
		{Kind: app.EvDrift, Key: "model", Local: `"sonnet"`, Brain: `"opus"`},
	}, errors.New("boom"))

	want := "nerve: checkout /w/app (acme/app): synced at abcdef0; 1 change waits: nerve sync --here\n" +
		"drift    model is \"sonnet\" here, \"opus\" in the Brain\nerror: boom"
	if len(doc) != 1 || doc["systemMessage"] != want {
		t.Errorf("doc is %v", doc)
	}
	if doc := hookDoc(t, nil, nil); len(doc) != 0 {
		t.Errorf("with nothing to say, the hook says %v", doc)
	}
}

func TestHookReportShowsNoControlCharacter(t *testing.T) {
	msg := hookOutput([]app.Event{{Kind: app.EvProblem, Path: "/w/evil\x1b[2J"}}, nil)["systemMessage"].(string)

	if strings.ContainsRune(msg, '\x1b') {
		t.Errorf("message is %q", msg)
	}
}

// brokenPipe is a stdout that was closed.
type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestAReportThatCannotBePrintedSaysSo(t *testing.T) {
	for name, mode := range map[string]int{"text": AsText, "hook": AsHook} {
		t.Run(name, func(t *testing.T) {
			r := NewReport(brokenPipe{}, mode)
			r.Add(app.Event{Kind: app.EvWrote, Path: "/x"})
			r.Finish(nil)

			if err := r.Err(); err == nil || !strings.Contains(err.Error(), "broken pipe") {
				t.Errorf("got %v", err)
			}
		})
	}
}

func TestHookReportSaysWhatTheBrainHasNotPushed(t *testing.T) {
	doc := hookDoc(t, []app.Event{
		{Kind: app.EvBrain, Path: "/brain", Detail: "1 commit not pushed"},
		{Kind: app.EvCheckout, Path: "/w/app", Project: "acme/app", Detail: "synced at abcdef0"},
	}, nil)

	if want := "nerve: brain    /brain (1 commit not pushed)\ncheckout /w/app (acme/app): synced at abcdef0"; doc["systemMessage"] != want {
		t.Errorf("doc is %v", doc)
	}
}

func TestHookReportSaysWhatWaitsInTheUsersFileAndNothingWhenItIsInStep(t *testing.T) {
	waits := app.Event{Kind: app.EvUser, Path: "/home/u/.claude/settings.json", Detail: "1 change waits", Fix: "nerve sync"}
	inStep := app.Event{Kind: app.EvUser, Path: "/home/u/.claude/settings.json", Detail: "in step with the Brain"}

	if doc := hookDoc(t, []app.Event{waits}, nil); doc["systemMessage"] != "nerve: user     /home/u/.claude/settings.json: 1 change waits: nerve sync" {
		t.Errorf("doc is %v", doc)
	}
	if doc := hookDoc(t, []app.Event{inStep}, nil); len(doc) != 0 {
		t.Errorf("doc is %v, want nothing said of a file in step", doc)
	}
}
