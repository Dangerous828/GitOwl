package desktop

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeTerminal is a terminalSession that records its life, so tests run
// without starting a shell.
type fakeTerminal struct {
	dir    string
	closed bool
}

func (f *fakeTerminal) View(c *ui.Context) ui.Element {
	return ui.Box(c).Focusable().Label("Fake terminal")
}

func (f *fakeTerminal) Close() error {
	f.closed = true
	return nil
}

// terminalLog records the sessions the panel starts.
type terminalLog struct{ made []*fakeTerminal }

func (l *terminalLog) start(dir string) (terminalSession, error) {
	f := &fakeTerminal{dir: dir}
	l.made = append(l.made, f)
	return f, nil
}

func TestChromeTerminalTogglesAndReleases(t *testing.T) {
	h, dir := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.click("Terminal")
	if !h.u.term.open || h.u.term.session == nil {
		t.Fatalf("Terminal did not open the panel: %+v", h.u.term)
	}
	if len(log.made) != 1 || log.made[0].dir != dir {
		t.Fatalf("sessions %+v, want one in %q", log.made, dir)
	}
	if !h.tt.Focused("Fake terminal") {
		t.Fatalf("terminal not focused in %q", h.tt.Texts())
	}

	h.click("Dismiss")
	if h.u.term.open || h.u.term.session != nil {
		t.Fatalf("close left the panel %+v", h.u.term)
	}
	if !log.made[0].closed {
		t.Fatal("close did not end the terminal")
	}

	// The next open starts a new terminal.
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open || len(log.made) != 2 {
		t.Fatalf("reopen made %d sessions, open %v", len(log.made), h.u.term.open)
	}
	if log.made[1] == log.made[0] || log.made[1].dir != dir {
		t.Fatalf("reopen reused %+v", log.made[1])
	}
}

func TestChromeTerminalShortcutToggles(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open {
		t.Fatal("⌥⌘T did not open the panel")
	}
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if h.u.term.open || h.u.term.session != nil || !log.made[0].closed {
		t.Fatalf("⌥⌘T did not close the panel: %+v", h.u.term)
	}
}

func TestChromeTerminalNeedsARepository(t *testing.T) {
	h, _ := chromeHarness(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.u.Do(ActionTerminal)
	h.tt.Frame()
	if h.u.term.open || len(log.made) != 0 {
		t.Fatalf("terminal opened without a repository: %+v", h.u.term)
	}
}

func TestChromeTerminalClosesOnRepositoryChange(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")

	other := h.Repo()
	h.open(other)
	if h.u.term.open || h.u.term.session != nil || !log.made[0].closed {
		t.Fatalf("switching repository left the terminal %+v", h.u.term)
	}

	// Closing the repository resets it too.
	h.click("Terminal")
	last := log.made[len(log.made)-1]
	h.u.CloseRepository()
	h.tt.Frame()
	if h.u.term.open || h.u.term.session != nil || !last.closed {
		t.Fatalf("closing the repository left the terminal %+v", h.u.term)
	}
}

func TestChromeTerminalInNarrowWindow(t *testing.T) {
	h, _ := chromeRepo(t, 700, 800)
	h.u.term.start = (&terminalLog{}).start

	h.click("Terminal")
	h.want("Fake terminal", "Dismiss")
	if !h.u.term.open {
		t.Fatal("the narrow window did not open the panel")
	}
}

func TestChromeTerminalStartFailure(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	h.u.term.start = func(string) (terminalSession, error) { return nil, errors.New("no library") }

	h.u.Do(ActionTerminal)
	h.tt.Frame()
	if h.u.term.open || h.u.term.session != nil {
		t.Fatalf("a failed start left the panel open: %+v", h.u.term)
	}
	h.want("The terminal could not start.", "no library")
}

func TestChromeTerminalGripResizes(t *testing.T) {
	const height = 800
	h, _ := chromeRepo(t, 1280, height)
	h.u.term.start = (&terminalLog{}).start
	h.click("Terminal")

	grip := func() float32 { return height - h.u.term.panelHeight() + terminalGripHeight/2 }
	const x = 700 // right of the navigation column, over the panel
	h.tt.Press(x, grip())
	h.tt.Move(x, grip()-100)
	h.tt.Frame()
	h.tt.Release(x, grip())
	if got := h.u.term.panelHeight(); got != terminalPanelHeight+100 {
		t.Fatalf("height %v after dragging up 100", got)
	}

	// Dragging far down stops at the minimum.
	h.tt.Press(x, grip())
	h.tt.Move(x, height-10)
	h.tt.Frame()
	h.tt.Release(x, height-10)
	if got := h.u.term.panelHeight(); got != terminalPanelMinHeight {
		t.Fatalf("height %v after dragging far down", got)
	}

	// Dragging far up stops at the maximum.
	h.tt.Press(x, grip())
	h.tt.Move(x, 10)
	h.tt.Frame()
	h.tt.Release(x, 10)
	if got := h.u.term.panelHeight(); got != terminalPanelMaxHeight {
		t.Fatalf("height %v after dragging far up", got)
	}
}
