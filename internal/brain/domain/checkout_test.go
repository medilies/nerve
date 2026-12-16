package domain_test

import (
	"fmt"
	"testing"

	"github.com/medilies/nerve/internal/brain/domain"
)

func TestLinkRelPlacesSkillsAndAgents(t *testing.T) {
	skill := domain.Link{Kind: "skill", Name: "go-stack"}
	agent := domain.Link{Kind: "agent", Name: "reviewer"}
	for got, want := range map[string]string{
		skill.Rel():  ".claude/skills/go-stack",
		agent.Rel():  ".claude/agents/reviewer.md",
		skill.Item(): "skill go-stack",
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestCheckoutAtMatchesACleanedPath(t *testing.T) {
	m := domain.Machine{Checkouts: []domain.Checkout{{Path: "/w/app", Project: "acme/app"}}}
	if c, ok := m.CheckoutAt("/w/app/"); !ok || c.Project != "acme/app" {
		t.Errorf("got %v, %v", c, ok)
	}
	if _, ok := m.CheckoutAt("/w/other"); ok {
		t.Errorf("found a checkout that is not listed")
	}
}

func TestProjectNameIsTheOwnerAndRepoOfARemote(t *testing.T) {
	for remote, want := range map[string]string{
		"https://github.com/acme/billing.git":         "acme/billing",
		"https://github.com/acme/billing":             "acme/billing",
		"https://github.com/acme/billing/":            "acme/billing",
		"git@github.com:acme/billing.git":             "acme/billing",
		"github.com:acme/billing":                     "acme/billing",
		"ssh://git@github.com:2222/acme/billing.git":  "acme/billing",
		"https://user:token@github.com/Acme/Billing":  "acme/billing",
		"https://github.com/acme/.github":             "acme/.github",
		"https://github.com/acme/-b":                  "acme/-b",
		"https://github.com/acme/node.js.git":         "acme/node.js",
		"git://example.org/acme/billing.git":          "acme/billing",
		"https://github.com/acme/billing.git?x=1#top": "acme/billing",
	} {
		if got, ok := domain.ProjectName(remote); !ok || got != want {
			t.Errorf("ProjectName(%q) is %q, %v, want %q", remote, got, ok, want)
		}
	}
}

func TestProjectNameIsNoneForARemoteThatNamesNoOwnerAndRepo(t *testing.T) {
	for _, remote := range []string{
		"",
		"/srv/git/acme/billing.git",
		"../acme/billing.git",
		"file:///srv/git/acme/billing.git",
		"https://example.org/billing.git",
		"git@example.org:billing.git",
		"https://github.com/acme/bill ing",
		// A path that is not an owner and a repo, and no more.
		"https://gitlab.com/group/team/billing.git",
		"git@gitlab.com:group/team/billing.git",
		"https://dev.azure.com/org/proj/_git/repo",
		"git@ssh.dev.azure.com:v3/org/proj/repo",
		"https://github.com/acme/a%2Fb",
		"https://github.com/acme/..",
		"https://github.com/acme/%2e%2e",
		"https://github.com/x/..git",
		"https://github.com/-a/b",
	} {
		if got, ok := domain.ProjectName(remote); ok {
			t.Errorf("ProjectName(%q) is %q, want none", remote, got)
		}
	}
}

func TestCheckProjectNameTakesAnOwnerAndARepoInLowercase(t *testing.T) {
	for name, want := range map[string]bool{
		"acme/billing":      true,
		"acme-inc/node.js":  true,
		"a_b/.github":       true,
		"acme/-b":           true,
		"billing":           false,
		"Acme/billing":      false,
		"acme/team/billing": false,
		"acme/":             false,
		"/billing":          false,
		"acme/bill ing":     false,
		"acme/..":           false,
		"./billing":         false,
		"-a/b":              false, // read as a flag by every command
	} {
		err := domain.CheckProjectName(name)
		if want && err != nil {
			t.Errorf("project name %q is refused: %v", name, err)
		}
		if msg := fmt.Sprintf("project %q must be <owner>/<repo> in lowercase, such as acme/billing", name); !want && (err == nil || err.Error() != msg) {
			t.Errorf("project name %q: got %v, want %s", name, err, msg)
		}
	}
}
