package tui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielwolfman/prdash/internal/model"
)

type searchState struct {
	editing  bool
	query    string
	previous string
}

type visibleRow struct {
	index int
	group rowGroup
}

func (m Model) updateSearch(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Alt {
		return m, nil
	}
	query := m.search.query
	switch key.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEnter:
		m.search.editing = false
		query = strings.TrimSpace(query)
	case tea.KeyEsc:
		m.search.editing = false
		query = m.search.previous
	case tea.KeyBackspace:
		_, size := utf8.DecodeLastRuneInString(query)
		query = query[:len(query)-size]
	case tea.KeyCtrlU:
		query = ""
	case tea.KeySpace:
		query += " "
	case tea.KeyRunes:
		var input strings.Builder
		input.WriteString(query)
		for _, r := range key.Runes {
			switch {
			case unicode.IsSpace(r):
				input.WriteByte(' ')
			case !unicode.IsControl(r):
				input.WriteRune(r)
			}
		}
		query = input.String()
	}
	if query != m.search.query {
		m.setSearchQuery(query)
	}
	return m, nil
}

func (m *Model) setSearchQuery(query string) {
	m.search.query = query
	m.updateVisibleRows()
	m.keepCursorVisible()
}

func (m *Model) updateVisibleRows() {
	query := strings.ToLower(strings.TrimSpace(m.search.query))
	visible := make([]visibleRow, 0, len(m.dashboard.Rows))
	selectedVisible := false
	for i, row := range m.dashboard.Rows {
		if query != "" {
			pr := row.PR
			text := fmt.Sprintf("%s#%d %s %s %s", pr.RepoFullName, pr.Number, pr.Title, pr.BaseRefName, pr.HeadRefName)
			if !strings.Contains(strings.ToLower(text), query) && !matchesPRStatus(pr, query) {
				continue
			}
		}
		visible = append(visible, visibleRow{index: i, group: row.group})
		selectedVisible = selectedVisible || i == m.cursor
	}
	if query != "" {
		for start := 0; start < len(visible); {
			key := visible[start].group.Key
			end := start + 1
			if key != "" {
				for end < len(visible) && visible[end].group.Key == key {
					end++
				}
				for i := start; i < end; i++ {
					visible[i].group.Position = i - start + 1
					visible[i].group.Size = end - start
				}
			}
			start = end
		}
	}
	m.visible = visible
	if len(visible) > 0 && !selectedVisible {
		m.setSelection(visible[0].index, -1)
	}
}

func matchesPRStatus(pr model.PullRequest, query string) bool {
	for _, badge := range prBadges(pr) {
		if strings.Contains(badge, query) || strings.Contains(strings.ReplaceAll(badge, "_", " "), query) {
			return true
		}
	}
	return pr.StackNeedsRebase && strings.Contains(needsRebaseLabel, query)
}

func (m Model) searchFooter() string {
	width := max(1, m.width)
	prompt, cursor := " /", "▏"
	if m.symbols.ascii {
		cursor = "|"
	}
	hint := " · Enter keep · Esc cancel "
	queryWidth := width - lipgloss.Width(prompt+cursor+hint)
	if queryWidth < 8 {
		hint = ""
		queryWidth = width - lipgloss.Width(prompt+cursor)
	}
	query := m.search.query
	if overflow := lipgloss.Width(query) - max(0, queryWidth); overflow > 0 {
		query = ansi.TruncateLeft(query, overflow+1, "…")
	}
	return m.styles.footer.Width(width).Render(fitANSI(prompt+query+cursor+hint, width))
}
