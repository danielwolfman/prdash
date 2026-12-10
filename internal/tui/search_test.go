package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/danielwolfman/prdash/internal/model"
)

func TestSlashSearchFiltersAndKeepsDashboardActionsOnMatchingPRs(t *testing.T) {
	dashboard := sampleDashboard("ascii")
	dashboard.ActionsEnabled = true
	dashboard.ActionExecutor = func(context.Context, ActionRequest) ActionResult {
		t.Fatal("search should never execute a rerun")
		return ActionResult{}
	}
	var openedURL string
	dashboard.OpenURL = func(_ context.Context, url string) error {
		openedURL = url
		return nil
	}
	m := New(dashboard)
	send := func(key tea.KeyMsg) tea.Cmd {
		next, cmd := m.Update(key)
		m = next.(Model)
		return cmd
	}
	typeText := func(text string) tea.Cmd {
		return send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
	}

	typeText("/")
	if cmd := typeText("q"); cmd != nil {
		t.Fatal("q should be search text while editing")
	}
	typeText("r")
	if m.confirm != nil || !strings.Contains(stripANSI(m.View()), "No PRs match the search.") {
		t.Fatalf("expected an empty search without a rerun prompt:\n%s", m.View())
	}
	send(tea.KeyMsg{Type: tea.KeyEnter})
	typeText("r")
	if m.confirm != nil || m.actionText != "no PR selected" {
		t.Fatal("rerun must not target a hidden PR")
	}
	send(tea.KeyMsg{Type: tea.KeyEsc})

	typeText("/PRDASH#12")
	view := stripANSI(m.View())
	if !strings.Contains(view, "Add dense dashboard") || strings.Contains(view, "Handle partial Actions errors") {
		t.Fatalf("expected a case-insensitive match while typing:\n%s", view)
	}
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if m.search.editing || m.expanded[0] {
		t.Fatal("Enter should keep the filter and finish editing")
	}
	send(tea.KeyMsg{Type: tea.KeyEnd})
	if cmd := typeText("o"); cmd == nil {
		t.Fatal("open did not target the visible PR")
	} else {
		cmd()
	}
	if openedURL != dashboard.Rows[0].PR.URL {
		t.Fatalf("opened %q, want %q", openedURL, dashboard.Rows[0].PR.URL)
	}

	typeText("/界")
	send(tea.KeyMsg{Type: tea.KeyBackspace})
	if len(m.visible) != 1 {
		t.Fatal("backspace should remove the entire Unicode rune")
	}
	typeText("missing")
	send(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.visible) != 1 || m.search.query != "PRDASH#12" {
		t.Fatal("cancelling edits should restore the prior filter")
	}
	send(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.visible) != 2 || m.search.query != "" {
		t.Fatal("Escape should clear the active filter")
	}
}

func TestSlashSearchFiltersByPRStatus(t *testing.T) {
	dashboard := sampleDashboard("ascii")
	dashboard.Rows[0].PR.MergeStateStatus = ""
	dashboard.Rows[0].PR.ReviewDecision = ""
	dashboard.Rows[1].PR.MergeStateStatus = "BLOCKED"
	dashboard.Rows[1].PR.ReviewDecision = "REVIEW_REQUIRED"
	dashboard.Rows[1].PR.StackNeedsRebase = true

	for _, tc := range []struct {
		query string
		pr    int
	}{
		{"draft", 12},
		{"  bLoC", 99},
		{"review_required", 99},
		{"review required", 99},
		{"needs rebase", 99},
	} {
		t.Run(tc.query, func(t *testing.T) {
			m := New(dashboard)
			next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/" + tc.query)})
			m = next.(Model)
			if len(m.visible) != 1 || m.dashboard.Rows[m.visible[0].index].PR.Number != tc.pr {
				t.Fatalf("expected only PR #%d for %q:\n%s", tc.pr, tc.query, m.View())
			}
		})
	}

	m := New(dashboard)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/blocked")})
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	unblocked := dashboard.Rows[1]
	unblocked.PR.MergeStateStatus = "CLEAN"
	m.applyLoadEvent(LoadEvent{Row: &unblocked})
	if len(m.visible) != 0 {
		t.Fatal("a PR should stop matching after its status changes")
	}
}

func TestSearchUpdatesWithLiveRowsAndKeepsPartialStacksFramed(t *testing.T) {
	dashboard := sampleDashboard("ascii")
	first := dashboard.Rows[0]
	first.PR.StackNumber = 7
	first.PR.StackPosition = 1
	hidden := Row{PR: model.PullRequest{
		RepoFullName: first.PR.RepoFullName,
		Number:       13, Title: "Unrelated", StackNumber: 7, StackPosition: 2,
	}}
	last := Row{PR: model.PullRequest{
		RepoFullName: first.PR.RepoFullName,
		Number:       14, Title: "Follow-up", HeadRefName: "feat/dense", StackNumber: 7, StackPosition: 3,
	}}
	dashboard.Rows = []Row{first, hidden, last}
	m := New(dashboard)

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/dense")})
	m = next.(Model)
	view := stripANSI(m.View())
	if len(m.visible) != 2 || !strings.Contains(view, "GitHub stack #7 · 2 visible") ||
		!strings.Contains(view, "2/2") || strings.Contains(view, "Unrelated") {
		t.Fatalf("expected a framed stack with just the matching rows:\n%s", view)
	}

	first.PR.Title = "Terminal layout"
	m.applyLoadEvent(LoadEvent{Row: &first})
	if selected, ok := m.currentSelection(); !ok || selected.Label != "octo-org/prdash#14" || len(m.visible) != 1 {
		t.Fatalf("row update should select the remaining match, got %+v", selected)
	}
	m.applyLoadEvent(LoadEvent{ReplaceRows: true, Rows: []Row{first, hidden}})
	if len(m.visible) != 0 || len(m.dashboard.Rows) != 2 {
		t.Fatal("refresh should keep the filter and retain the full dataset")
	}
}
