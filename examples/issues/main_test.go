package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestDemo(t *testing.T) {
	var m tea.Model = newApp()
	m.Init()
	for _, step := range []struct {
		key  rune
		want string
	}{
		{tea.KeyDown, "> /issues/2"},
		{tea.KeyEnter, "Issue 2"},
		{'3', "Issue 3"},
		{tea.KeyEscape, "Issue 2"},
		{tea.KeyEscape, "> /issues/2"},
		{tea.KeyDown, "> /issues/3"},
		{tea.KeyDown, "> /no-route"},
		{tea.KeyEnter, "404"},
		{tea.KeyEscape, "> /no-route"},
	} {
		key := tea.KeyPressMsg{Code: step.key}
		m, _ = m.Update(key)
		if got := m.View().Content; !strings.Contains(got, step.want) {
			t.Fatalf("after the key %s, the view is %q, want %q", key, got, step.want)
		}
	}
}
