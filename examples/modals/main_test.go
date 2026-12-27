package main

import (
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

func TestModals(t *testing.T) {
	var m tea.Model = newApp()
	m.Init()
	press := func(code rune, wants ...string) {
		t.Helper()
		key := tea.KeyPressMsg{Code: code}
		if unicode.IsPrint(code) {
			key.Text = string(code)
		}
		var cmd tea.Cmd
		if m, cmd = m.Update(key); cmd != nil {
			m, _ = m.Update(cmd())
		}
		for _, want := range wants {
			if got := m.View().Content; !strings.Contains(got, want) {
				t.Fatalf("after the key %s, the view is %q, want %q", key, got, want)
			}
		}
	}

	press(tea.KeyDown, "> C#")
	press('d', "> C#", `Delete the label "C#"?`)
	press('n', "Path: /\n", "> C#")
	press('d')
	press('y', "  bug\n> question\n", `Deleted "C#"`)

	press('n', "New label: █")
	press('d', "New label: d█")
	press('n', "New label: dn█")
	press(tea.KeyBackspace, "New label: d█")
	press(tea.KeyEnter, "  bug\n  question\n> d\n")

	for range 3 {
		press('d', "Path: /delete")
		press('y', "Path: /\n")
	}
	press('d', "Path: /\n")
}
