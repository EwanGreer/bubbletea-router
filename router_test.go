package bubbletearouter

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

type page struct {
	req  *http.Request
	init tea.Cmd
	got  []tea.Msg
}

func (p *page) Init() tea.Cmd { return p.init }

func (p *page) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if update, ok := msg.(do); ok {
		return update(p)
	}
	p.got = append(p.got, msg)
	if _, ok := msg.(tea.ResumeMsg); ok {
		return p, p.init
	}
	return p, nil
}

func (p *page) View() tea.View {
	view := tea.NewView(p.req.URL.String())
	view.OnMouse = func(tea.MouseMsg) tea.Cmd { return text("click") }
	return view
}

// With this message, a test can decide what the screen returns.
type do func(tea.Model) (tea.Model, tea.Cmd)

func goTo(path string) do {
	return func(m tea.Model) (tea.Model, tea.Cmd) { return Navigate(m, path) }
}

func replaceWith(path string) do {
	return func(m tea.Model) (tea.Model, tea.Cmd) { return Replace(m, path) }
}

func run(cmd tea.Cmd) do {
	return func(m tea.Model) (tea.Model, tea.Cmd) { return m, cmd }
}

func (d do) and(cmd tea.Cmd) do {
	return func(m tea.Model) (tea.Model, tea.Cmd) {
		next, _ := d(m)
		return next, cmd
	}
}

func text(s string) tea.Cmd {
	return func() tea.Msg { return s }
}

func newSite(beforeInit ...tea.Msg) *Router {
	r := NewRouter()
	for _, pattern := range []string{"/", "/issues/{id}", "/issues/new"} {
		r.Handle(pattern, func(req *http.Request) tea.Model {
			if req.PathValue("id") == "none" {
				return nil
			}
			return &page{req: req, init: text("load " + req.URL.Path)}
		})
	}
	for _, msg := range beforeInit {
		r.Update(msg)
	}
	r.Init()
	return r
}

func result(r *Router, cmd tea.Cmd) tea.Msg {
	_, cmd = r.Update(run(cmd))
	return cmd()
}

func execute(r *Router, cmd tea.Cmd) {
	msg := cmd()
	if cmds, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range cmds {
			execute(r, cmd)
		}
		return
	}
	r.Update(msg)
}

func navigate(r *Router, path string) *page {
	r.Update(goTo(path))
	return r.Current().(*page)
}

func wantView(t *testing.T, r *Router, want string) {
	t.Helper()
	if got := r.View().Content; !strings.Contains(got, want) {
		t.Fatalf("the view is %q, want %q", got, want)
	}
}

func wantMessages(t *testing.T, p *page, want ...tea.Msg) {
	t.Helper()
	if !reflect.DeepEqual(p.got, want) {
		t.Errorf("%s got the messages %v, want %v", p.req.URL, p.got, want)
	}
}

func TestNavigateAndBack(t *testing.T) {
	r := newSite()
	home := r.Current().(*page)

	issue := navigate(r, "/issues/a%2Fb?tab=files")
	if got := r.Path(); got != "/issues/a%2Fb?tab=files" {
		t.Errorf("the path is %q", got)
	}
	if id, tab := issue.req.PathValue("id"), issue.req.URL.Query().Get("tab"); id != "a/b" || tab != "files" {
		t.Errorf("id = %q and tab = %q, want \"a/b\" and \"files\"", id, tab)
	}
	if got := navigate(r, "/issues/new").req.Pattern; got != "/issues/new" {
		t.Errorf("/issues/new opened the route %q", got)
	}

	r.Update(do(Back))
	wantView(t, r, "/issues/a%2Fb?tab=files")
	if issue.req.Context().Err() != nil {
		t.Error("the request stopped before its screen closed")
	}

	r.Update(do(Back))
	if r.Current() != tea.Model(home) {
		t.Fatal("Back did not show the initial home screen")
	}
	wantMessages(t, home, tea.ResumeMsg{})
	if issue.req.Context().Err() == nil {
		t.Error("the request continued after its screen closed")
	}

	r.Update(do(Back))
	wantView(t, r, "/")
}

func TestReplace(t *testing.T) {
	r := newSite()
	home := r.Current().(*page)
	form := navigate(r, "/issues/new")

	_, cmd := r.Update(replaceWith("/issues/5").and(text("created")))
	execute(r, cmd)
	issue := r.Current().(*page)
	wantMessages(t, issue, "created", "load /issues/5")
	if form.req.Context().Err() == nil {
		t.Error("the request continued after its screen closed")
	}

	r.Update(replaceWith("/issues/5"))
	if r.Current() == tea.Model(issue) {
		t.Error("Replace did not open the path that was already visible")
	}

	r.Update(do(Back))
	if r.Current() != tea.Model(home) {
		t.Error("Back showed a screen that Replace closed")
	}

	r.Update(replaceWith("/issues/1"))
	r.Update(do(Back))
	wantView(t, r, "/issues/1")
}

func TestReplaceAModal(t *testing.T) {
	r := newSite()
	home := r.Current()
	r.Handle("/modal/{step}", func(req *http.Request) tea.Model {
		if r.Current() != home {
			t.Errorf("%s got the page %s, want the first screen", req.URL, r.Path())
		}
		return &page{req: req}
	})
	r.Navigate("/modal/1")
	r.Replace("/modal/2")
	wantView(t, r, "/modal/2")
}

func TestMethodOpensAModalOnTheNewPage(t *testing.T) {
	r := newSite()
	next := &page{}
	r.Handle("/modal", func(req *http.Request) tea.Model {
		if r.Current() != tea.Model(next) {
			t.Error("the modal got the page as it was before the Update")
		}
		return &page{req: req}
	})
	r.Update(do(func(tea.Model) (tea.Model, tea.Cmd) { return next, r.Navigate("/modal") }))
	wantView(t, r, "/modal")
}

func TestNoPageBelowTheNewScreen(t *testing.T) {
	r := NewRouter()
	for _, path := range []string{"/", "/home"} {
		r.Handle(path, func(req *http.Request) tea.Model {
			if r.Current() != nil || r.Path() != "" {
				t.Errorf("%s got the page %q, want no page", req.URL, r.Path())
			}
			return &page{req: req}
		})
	}
	r.Init()
	r.Replace("/home")
	wantView(t, r, "/home")
}

func TestPatternAndDepth(t *testing.T) {
	r := newSite()
	for i, step := range []struct{ path, pattern string }{
		{"/", "/"},
		{"/issues/5?tab=files", "/issues/{id}"},
		{"/issues/new", "/issues/new"},
	} {
		r.Navigate(step.path)
		if r.Pattern() != step.pattern || r.Depth() != i+1 {
			t.Errorf("%s has the pattern %q and the depth %d, want %q and %d", step.path, r.Pattern(), r.Depth(), step.pattern, i+1)
		}
	}
}

func TestPathWithoutAScreen(t *testing.T) {
	for _, path := range []string{"/isues/5", "/issues//5", "/issues/%zz", "issues/5", "", "/issues/none"} {
		r := newSite()
		r.Update(goTo(path))
		wantView(t, r, "404")
		if got := r.Pattern(); got != "" {
			t.Errorf("the 404 screen of %q has the pattern %q", path, got)
		}

		r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if _, ok := r.Current().(*page); !ok {
			t.Errorf("a key did not close the 404 screen of %q", path)
		}
	}
}

func TestMissingFirstScreenCanQuit(t *testing.T) {
	r := NewRouter()
	r.Init()
	_, cmd := r.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("ctrl+c did not quit")
	}
}

func TestResultWaitsForItsScreen(t *testing.T) {
	r := newSite()
	first := navigate(r, "/issues/1")
	loaded, clicked := result(r, text("issue 1")), r.View().OnMouse(nil)()

	second := navigate(r, "/issues/2")
	r.Update(loaded)
	r.Update(clicked)
	wantMessages(t, first)

	late := result(r, text("issue 2"))
	r.Update(do(Back))
	r.Update(late)
	wantMessages(t, first, tea.ResumeMsg{}, "issue 1", "click")
	wantMessages(t, second)
	if got := late.(Result).Msg; got != "issue 2" {
		t.Errorf("the root model reads %v, want the result of the closed screen", got)
	}

	navigate(r, "/issues/2")
	r.Update(do(Back))
	wantMessages(t, first, tea.ResumeMsg{}, "issue 1", "click", tea.ResumeMsg{})
}

func TestResultForTwoRoutersArrivesOnce(t *testing.T) {
	issues, pulls := newSite(), newSite()
	home := issues.Current().(*page)
	loaded := result(issues, text("loaded"))
	issues.Update(loaded)
	pulls.Update(loaded)

	navigate(issues, "/issues/1")
	issues.Update(do(Back))
	wantMessages(t, home, "loaded", tea.ResumeMsg{})
}

func TestRouterInARouter(t *testing.T) {
	inner, outer := NewRouter(), newSite()
	inner.Handle("/", func(req *http.Request) tea.Model { return &page{req: req, init: text("loaded")} })
	outer.Handle("/admin", func(*http.Request) tea.Model { return inner })
	execute(outer, outer.Navigate("/admin"))
	wantMessages(t, inner.Current().(*page), "loaded")

	_, cmd := outer.Update(do(func(m tea.Model) (tea.Model, tea.Cmd) { return m, outer.Navigate("/issues/1") }))
	execute(outer, cmd)
	wantMessages(t, outer.Current().(*page), "load /issues/1")
}

func TestOnlyTheVisibleScreenCanNavigate(t *testing.T) {
	r := newSite()
	navigate(r, "/issues/1")
	loggedIn := result(r, func() tea.Msg { return goTo("/issues/new") })
	navigate(r, "/issues/2")
	r.Update(loggedIn)
	wantView(t, r, "/issues/2")
	r.Update(do(Back))
	wantView(t, r, "/issues/new")

	for _, back := range []do{Back, func(m tea.Model) (tea.Model, tea.Cmd) { return m, r.Back() }} {
		r.update(r.history[0], back)
		wantView(t, r, "/issues/new")
	}
}

func TestSamePathOpensNoSecondScreen(t *testing.T) {
	r := newSite()
	for range 3 {
		r.Navigate("/issues/new")
	}
	if len(r.history) != 2 {
		t.Errorf("%d screens are open, want 2", len(r.history))
	}
}

func TestCommandsOfEachNavigation(t *testing.T) {
	r := newSite()
	home := r.Current().(*page)

	_, cmd := r.Update(goTo("/issues/1").and(text("last command of /")))
	execute(r, cmd)
	issue := r.Current().(*page)
	wantMessages(t, issue, "load /issues/1")

	tick := result(r, func() tea.Msg { return run(text("next tick")) })
	navigate(r, "/issues/2")
	r.Update(tick)
	_, cmd = r.Update(do(Back))
	execute(r, cmd)
	wantMessages(t, issue, "load /issues/1", tea.ResumeMsg{}, "load /issues/1", "next tick")

	_, cmd = r.Update(do(Back).and(text("deleted")))
	execute(r, cmd)
	wantMessages(t, home, tea.ResumeMsg{}, "last command of /", "deleted", "load /")
}

func TestMethodsInAScreen(t *testing.T) {
	r := newSite()
	home := r.Current().(*page)
	move := func(method func() tea.Cmd) *page {
		_, cmd := r.Update(do(func(m tea.Model) (tea.Model, tea.Cmd) {
			last := text("last command of " + r.Path())
			return m, tea.Batch(method(), last)
		}))
		execute(r, cmd)
		return r.Current().(*page)
	}

	issue := move(func() tea.Cmd { return r.Navigate("/issues/1") })
	wantMessages(t, issue, "load /issues/1")

	next := move(func() tea.Cmd { return r.Replace("/issues/2") })
	wantMessages(t, next, "last command of /issues/1", "load /issues/2")

	navigate(r, "/issues/new")
	move(func() tea.Cmd { return tea.Batch(r.Back(), r.Back()) })
	wantMessages(t, home, tea.ResumeMsg{}, "last command of /", "last command of /issues/new", "load /")
}

func TestClosedScreenCannotQuit(t *testing.T) {
	r := newSite()
	navigate(r, "/issues/1")
	_, countdown := r.Update(run(tea.Quit))
	r.Update(do(Back))
	if msg := countdown(); msg != nil {
		t.Errorf("the closed screen sent %T", msg)
	}

	navigate(r, "/issues/1")
	_, cmd := r.Update(do(Back).and(tea.Quit))
	if _, ok := cmd().(tea.BatchMsg)[0]().(tea.QuitMsg); !ok {
		t.Error("a screen cannot close and quit the program in one step")
	}
}

func TestFunctionInAComponentPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("the router ignored a navigation, and it gave no error")
		}
	}()
	component, _ := Navigate(&page{}, "/issues/1")
	component.View()
}

func TestEachScreenKnowsTheTerminal(t *testing.T) {
	small, large := tea.WindowSizeMsg{Width: 80, Height: 24}, tea.WindowSizeMsg{Width: 120, Height: 40}
	r := newSite(small)
	home := r.Current().(*page)

	issue := navigate(r, "/issues/1")
	r.Update(large)
	wantMessages(t, home, small, large)
	wantMessages(t, issue, small, large)
	wantMessages(t, navigate(r, "/issues/2"), large)

	for _, msg := range []tea.Msg{tea.ColorProfileMsg{}, tea.EnvMsg{}, tea.KeyboardEnhancementsMsg{}, tea.BackgroundColorMsg{}} {
		r := newSite()
		r.Update(msg)
		wantMessages(t, navigate(r, "/issues/1"), msg)
	}
}

func TestCommandsInARunningProgram(t *testing.T) {
	twice := tea.Batch(text("2"), text("2"))
	home := &page{init: tea.Sequence(text("1"), twice, func() tea.Msg { return goTo("/next") }, twice, text("3"), tea.Quit)}
	next := &page{}
	r := NewRouter()
	for pattern, p := range map[string]*page{"/": home, "/next": next} {
		r.Handle(pattern, func(req *http.Request) tea.Model {
			p.req = req
			return p
		})
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := tea.NewProgram(r, tea.WithContext(ctx), tea.WithInput(nil), tea.WithOutput(io.Discard)).Run(); err != nil {
		t.Fatal(err)
	}

	wantView(t, r, "/next")
	r.Back()
	for p, want := range map[*page]string{home: "122223", next: ""} {
		var got string
		for _, msg := range p.got {
			if s, ok := msg.(string); ok {
				got += s
			}
		}
		if got != want {
			t.Errorf("%s got the results %q, want %q", p.req.URL, got, want)
		}
	}
}
