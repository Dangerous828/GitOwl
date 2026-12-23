package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"gitowl/internal/gittest"
	"gitowl/internal/prefs"
	"gitowl/internal/workflow"
)

// editorRepo opens a repository with seed.txt changed, so its row and diff
// show.
func editorRepo(t *testing.T, w, h int) (*harness, string) {
	t.Helper()
	hr, dir := chromeRepo(t, w, h)
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "edited\n")
	hr.u.Refresh()
	hr.tt.Frame()
	return hr, dir
}

// doubleClick clicks label twice, as a double click, and renders the frame
// that takes it.
func (h *harness) doubleClick(label string) {
	h.T.Helper()
	h.click(label)
	h.click(label)
}

func TestEditorDoubleClickOpensTheFile(t *testing.T) {
	h, _ := editorRepo(t, 1280, 800)
	if h.u.editorPane.open {
		t.Fatal("editor opened before a double click")
	}
	h.doubleClick("seed.txt")
	p := &h.u.editorPane
	if !p.open || p.path != "seed.txt" || p.st == nil {
		t.Fatalf("editor %+v", p)
	}
	if got := p.st.Buffer.String(); got != "edited\n" {
		t.Fatalf("buffer %q", got)
	}
	if !h.tt.HasText(h.u.t("diffColumn")) {
		t.Fatalf("no Diff return in %q", h.tt.Texts())
	}
}

func TestEditorModeSwitchesDiffAndEdit(t *testing.T) {
	h, _ := editorRepo(t, 1280, 800)
	h.click(h.u.t("kitEditor"))
	p := &h.u.editorPane
	if !p.open || p.path != "seed.txt" || p.st == nil {
		t.Fatalf("Edit did not open the selected file: %+v", p)
	}
	h.click(h.u.t("diffColumn"))
	if p.open {
		t.Fatal("Diff did not leave the editor")
	}
	if !h.tt.HasText("Unified") {
		t.Fatalf("diff controls missing after Diff: %q", h.tt.Texts())
	}
	h.click(h.u.t("kitEditor"))
	if !p.open || p.path != "seed.txt" {
		t.Fatalf("Edit did not return to the file: %+v", p)
	}
}

func TestEditorSaveWritesTheFile(t *testing.T) {
	h, dir := editorRepo(t, 1280, 800)
	h.click(h.u.t("kitEditor"))
	p := &h.u.editorPane
	p.st.Insert("more\n")
	if !p.dirty() {
		t.Fatal("an edit left the buffer clean")
	}
	h.tt.Frame()
	h.click(h.u.t("identitySave"))
	body, err := os.ReadFile(filepath.Join(dir, "seed.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "more\nedited\n" {
		t.Fatalf("file %q", body)
	}
	if p.dirty() {
		t.Fatal("a saved buffer stayed dirty")
	}
}

func TestEditorSaveShortcut(t *testing.T) {
	h, dir := editorRepo(t, 1280, 800)
	h.click(h.u.t("kitEditor"))
	h.u.editorPane.st.Insert("x")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.tt.Frame()
	body, err := os.ReadFile(filepath.Join(dir, "seed.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "xedited\n" {
		t.Fatalf("⌘S did not save: %q", body)
	}
}

func TestEditorFollowsSelectionWhenClean(t *testing.T) {
	h, dir := editorRepo(t, 1280, 800)
	gittest.Write(t, filepath.Join(dir, "other.txt"), "other\n")
	h.u.Refresh()
	h.tt.Frame()
	h.click(h.u.t("kitEditor"))
	h.selectFile(workflow.Untracked, "other.txt")
	p := &h.u.editorPane
	if p.path != "other.txt" || p.st == nil {
		t.Fatalf("clean editor did not reload: %+v", p)
	}
	if got := p.st.Buffer.String(); got != "other\n" {
		t.Fatalf("buffer %q", got)
	}
}

func TestEditorKeepsDirtyFileOnSelection(t *testing.T) {
	h, dir := editorRepo(t, 1280, 800)
	gittest.Write(t, filepath.Join(dir, "other.txt"), "other\n")
	h.u.Refresh()
	h.tt.Frame()
	h.click(h.u.t("kitEditor"))
	p := &h.u.editorPane
	p.st.Insert("unsaved")
	h.selectFile(workflow.Untracked, "other.txt")
	if p.path != "seed.txt" || p.pending != "other.txt" {
		t.Fatalf("dirty editor left its file: %+v", p)
	}
	if got := p.st.Buffer.String(); got != "unsavededited\n" {
		t.Fatalf("buffer %q", got)
	}
	h.click(h.u.t("draftDiscard"))
	if p.path != "other.txt" || p.pending != "" {
		t.Fatalf("discard did not open the pending file: %+v", p)
	}
}

func TestEditorSavingReleasesThePendingFile(t *testing.T) {
	h, dir := editorRepo(t, 1280, 800)
	gittest.Write(t, filepath.Join(dir, "other.txt"), "other\n")
	h.u.Refresh()
	h.tt.Frame()
	h.click(h.u.t("kitEditor"))
	p := &h.u.editorPane
	p.st.Insert("saved")
	h.selectFile(workflow.Untracked, "other.txt")
	if p.pending != "other.txt" {
		t.Fatalf("pending %q", p.pending)
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.tt.Frame()
	if p.path != "other.txt" || p.pending != "" {
		t.Fatalf("save did not open the pending file: %+v", p)
	}
	body, err := os.ReadFile(filepath.Join(dir, "seed.txt"))
	if err != nil || string(body) != "savededited\n" {
		t.Fatalf("saved file %q, %v", body, err)
	}
}

func TestEditorTypesIntoTheFile(t *testing.T) {
	h, _ := editorRepo(t, 1280, 800)
	h.click(h.u.t("kitEditor"))
	h.tt.Frame()
	if !h.u.editorPane.st.Focused() {
		t.Fatal("the editor did not take the keyboard")
	}
	h.tt.Type("abc")
	h.tt.Frame()
	if got := h.u.editorPane.st.Buffer.String(); got != "abcedited\n" {
		t.Fatalf("typed buffer %q", got)
	}
}

func TestEditorToolbarOpensTheSelectedFile(t *testing.T) {
	h, _ := editorRepo(t, 1280, 800)
	h.click("Editor")
	p := &h.u.editorPane
	if !p.open || p.path != "seed.txt" {
		t.Fatalf("toolbar Editor did not open the selection: %+v", p)
	}
}

func TestEditorRowMenuOffersBothEditors(t *testing.T) {
	h, _ := toolHarness(t, prefs.Default())
	dir := h.Repo()
	gittest.Write(t, filepath.Join(dir, "a.txt"), "a\n")
	h.Commit(dir, "Initial")
	gittest.Write(t, filepath.Join(dir, "a.txt"), "b\n")
	h.open(dir)
	if err := h.tt.RightClick("a.txt"); err != nil {
		t.Fatal(err)
	}
	items := h.tt.Menu()
	for _, want := range []string{h.u.t("editInGitOwl"), "Open with Default App", "Show in Finder"} {
		if !slices.Contains(items, want) {
			t.Fatalf("menu %q misses %q", items, want)
		}
	}
	if err := h.tt.ChooseMenuItem(h.u.t("editInGitOwl")); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if !h.u.editorPane.open || h.u.editorPane.path != "a.txt" {
		t.Fatalf("menu edit did not open the file: %+v", h.u.editorPane)
	}
}

func TestEditorNarrowShowsInTheMainArea(t *testing.T) {
	h, _ := editorRepo(t, 720, 800)
	h.selectFile(workflow.Unstaged, "seed.txt")
	h.click(h.u.t("kitEditor"))
	p := &h.u.editorPane
	if !p.open || p.path != "seed.txt" {
		t.Fatalf("narrow Edit did not open: %+v", p)
	}
	if !h.tt.HasText(h.u.t("chromeBackToList")) {
		t.Fatalf("no Back in %q", h.tt.Texts())
	}
	h.click(h.u.t("chromeBackToList"))
	if h.tt.HasText("Unified") {
		t.Fatalf("Back stayed on the detail: %q", h.tt.Texts())
	}
}

func TestEditorBufferSurvivesARepositorySwitch(t *testing.T) {
	h, dir := editorRepo(t, 1280, 800)
	h.click(h.u.t("kitEditor"))
	p := &h.u.editorPane
	if !p.open || p.st == nil {
		t.Fatalf("editor did not open: %+v", p)
	}
	p.st.Insert("typed\n")
	if !p.dirty() {
		t.Fatal("an edit left the buffer clean")
	}
	other := h.Repo()
	h.open(other)
	h.open(dir)
	if !h.u.editorPane.open || h.u.editorPane.st == nil || !h.u.editorPane.dirty() {
		t.Fatalf("the editor did not come back: %+v", h.u.editorPane)
	}
	if got := h.u.editorPane.st.Buffer.String(); got != "typed\nedited\n" {
		t.Fatalf("buffer %q", got)
	}
}
