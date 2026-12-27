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
	r := router.NewRouter()
	r.Handle("/", func(*http.Request) tea.Model { return issueList{} })
	r.Handle("/issues/{number}", func(req *http.Request) tea.Model {
		return issue{req: req, status: "Loading..."}
	})
	return app{r}
}

type app struct{ router *router.Router }

func (a app) Init() tea.Cmd { return a.router.Init() }

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
		return a, tea.Quit
	}
	_, cmd := a.router.Update(msg)
	return a, cmd
}

func (a app) View() tea.View {
	view := a.router.View()
	view.Content = "Path: " + a.router.Path() + "\n\n" + view.Content
	view.AltScreen = true
	return view
}

// The last path has no route, to show the 404 screen of the router.
var links = []string{"/issues/1", "/issues/2", "/issues/3", "/no-route"}

type issueList struct{ cursor int }

func (l issueList) Init() tea.Cmd { return nil }

func (l issueList) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "up":
			l.cursor = max(l.cursor-1, 0)
		case "down":
			l.cursor = min(l.cursor+1, len(links)-1)
		case "enter":
			return router.Navigate(l, links[l.cursor])
		}
	}
	return l, nil
}

func (l issueList) View() tea.View {
	var content strings.Builder
	for i, link := range links {
		cursor := " "
		if i == l.cursor {
			cursor = ">"
		}
		content.WriteString(cursor)
		content.WriteString(" ")
		content.WriteString(link)
		content.WriteString("\n")
	}
	return tea.NewView(content.String() + "\nup/down: select   enter: open   ctrl+c: quit")
}

type issue struct {
	req    *http.Request
	status string
}

type loadedMsg time.Time

func (i issue) Init() tea.Cmd { return i.load }

func (i issue) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loadedMsg:
		i.status = "Loaded at " + time.Time(msg).Format(time.TimeOnly)
	case tea.ResumeMsg:
		// The user came back from a different screen, thus the data is possibly old.
		return i, i.load
	case tea.KeyPressMsg:
		switch key := msg.String(); key {
		case "1", "2", "3":
			return router.Navigate(i, "/issues/"+key)
		case "esc":
			return router.Back(i)
		}
	}
	return i, nil
}

func (i issue) View() tea.View {
	return tea.NewView(fmt.Sprintf("Issue %s\n%s\n\n1/2/3: open an issue   esc: back   ctrl+c: quit",
		i.req.PathValue("number"), i.status))
}

// The timer is a substitute for a slow server. The context ends when the screen closes, thus the request stops.
func (i issue) load() tea.Msg {
	select {
	case now := <-time.After(time.Second):
		return loadedMsg(now)
	case <-i.req.Context().Done():
		return nil
	}
}
