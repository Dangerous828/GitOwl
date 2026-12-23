package desktop

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"gitowl/internal/desktop/designicons"
)

// The embedded terminal's sizes, in DIPs.
const (
	// terminalPanelHeight is the panel's height until its grip moves it.
	terminalPanelHeight = 190
	// terminalPanelMinHeight and terminalPanelMaxHeight bound the panel
	// as its grip drags it taller or shorter.
	terminalPanelMinHeight = 120
	terminalPanelMaxHeight = 480
	// terminalGripHeight is the handle on the panel's top edge.
	terminalGripHeight = 6
	// terminalHeaderHeight is the row with the title and the close button.
	terminalHeaderHeight = 32
)

// terminalSession is one running terminal: the view it draws and how it is
// closed. Tests use a fake so that no shell runs.
type terminalSession interface {
	View(c *ui.Context) ui.Element
	Close() error
}

// mygoTerminal is terminalSession of MyGo's terminal plugin.
type mygoTerminal struct{ term *terminal.Terminal }

func (t *mygoTerminal) View(c *ui.Context) ui.Element { return terminal.View(c, t.term) }

func (t *mygoTerminal) Close() error { return t.term.Close() }

// startTerminal starts the user's login shell in dir, transparent so that
// the panel's glass shows through it.
func startTerminal(dir string) (terminalSession, error) {
	term, err := terminal.New(terminal.Options{
		Dir:         dir,
		Transparent: true,
		Padding:     terminal.Padding{X: 14, Y: 8},
	})
	if err != nil {
		return nil, err
	}
	return &mygoTerminal{term: term}, nil
}

// terminalPanel is the embedded terminal at the bottom of the review area.
// It runs one terminal in the open worktree, and closes it when the panel,
// the repository or the worktree changes, so the next open starts a new one.
type terminalPanel struct {
	open bool
	// height is the panel's height in DIPs, grip included; 0 is
	// terminalPanelHeight.
	height float32
	// focus asks the terminal for the keyboard focus once, in the frame
	// after opening.
	focus bool
	// session is the running terminal, nil while the panel is closed.
	session terminalSession
	// start makes a session in a directory. Tests replace it.
	start func(dir string) (terminalSession, error)
}

// panelHeight is the panel's height, the default until its grip sets one.
func (p *terminalPanel) panelHeight() float32 {
	if p.height > 0 {
		return p.height
	}
	return terminalPanelHeight
}

// openSession starts the terminal in dir unless one already runs.
func (p *terminalPanel) openSession(dir string) error {
	if p.session != nil {
		return nil
	}
	start := p.start
	if start == nil {
		start = startTerminal
	}
	s, err := start(dir)
	if err != nil {
		return err
	}
	p.session = s
	return nil
}

// closePanel hides the panel and ends its terminal.
func (p *terminalPanel) closePanel() {
	p.open = false
	p.focus = false
	p.reset()
}

// reset ends the terminal, if one runs, keeping the panel's state the
// caller sets.
func (p *terminalPanel) reset() {
	if p.session == nil {
		return
	}
	_ = p.session.Close()
	p.session = nil
}

// toggleTerminal opens or closes the embedded terminal of the open
// worktree.
func (u *UI) toggleTerminal() {
	if u.repo == nil {
		return
	}
	if u.term.open {
		u.term.closePanel()
		return
	}
	u.term.open = true
	u.term.focus = true
	if err := u.term.openSession(u.worktreePath("")); err != nil {
		u.term.closePanel()
		u.notice = &notice{code: codeTerminalFailed, detail: err.Error()}
	}
}

// chromeTerminal draws the embedded terminal under the review area: a grip
// that resizes it, a header with its title and close button, and the
// terminal itself over glass.
func (u *UI) chromeTerminal(c *ui.Context, tk kitTokens) {
	p := &u.term
	ui.Column(c).FillWidth().Height(p.panelHeight()).Shrink(0).
		Material(glass.Glass{}).Border(1, tk.border).BorderWidth(1, 0, 0, 0).
		Children(func() {
			u.chromeTerminalGrip(c, tk)
			ui.Row(c).FillWidth().Height(terminalHeaderHeight).Padding(0, 10).Gap(8).
				AlignItems(ui.Center).Children(func() {
				ui.Icon(c, designicons.Terminal()).Size(16, 16).TextColor(tk.text)
				ui.Text(c, u.t("kitTerminal")).FontSize(13).FontWeight(500).TextColor(tk.text).Grow(1)
				close := ui.ButtonBase(c).Size(24, 24).Radius(8).Label(u.t("dismiss")).AlignItems(ui.Center)
				close.Children(func() {
					ui.Icon(c, designicons.Close()).Size(14, 14).TextColor(tk.muted)
				})
				if close.Clicked() {
					p.closePanel()
				}
			})
			ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				if p.session == nil {
					return
				}
				view := p.session.View(c).Fill()
				if p.focus {
					view.AutoFocus()
					p.focus = false
				}
			})
		})
}

// chromeTerminalGrip is the handle on the panel's top edge. Dragging it up
// makes the terminal taller and dragging it down shorter, within
// terminalPanelMinHeight and terminalPanelMaxHeight.
func (u *UI) chromeTerminalGrip(c *ui.Context, tk kitTokens) {
	p := &u.term
	grip := ui.Box(c).FillWidth().Height(terminalGripHeight).Shrink(0).Cursor(ui.CursorResizeNS)
	if grip.Hovered() {
		grip.Background(tk.border)
	}
	_, dy, held := grip.Dragged()
	if held && dy != 0 {
		p.height = min(max(p.panelHeight()-dy, terminalPanelMinHeight), terminalPanelMaxHeight)
	}
}
