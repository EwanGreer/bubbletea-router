package bubbletearouter

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type Router struct {
	mux      *http.ServeMux
	history  []*screen
	terminal map[reflect.Type]tea.Msg
	updating bool
	moves    []navigation
}

type route func(*http.Request) tea.Model

// An http.ServeMux accepts only an http.Handler, but the router needs the model that the function returns.
func (route) ServeHTTP(http.ResponseWriter, *http.Request) {}

// The next key can arrive before the result of a command, and then the old screen gets that key. Thus a screen
// navigates with the model that it returns.
type navigation struct {
	tea.Model
	path    string
	back    bool
	replace bool
}

func (navigation) View() tea.View {
	panic("bubbletearouter: only the Update method of a screen can return the result of Navigate, Replace or Back, a component in it must use the methods of the Router")
}

func NewRouter() *Router {
	return &Router{mux: http.NewServeMux(), terminal: map[reflect.Type]tea.Msg{}}
}

func (r *Router) Handle(pattern string, open func(*http.Request) tea.Model) {
	// In a ServeMux, "/" matches all paths. Then a wrong path shows the first screen and not an error.
	if strings.HasSuffix(pattern, "/") {
		pattern += "{$}"
	}
	r.mux.Handle(pattern, route(open))
}

func Navigate(m tea.Model, path string) (tea.Model, tea.Cmd) {
	return navigation{Model: m, path: path}, nil
}

func Replace(m tea.Model, path string) (tea.Model, tea.Cmd) {
	return navigation{Model: m, path: path, replace: true}, nil
}

func Back(m tea.Model) (tea.Model, tea.Cmd) {
	return navigation{Model: m, back: true}, nil
}

func (r *Router) Navigate(path string) tea.Cmd {
	if r.postpone(navigation{path: path}) || path == r.Path() {
		return nil
	}
	return r.open(path)
}

func (r *Router) Replace(path string) tea.Cmd {
	if r.postpone(navigation{path: path, replace: true}) {
		return nil
	}
	// The old screen closes first. Thus a modal that opens now gets the page below from Current, not the old modal.
	r.visible().cancel()
	r.history = r.history[:len(r.history)-1]
	return r.open(path)
}

func (r *Router) Back() tea.Cmd {
	if r.postpone(navigation{back: true}) || len(r.history) == 1 {
		return nil
	}
	r.visible().cancel()
	r.history = r.history[:len(r.history)-1]

	s := r.visible()
	waiting := s.waiting
	s.waiting = nil
	// The data of this screen is possibly old, because a different screen changed it.
	cmds := []tea.Cmd{r.update(s, tea.ResumeMsg{})}
	for _, result := range waiting {
		_, cmd := r.Update(result)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// A component calls a method during the Update of its screen, but the router gets the new page only after that Update.
// Without the wait, a route function gets the old page from Current.
func (r *Router) postpone(next navigation) bool {
	if r.updating {
		r.moves = append(r.moves, next)
	}
	return r.updating
}

func (r *Router) Path() string {
	return r.visible().path
}

func (r *Router) Pattern() string {
	return r.visible().pattern
}

func (r *Router) Depth() int {
	return len(r.history)
}

func (r *Router) Current() tea.Model {
	return r.visible().model
}

func (r *Router) Init() tea.Cmd {
	return r.open("/")
}

func (r *Router) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.WindowSizeMsg, tea.ColorProfileMsg, tea.EnvMsg, tea.KeyboardEnhancementsMsg, tea.BackgroundColorMsg:
		// Bubble Tea does not send these again when a screen opens.
		r.terminal[reflect.TypeOf(msg)] = msg
		var cmds []tea.Cmd
		for _, s := range r.history {
			cmds = append(cmds, r.update(s, msg))
		}
		return r, tea.Batch(cmds...)
	}

	visible := r.visible()
	if result, ok := msg.(Result); ok {
		if !slices.Contains(r.history, result.to) {
			return r, nil
		}
		// A hidden screen waits, as a page in the history of a browser. Thus it does no work that nobody sees.
		if result.to != visible {
			result.to.waiting = append(result.to.waiting, result)
			return r, nil
		}
		msg = result.Msg
	}
	return r, r.update(visible, msg)
}

func (r *Router) update(s *screen, msg tea.Msg) tea.Cmd {
	r.updating = true
	model, cmd := s.model.Update(msg)
	r.updating = false
	moves := r.moves
	r.moves = nil
	if next, ok := model.(navigation); ok {
		model = next.Model
		moves = append(moves, next)
	}
	s.model = model

	// All the screens get the window size, but only the visible screen can move the user.
	if s != r.visible() {
		return s.address(cmd)
	}
	var cmds []tea.Cmd
	for _, next := range moves {
		switch {
		case next.back:
			cmds = append(cmds, r.Back())
		case next.replace:
			cmds = append(cmds, r.Replace(next.path))
		default:
			cmds = append(cmds, r.Navigate(next.path))
		}
	}
	// If the screen is closed, the screen that the user sees now gets the result of its last command.
	if s.ctx.Err() != nil {
		s = r.visible()
	}
	return tea.Batch(s.address(cmd), tea.Batch(cmds...))
}

func (r *Router) View() tea.View {
	s := r.visible()
	view := s.model.View()
	if onMouse := view.OnMouse; onMouse != nil {
		view.OnMouse = func(msg tea.MouseMsg) tea.Cmd { return s.address(onMouse(msg)) }
	}
	return view
}

func (r *Router) visible() *screen {
	// A route function can ask for the page below, but the first screen has no page below it.
	if len(r.history) == 0 {
		return &screen{}
	}
	return r.history[len(r.history)-1]
}

func (r *Router) open(path string) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	s := &screen{path: path, model: notFound(path), ctx: ctx, cancel: cancel}
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil); err == nil {
		handler, _ := r.mux.Handler(req)
		if open, ok := handler.(route); ok {
			// Only ServeHTTP gives req its path values.
			r.mux.ServeHTTP(nil, req)
			if model := open(req); model != nil {
				// The caller of Handle did not write the "{$}".
				s.model, s.pattern = model, strings.TrimSuffix(req.Pattern, "{$}")
			}
		}
	}
	r.history = append(r.history, s)

	cmds := []tea.Cmd{s.address(s.model.Init())}
	for _, msg := range r.terminal {
		cmds = append(cmds, r.update(s, msg))
	}
	return tea.Batch(cmds...)
}

type screen struct {
	path    string
	pattern string
	model   tea.Model
	ctx     context.Context
	cancel  context.CancelFunc
	waiting []Result
}

// The result of a command needs an address, because its screen is possibly not visible when the result arrives.
// The root model can read Msg, for example to show an error after the screen closed.
type Result struct {
	to  *screen
	Msg tea.Msg
}

var (
	teaPackage  = reflect.TypeFor[tea.QuitMsg]().PkgPath()
	commandList = reflect.TypeFor[[]tea.Cmd]()
)

func (s *screen) address(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		// A closed screen cannot quit the program. The user possibly closed it to stop a countdown.
		if _, quit := msg.(tea.QuitMsg); msg == nil || quit && s.ctx.Err() != nil {
			return nil
		}
		value := reflect.ValueOf(msg)
		// Bubble Tea must see its own messages, for example tea.QuitMsg, without an address.
		if value.Type().PkgPath() != teaPackage {
			return Result{s, msg}
		}
		// This is not a type switch, because the message type of tea.Sequence is not exported.
		if !value.CanConvert(commandList) {
			return msg
		}
		// Without the copy, a command that runs two times gets two addresses.
		cmds := slices.Clone(value.Convert(commandList).Interface().([]tea.Cmd))
		for i := range cmds {
			cmds[i] = s.address(cmds[i])
		}
		return reflect.ValueOf(cmds).Convert(value.Type()).Interface()
	}
}

type notFound string

func (n notFound) Init() tea.Cmd { return nil }

func (n notFound) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		if key.String() == "ctrl+c" {
			return n, tea.Quit
		}
		return Back(n)
	}
	return n, nil
}

func (n notFound) View() tea.View {
	return tea.NewView(fmt.Sprintf("404: no screen has the path %q\n\nPress ctrl+c to quit, or a different key to go back.", string(n)))
}
