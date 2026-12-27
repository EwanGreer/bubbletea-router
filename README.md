# bubbletea-router

A router for [Bubble Tea](https://github.com/charmbracelet/bubbletea) v2. Each screen has a path, as on a website, and one route table shows all the screens of the program.

```go
import router "github.com/EwanGreer/bubbletea-router"

r := router.NewRouter()
r.Handle("/", func(*http.Request) tea.Model { return issueList{} })
r.Handle("/issues/{number}", func(req *http.Request) tea.Model {
	return issue{number: req.PathValue("number")}
})
tea.NewProgram(r).Run()
```

A screen is a usual `tea.Model`. It does not know the other screens, only their paths:

```go
case "enter":
	return router.Navigate(m, "/issues/"+url.PathEscape(m.selected))
case "esc":
	return router.Back(m)
```

The router changes the screen immediately. Thus the next key always goes to the new screen.

## From the web to the terminal

| Web | Router |
| --- | --- |
| Routes | `r.Handle(pattern, open)`, with the [patterns of `net/http`](https://pkg.go.dev/net/http#hdr-Patterns-ServeMux) |
| First page | `/` |
| Link | `router.Navigate(m, "/issues/5?tab=files")` |
| Back button | `router.Back(m)` |
| Address bar | `r.Path()` |
| 404 page | The router shows it for a path that has no route. |
| A page that you leave stops its requests | `req.Context()` ends when the screen closes. |
| A page that you go back to is as you left it | The hidden screens keep their state, and they wait. A screen that becomes visible again gets a `tea.ResumeMsg`, thus it can load its data again. |

The router uses `net/http` only to match paths, and it sends no requests. If a program does not import `net/http`, its binary becomes approximately 1.6 MB larger.

There is one difference from `net/http`: a pattern that ends in `/` matches only that path. To match all the longer paths, use `/files/{path...}`.

Escape each value that you put in a path, as in the example: use `url.PathEscape`, or `url.QueryEscape` after the `?`. The characters `/`, `?`, `#` and `%` have a special function in a path. Thus, without the escape, the label `C#` opens the label `C`.

## Rules

- The result of a command goes only to the screen that returned the command. If the screen is closed, the router discards the result.
- If the screen is hidden, the result waits until the screen is visible again. Thus the timers of a hidden screen stop, and a late result cannot move the user to a different screen. If a job with many steps must continue, put all its steps in one `tea.Sequence`.
- Use `req.Context()` only to load data. If a save uses it, the save stops when the user closes the screen.
- Only the `Update` method of a screen can navigate. A command, `OnMouse` or a component in the screen must send a message to the screen.
- To navigate and also start a command, replace the second value: `next, _ := router.Back(m)`, and then `return next, m.delete()`. After `Back`, the result goes to the screen that is visible then.
- All other messages, for example keys, go to the visible screen. The router itself uses no keys.
- Each screen knows the window size, also when it opens after the start of the program.

## Footer and global keys

Put the router in a root model:

```go
func (a app) Init() tea.Cmd { return a.router.Init() }

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		m.Height -= footerHeight
		msg = m
	case tea.KeyPressMsg:
		if m.String() == "ctrl+c" {
			return a, tea.Quit
		}
	}
	_, cmd := a.router.Update(msg)
	return a, cmd
}

func (a app) View() tea.View {
	view := a.router.View()
	view.Content += "\n" + a.router.Path()
	view.AltScreen = true
	return view
}
```

The root model navigates with the methods of the router, and it must return the command that it gets: `return a, a.router.Navigate("/help")` or `return a, a.router.Back()`. If the path is already visible, `Navigate` does nothing.

The root model gets each result before the screen gets it. Thus it can show an error, also when the screen is closed or hidden:

```go
case router.Result:
	if saved, ok := m.Msg.(savedMsg); ok && saved.err != nil {
		a.err = saved.err
	}
```

If the root model needs data from the visible screen, for example whether a text input has the focus, it can ask `a.router.Current()`.

To start at a different path, for example one from the command line, return `tea.Batch(a.router.Init(), a.router.Navigate(path))` from `Init`. Then "back" goes to `/`.

For tabs, use one router for each tab, and each tab has its own history. Send keys, mouse and paste messages to the router of the active tab, and all other messages to all the routers.
