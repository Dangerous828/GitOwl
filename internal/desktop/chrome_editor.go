package desktop

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The embedded editor's sizes, in DIPs.
const (
	// editorHeaderHeight is the row with the file's name and Save.
	editorHeaderHeight = 36
)

// errEditorBinary says a file is not text, so the editor does not open it.
var errEditorBinary = errors.New("binary file")

// editorPane is the embedded editor in the Diff column. It edits the
// worktree file as it is on disk, so staged, unstaged and untracked files
// alike can be changed in place.
type editorPane struct {
	// open shows the editor instead of the diff.
	open bool
	// path is the worktree-relative path of the file in the editor.
	path string
	// st is the editor's buffer and view state, nil before a file loads.
	st *editor.State
	// pending is a file the selection asked for while the text had unsaved
	// changes. The editor keeps the old file until they are saved or
	// discarded.
	pending string
	// focus asks for the keyboard once, in the frame after opening.
	focus bool
	// err is why the file could not be read or saved.
	err string
	// binary says the file is not text; the editor shows why instead.
	binary bool
}

// dirty reports unsaved changes: the buffer differs from the text it was
// read or last saved with.
func (p *editorPane) dirty() bool {
	return p.st != nil && p.st.Buffer != nil && p.st.Buffer.Modified()
}

// load reads the file at abs into the editor as rel. On failure it leaves
// what the editor showed alone.
func (p *editorPane) load(abs, rel string) error {
	data, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return errEditorBinary
	}
	st := &editor.State{Buffer: editor.NewBuffer(string(data))}
	if lang := editor.LanguageFor(rel); lang != nil {
		st.Buffer.SetLanguage(lang)
	}
	p.path, p.st, p.pending, p.err, p.binary = rel, st, "", "", false
	p.focus = true
	return nil
}

// openEditorFile shows rel in the embedded editor, in the Diff column's Edit
// mode. A file with unsaved changes stays open, and rel waits in pending
// until they are saved or discarded.
func (u *UI) openEditorFile(rel string) {
	p := &u.editorPane
	if rel == "" {
		return
	}
	if p.st != nil && p.path == rel {
		p.open, p.focus = true, true
		return
	}
	if p.dirty() {
		p.open, p.pending = true, rel
		return
	}
	abs := u.worktreePath(rel)
	if abs == "" {
		return
	}
	if err := p.load(abs, rel); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			u.notice = &notice{code: codeFileMissing, detail: rel}
		case errors.Is(err, errEditorBinary):
			p.path, p.st, p.pending, p.err, p.binary = rel, nil, "", "", true
			p.open = true
		default:
			p.path, p.st, p.pending, p.err, p.binary = rel, nil, "", err.Error(), false
			p.open = true
		}
		return
	}
	p.open = true
	u.showDetail()
}

// editorFollowSelection keeps the open editor on the selected file: it
// reloads a clean editor, and waits on a dirty one until the user decides.
func (u *UI) editorFollowSelection(rel string) {
	p := &u.editorPane
	if !p.open {
		return
	}
	if p.path == rel {
		p.pending = ""
		return
	}
	if p.dirty() {
		p.pending = rel
		return
	}
	u.openEditorFile(rel)
	// Choosing another file in the list does not take the keyboard from it.
	p.focus = false
}

// setEditorMode shows the editor instead of the diff, or the diff again.
// Showing it opens the selected file when the editor has another one and no
// unsaved changes.
func (u *UI) setEditorMode(on bool) {
	p := &u.editorPane
	if !on {
		p.open = false
		return
	}
	if p.open {
		return
	}
	p.open = true
	if sel := u.wt.selected; sel != nil {
		u.openEditorFile(sel.path)
	} else if p.st != nil {
		p.focus = true
	}
}

// saveEditor writes the editor's text back to its file and reads the
// repository again. It reports whether it wrote.
func (u *UI) saveEditor() bool {
	p := &u.editorPane
	if !p.open || p.st == nil || p.path == "" || !p.dirty() {
		return false
	}
	abs := u.worktreePath(p.path)
	if abs == "" {
		return false
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(abs); err == nil {
		perm = info.Mode().Perm()
	}
	// Write beside the file and rename over it, as prefs.Store.Save does:
	// a full disk or a crash mid-write leaves the original intact.
	f, err := os.CreateTemp(filepath.Dir(abs), ".gitowl-edit-*")
	if err != nil {
		p.err = err.Error()
		return false
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, werr := p.st.Buffer.WriteTo(f)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, perm)
	}
	if werr == nil {
		werr = os.Rename(tmp, abs)
	}
	if werr != nil {
		p.err = werr.Error()
		return false
	}
	p.st.Buffer.MarkSaved()
	p.err = ""
	p.focus = true
	u.Refresh()
	if p.pending != "" {
		// The selection waited only on the unsaved text: open it now.
		u.loadPendingEditorFile()
	}
	return true
}

// loadPendingEditorFile opens the file that waited on unsaved changes, once
// they were saved or discarded.
func (u *UI) loadPendingEditorFile() {
	p := &u.editorPane
	if p.pending == "" {
		return
	}
	abs := u.worktreePath(p.pending)
	if abs == "" {
		p.pending = ""
		return
	}
	rel := p.pending
	if err := p.load(abs, rel); err != nil {
		p.err = err.Error()
		return
	}
	p.open = true
}

// chromeEditor draws the embedded editor in the Diff column: the file's
// header with Save, a hint when a selection waits on unsaved changes, and
// the editor itself.
func (u *UI) chromeEditor(c *ui.Context, tk kitTokens) {
	p := &u.editorPane
	switch {
	case p.binary:
		u.chromeEditorHeader(c, tk)
		kitPlaceholder(c, u.t("binaryTitle"), u.t("binaryBody"))
		return
	case p.st == nil && p.err != "":
		u.chromeEditorHeader(c, tk)
		kitPlaceholder(c, p.path, p.err)
		return
	case p.st == nil:
		u.chromeEditorHeader(c, tk)
		kitPlaceholder(c, u.t("editorNoFile"), "")
		return
	}
	u.chromeEditorHeader(c, tk)
	if p.pending != "" {
		u.chromeEditorPending(c, tk)
	}
	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		view := editor.View(c, p.st).Fill()
		if p.focus {
			// Focus, not AutoFocus: the editor is built again every frame, so
			// it is not new to the frame the switch opened it in.
			view.Focus()
			p.focus = false
		}
	})
}

// chromeEditorHeader names the file, marks unsaved changes, and offers Save.
func (u *UI) chromeEditorHeader(c *ui.Context, tk kitTokens) {
	p := &u.editorPane
	dir, file := splitPath(p.path)
	ui.Row(c).FillWidth().Height(editorHeaderHeight).Padding(0, 14).
		Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		if u.lay.narrow {
			back := kitSecondaryButton(c, u.t("chromeBackToList"), tk, false).Height(24)
			u.chromeMarkFocus(back)
			if back.Clicked() {
				u.lay.detail = false
			}
		}
		ui.Text(c, file).FontSize(13).FontWeight(600).TextColor(tk.text).
			SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		if dir != "" {
			ui.Text(c, strings.TrimSuffix(dir, "/")).FontSize(12).TextColor(tk.muted).
				SingleLine().Ellipsis("…").Shrink(2).MinWidth(0)
		}
		if p.dirty() {
			dot := ui.Box(c).Size(6, 6).Radius(3).Background(tk.warn).Shrink(0)
			dot.Label(u.t("editorUnsaved")).Tooltip(u.t("editorUnsaved"))
		}
		ui.Spacer(c)
		if p.err != "" {
			ui.Text(c, p.err).FontSize(11).TextColor(tk.del).
				SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		}
		save := kitSecondaryButton(c, u.t("identitySave"), tk, !p.dirty()).Height(28)
		u.chromeMarkFocus(save)
		if save.Clicked() {
			u.saveEditor()
		}
		// Back to the diff: the header has no room for the two-way
		// switch, and the editor is opened from the list.
		diff := kitSecondaryButton(c, u.t("diffColumn"), tk, false).Height(28)
		u.chromeMarkFocus(diff)
		if diff.Clicked() {
			u.setEditorMode(false)
		}
	})
}

// chromeEditorPending says that a selected file waits on unsaved changes,
// and lets them be saved or discarded before it opens.
func (u *UI) chromeEditorPending(c *ui.Context, tk kitTokens) {
	p := &u.editorPane
	ui.Row(c).FillWidth().Padding(0, 14, 8).Gap(8).AlignItems(ui.Center).
		Shrink(0).Children(func() {
		ui.Text(c, u.t("editorUnsavedSwitch", "path", p.pending)).FontSize(12).
			TextColor(tk.warn).Wrap().Grow(1).MinWidth(0)
		save := kitPillButton(c, u.t("identitySave"), tk, false)
		if save.Clicked() && (!p.dirty() || u.saveEditor()) {
			u.loadPendingEditorFile()
		}
		discard := kitPillButton(c, u.t("draftDiscard"), tk, false)
		if discard.Clicked() {
			u.loadPendingEditorFile()
		}
	})
}
