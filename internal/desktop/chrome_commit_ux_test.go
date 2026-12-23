package desktop

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gitowl/internal/gittest"
	"gitowl/internal/workflow"
)

// TestChromeStageFlashesMovedFile stages and unstages a file across areas and
// checks the highlight follows it, scrolls it into view, and expires.
func TestChromeStageFlashesMovedFile(t *testing.T) {
	h, dir := chromeRepo(t, 1280, 800)
	for i := range 24 {
		gittest.Write(t, filepath.Join(dir, fmt.Sprintf("f%02d.txt", i)), fmt.Sprintf("%d\n", i))
	}
	h.Git(dir, "add", "-A")
	h.u.Refresh()
	h.tt.Frame()
	h.click("f00.txt")
	var target workflow.Change
	for _, ch := range h.u.snap.Staged {
		if ch.Path == "f00.txt" {
			target = ch
		}
	}
	if target.Path == "" {
		t.Fatal("no staged f00.txt to unstage")
	}
	h.u.toggleStaged(target)
	h.tt.Frame()
	if want := (changeKey{area: workflow.Untracked, path: "f00.txt"}); h.u.wt.flashKey != want {
		t.Fatalf("flash %+v after unstaging, want %+v", h.u.wt.flashKey, want)
	}
	if !h.u.wt.flashUntil.After(time.Now()) {
		t.Fatal("flash did not start a hold")
	}
	idx := h.u.wt.chromeRowIndex(changeKey{area: workflow.Untracked, path: "f00.txt"})
	if idx < 0 {
		t.Fatal("untracked row missing after unstaging")
	}
	first, last := h.u.wt.chromeList.Visible()
	if idx < first || idx > last {
		t.Fatalf("moved row %d is not in view %d..%d", idx, first, last)
	}
	h.u.wt.flashUntil = time.Now().Add(-time.Millisecond)
	h.tt.Frame()
	if h.u.wt.flashKey != (changeKey{}) {
		t.Fatalf("expired flash kept %+v", h.u.wt.flashKey)
	}
}

// TestChromeCommitPanelFoldsBetweenStages checks the fold control only shows
// while both Staged and Unstaged have files, and that the panel reopens when
// one of them empties.
func TestChromeCommitPanelFoldsBetweenStages(t *testing.T) {
	h, dir := chromeRepo(t, 1280, 800)
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "edit\n")
	gittest.Write(t, filepath.Join(dir, "fresh.txt"), "new\n")
	h.u.Refresh()
	h.tt.Frame()
	if h.tt.HasText(h.u.t("commitPanelCollapse")) {
		t.Fatal("fold control shows with no staged files")
	}
	gittest.Write(t, filepath.Join(dir, "other.txt"), "o\n")
	h.Git(dir, "add", "other.txt")
	h.u.Refresh()
	h.tt.Frame()
	// Untracked files do not stand in for Unstaged ones: with fresh.txt
	// untracked and seed.txt unstaged, the staged file now makes both.
	h.want(h.u.t("commitPanelCollapse"))
	h.click(h.u.t("commitPanelCollapse"))
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Frame()
	if !h.u.chrome.composerHidden {
		t.Fatal("panel did not fold")
	}
	h.want("Show commit panel", "Generate Draft", "Commit")
	h.Git(dir, "add", "-A")
	h.u.Refresh()
	h.tt.Frame()
	if h.u.chrome.composerHidden {
		t.Fatal("folded panel stayed folded with one area")
	}
	// An untracked file is not an unstaged one: it does not bring the fold
	// control back.
	gittest.Write(t, filepath.Join(dir, "later.txt"), "l\n")
	h.u.Refresh()
	h.tt.Frame()
	if h.tt.HasText(h.u.t("commitPanelCollapse")) {
		t.Fatal("an untracked file counted as an unstaged one")
	}
}

// TestChromeComposerHeaderFoldsWithChevron reads the fold control's pixels:
// the close cross met at its centre, the chevron meets below it.
func TestChromeComposerHeaderFoldsWithChevron(t *testing.T) {
	h, dir := chromeRepo(t, 1280, 800)
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "edit\n")
	gittest.Write(t, filepath.Join(dir, "other.txt"), "o\n")
	h.Git(dir, "add", "other.txt")
	h.u.Refresh()
	h.tt.Frame()
	r, ok := h.tt.Find(h.u.t("commitPanelCollapse"))
	if !ok {
		t.Fatalf("no fold control in %q", h.tt.Texts())
	}
	img := h.tt.Image()
	scale := float32(img.Bounds().Dx()) / 1280
	cx, cy := int((r.X+r.W/2)*scale), int((r.Y+r.H/2)*scale)
	bg := img.RGBAAt(cx, cy-int(6*scale))
	ink := func(x, y int) bool {
		p := img.RGBAAt(x, y)
		return int(absByte(p.R, bg.R))+int(absByte(p.G, bg.G))+int(absByte(p.B, bg.B)) > 24
	}
	if ink(cx, cy) {
		t.Fatal("the fold control draws a close cross through its centre")
	}
	if !ink(cx, cy+int(2*scale)) {
		t.Fatal("no chevron stroke below the fold control's centre")
	}
}

// TestChromeCommitBubbleMirrorsMessage checks the folded bar's bubble shows
// the current message, follows edits, hides with Esc, and stays after Use.
func TestChromeCommitBubbleMirrorsMessage(t *testing.T) {
	h, srv := chromeAIHarness(t)
	dir := stagedRepo(h)
	h.open(dir)
	h.typeMessage("My own words")
	h.click(h.u.t("commitPanelCollapse"))
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Frame()
	h.want("My own words")
	// Esc hides the bubble only.
	h.press(ui.KeyEscape)
	if h.tt.HasText("My own words") {
		t.Fatalf("bubble stayed after Esc: %q", h.tt.Texts())
	}
	// The next edit shows it again, with the new content.
	h.u.cm.summary = "My own words again"
	h.u.cm.recompose()
	h.tt.Frame()
	h.want("My own words again")
	// A draft offers its actions: Regenerate asks again and Discard drops
	// it, while the bubble keeps reading the message.
	calls := srv.calls()
	h.click("Generate Draft")
	h.want("Use Draft", "Discard", "Regenerate")
	// The draft and the message are separate parts of the bubble: typing
	// does not cover the draft its actions belong to.
	h.want("AI draft", "Your message", "My own words again")
	h.click("Regenerate")
	if srv.calls() == calls {
		t.Fatal("Regenerate sent no request")
	}
	h.click("Discard")
	if h.u.ai.pending != nil || !h.tt.HasText("My own words again") {
		t.Fatalf("Discard: pending %v texts %q", h.u.ai.pending, h.tt.Texts())
	}
	// Use fills the message, and the bubble stays with what it filled.
	h.click("Generate Draft")
	h.click("Use Draft")
	if h.u.cm.message != draftText {
		t.Fatalf("Use Draft left %q", h.u.cm.message)
	}
	h.want("Add greeting", "Explain what changed.")
	// A press in the list hides it, and still selects the row.
	h.click("a.txt")
	if h.tt.HasText("Add greeting") {
		t.Fatal("bubble stayed after a list press")
	}
	if h.u.wt.selected == nil {
		t.Fatal("the list press was swallowed")
	}
}

// TestChromePartialReminderOnce checks the staged-file reminder appears,
// clears on Stage All, and does not repeat for the same content.
func TestChromePartialReminderOnce(t *testing.T) {
	h, dir := chromeRepo(t, 1280, 800)
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "staged\n")
	h.Git(dir, "add", "seed.txt")
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "staged\nplus\n")
	h.u.Refresh()
	h.tt.Frame()
	line := h.u.t("stagedChangedAgain")
	h.want(line)
	// Stage All folds the new work into the index and clears the reminder.
	h.click("Stage All")
	if h.tt.HasText(line) {
		t.Fatal("reminder stayed after staging")
	}
	// New worktree content against another index reminds again.
	h.Git(dir, "add", "seed.txt")
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "staged\nplus\nmore\n")
	h.u.Refresh()
	h.tt.Frame()
	h.want(line)
	// The first content returns: it was reminded already, so it is silent.
	h.Git(dir, "add", "seed.txt")
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "staged\nplus\n")
	h.u.Refresh()
	h.tt.Frame()
	if h.tt.HasText(line) {
		t.Fatal("the same content reminded again")
	}
}
