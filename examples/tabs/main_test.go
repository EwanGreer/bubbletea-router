package main

import (
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
)

func TestTabs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m tea.Model = newApp()
		m.Init()
		press := func(code rune, want string) tea.Cmd {
			t.Helper()
			key := tea.KeyPressMsg{Code: code}
			var cmd tea.Cmd
			m, cmd = m.Update(key)
			if got := m.View().Content; !strings.Contains(got, want) {
				t.Fatalf("after the key %s, the view is %q, want %q", key, got, want)
			}
			return cmd
		}

		tick := press('1', "[Builds: /jobs/1] Deploys: / ")
		press(tea.KeyTab, " Builds: /jobs/1 [Deploys: /]")
		press('2', " Builds: /jobs/1 [Deploys: /jobs/2]")
		m, _ = m.Update(tick())
		press(tea.KeyTab, "Job 1: 1 s")
		press(tea.KeyEscape, "[Builds: /] Deploys: /jobs/2 ")
		press(tea.KeyTab, "Job 2: 0 s")
	})
}
