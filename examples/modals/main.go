package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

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
	r.Handle("/", func(*http.Request) tea.Model {
		return labelList{labels: []string{"bug", "C#", "question"}}
	})
	// A modal draws the page behind it. While the router opens a path, Current is still that page.
	r.Handle("/new", func(*http.Request) tea.Model {
		return prompt{modal: modal{r.Current()}}
	})
	r.Handle("/delete", func(req *http.Request) tea.Model {
		return confirm{modal: modal{r.Current()}, label: req.URL.Query().Get("label")}
	})
	return app{router: r}
}

type app struct {
	router *router.Router
	toast  string
}

func (a app) Init() tea.Cmd { return a.router.Init() }

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		a.toast = ""
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
	case router.Result:
		if label, ok := msg.Msg.(deletedMsg); ok {
			a.toast = fmt.Sprintf("Deleted %q", label)
		}
	}
	_, cmd := a.router.Update(msg)
	return a, cmd
}

func (a app) View() tea.View {
	view := a.router.View()
	view.Content = "Path: " + a.router.Path() + "\n\n" + view.Content + "\n\n" + a.toast
	view.AltScreen = true
	return view
}

// A modal sends its answer in the same step that closes it, thus the page gets the answer.
type (
	createdMsg string
	deletedMsg string
)

type labelList struct {
	labels []string
	cursor int
}

func (l labelList) Init() tea.Cmd { return nil }

func (l labelList) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case createdMsg:
		if !slices.Contains(l.labels, string(msg)) {
			l.labels = append(l.labels, string(msg))
		}
		l.cursor = slices.Index(l.labels, string(msg))
	case deletedMsg:
		// The user can move the cursor before this message arrives, thus the cursor does not identify the label.
		l.labels = slices.DeleteFunc(l.labels, func(label string) bool { return label == string(msg) })
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up":
			l.cursor--
		case "down":
			l.cursor++
		case "n":
			return router.Navigate(l, "/new")
		case "d":
			if len(l.labels) > 0 {
				return router.Navigate(l, "/delete?label="+url.QueryEscape(l.labels[l.cursor]))
			}
		}
	}
	l.cursor = max(0, min(l.cursor, len(l.labels)-1))
	return l, nil
}

func (l labelList) View() tea.View {
	var content strings.Builder
	content.WriteString("Labels\n\n")
	for i, label := range l.labels {
		cursor := " "
		if i == l.cursor {
			cursor = ">"
		}
		fmt.Fprintf(&content, "%s %s\n", cursor, label)
	}
	content.WriteString("\nup/down: select   n: new   d: delete   ctrl+c: quit")
	return tea.NewView(content.String())
}

type modal struct{ page tea.Model }

func (modal) Init() tea.Cmd { return nil }

// shortcut: each character must be one cell wide and the page must have no styles, use the layers of lipgloss when
// this is not true.
func (m modal) draw(text, keys string) tea.View {
	const reverse, reset = "\x1b[7m", "\x1b[m"
	width := max(utf8.RuneCountInString(text), utf8.RuneCountInString(keys))
	view := m.page.View()
	rows := strings.Split(view.Content, "\n")
	for i, line := range []string{"", text, "", keys, ""} {
		if i+1 == len(rows) {
			rows = append(rows, "")
		}
		rows[i+1] = fmt.Sprintf("%-8.8s%s  %-*s  %s", rows[i+1], reverse, width, line, reset)
	}
	view.Content = strings.Join(rows, "\n")
	return view
}

type confirm struct {
	modal
	label string
}

func (c confirm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "y":
			next, _ := router.Back(c)
			return next, func() tea.Msg { return deletedMsg(c.label) }
		case "n", "esc":
			return router.Back(c)
		}
	}
	return c, nil
}

func (c confirm) View() tea.View {
	return c.draw(fmt.Sprintf("Delete the label %q?", c.label), "y: yes   n: no")
}

// shortcut: the user cannot paste text or move the cursor in it, use the textinput of bubbles for a real form.
type prompt struct {
	modal
	text string
}

func (p prompt) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter":
			if p.text != "" {
				next, _ := router.Back(p)
				return next, func() tea.Msg { return createdMsg(p.text) }
			}
		case "esc":
			return router.Back(p)
		case "backspace":
			_, size := utf8.DecodeLastRuneInString(p.text)
			p.text = p.text[:len(p.text)-size]
		default:
			p.text += key.Text
		}
	}
	return p, nil
}

func (p prompt) View() tea.View {
	return p.draw("New label: "+p.text+"█", "enter: create   esc: cancel")
}
