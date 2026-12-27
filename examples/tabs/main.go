package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	router "github.com/EwanGreer/bubbletea-router"
)

func main() {
	if _, err := tea.NewProgram(newApp()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newApp() app {
	return app{tabs: []tab{{"Builds", newRouter()}, {"Deploys", newRouter()}}}
}

func newRouter() *router.Router {
	r := router.NewRouter()
	r.Handle("/", func(*http.Request) tea.Model { return home{} })
	r.Handle("/jobs/{number}", func(req *http.Request) tea.Model {
		return job{number: req.PathValue("number")}
	})
	return r
}

type tab struct {
	name string
	*router.Router
}

type app struct {
	tabs   []tab
	active int
}

func (a app) Init() tea.Cmd {
	var cmds []tea.Cmd
	for _, t := range a.tabs {
		cmds = append(cmds, t.Init())
	}
	return tea.Batch(cmds...)
}

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "ctrl+c":
			return a, tea.Quit
		case "tab":
			a.active = (a.active + 1) % len(a.tabs)
			return a, nil
		}
	}

	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg, tea.PasteMsg, tea.ClipboardMsg:
		_, cmd := a.tabs[a.active].Update(msg)
		return a, cmd
	}

	// The result of a command does not show its tab, but each router ignores the results of the other routers.
	var cmds []tea.Cmd
	for _, t := range a.tabs {
		_, cmd := t.Update(msg)
		cmds = append(cmds, cmd)
	}
	return a, tea.Batch(cmds...)
}

func (a app) View() tea.View {
	var bar strings.Builder
	for i, t := range a.tabs {
		format := " %s: %s "
		if i == a.active {
			format = "[%s: %s]"
		}
		fmt.Fprintf(&bar, format, t.name, t.Path())
	}
	view := a.tabs[a.active].View()
	view.Content = bar.String() + "\n\n" + view.Content
	view.AltScreen = true
	return view
}

type home struct{}

func (h home) Init() tea.Cmd { return nil }

func (h home) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch number := key.String(); number {
		case "1", "2", "3":
			return router.Navigate(h, "/jobs/"+number)
		}
	}
	return h, nil
}

func (h home) View() tea.View {
	return tea.NewView("1/2/3: open a job   tab: next tab   ctrl+c: quit")
}

type job struct {
	number  string
	seconds int
}

type tickMsg struct{}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func (j job) Init() tea.Cmd { return tick() }

func (j job) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		j.seconds++
		return j, tick()
	case tea.KeyPressMsg:
		switch key := msg.String(); key {
		case "1", "2", "3":
			return router.Navigate(j, "/jobs/"+key)
		case "esc":
			return router.Back(j)
		}
	}
	return j, nil
}

func (j job) View() tea.View {
	return tea.NewView(fmt.Sprintf("Job %s: %d s\n\n1/2/3: open a job   esc: back   tab: next tab   ctrl+c: quit",
		j.number, j.seconds))
}
