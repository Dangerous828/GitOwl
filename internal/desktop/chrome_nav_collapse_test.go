package desktop

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gitowl/internal/gittest"
	"gitowl/internal/workflow"
)

// navCollapseRepo opens a repository in a wide window with the navigation
// column expanded.
func navCollapseRepo(t *testing.T) *harness {
	t.Helper()
	h, _ := chromeRepo(t, 1280, 800)
	if !h.tt.HasText("Current changes") || !h.tt.HasText("All commits") {
		t.Fatalf("navigation not inline: %q", h.tt.Texts())
	}
	return h
}

func TestChromeNavCollapsesToIconStrip(t *testing.T) {
	h := navCollapseRepo(t)
	expanded, ok := h.tt.Find(h.u.t("chromeCurrentChanges"))
	if !ok || expanded.W <= chromeNavStripWidth {
		t.Fatalf("expanded tab %v, want the full column", expanded)
	}
	filter, ok := h.tt.Find(h.u.t("changesFilter"))
	if !ok {
		t.Fatalf("changes filter missing: %q", h.tt.Texts())
	}

	h.click(h.u.t("navCollapse"))
	if !h.u.prefs.NavHidden {
		t.Fatal("collapse did not set NavHidden")
	}
	if _, ok := h.tt.Find(h.u.t("chromeNavFilter")); ok {
		t.Fatal("collapsed navigation still shows the tree filter")
	}
	if _, ok := h.tt.Find(h.u.t("currentBranchName", "branch", "main")); ok {
		t.Fatal("collapsed navigation still shows the tree")
	}
	strip, ok := h.tt.Find(h.u.t("chromeCurrentChanges"))
	if !ok || !near(strip.W, chromeNavStripWidth-16, 1) {
		t.Fatalf("collapsed tab %v, want an icon in the %d strip", strip, chromeNavStripWidth)
	}
	if _, ok := h.tt.Find(h.u.t("navExpand")); !ok {
		t.Fatalf("expand button missing: %q", h.tt.Texts())
	}
	for _, label := range []string{"chromeAllCommits", "chromeSearch", "branchesTitle"} {
		if _, ok := h.tt.Find(h.u.t(label)); !ok {
			t.Fatalf("%s icon missing from the strip: %q", label, h.tt.Texts())
		}
	}
	main, ok := h.tt.Find(h.u.t("changesFilter"))
	if !ok || !near(filter.X-main.X, chromeNavWidth-chromeNavStripWidth, 8) {
		t.Fatalf("main content x %v, want %v nearer after the strip", main.X, filter.X)
	}

	h.click(h.u.t("navExpand"))
	if h.u.prefs.NavHidden {
		t.Fatal("expand left NavHidden set")
	}
	h.want("Current changes", "All commits", "Search")
	if _, ok := h.tt.Find(h.u.t("chromeNavFilter")); !ok {
		t.Fatal("expanded navigation lost the tree filter")
	}
}

func TestChromeNavStripSwitchesTabs(t *testing.T) {
	h := navCollapseRepo(t)
	h.click(h.u.t("navCollapse"))
	h.click(h.u.t("chromeAllCommits"))
	if h.u.middleTab != 1 {
		t.Fatalf("strip All commits left tab %d", h.u.middleTab)
	}
	// The repository rail's Search field carries the same label, so the
	// strip's Search is clicked by its place under All commits.
	commits, ok := h.tt.Find(h.u.t("chromeAllCommits"))
	if !ok {
		t.Fatalf("All commits icon missing: %q", h.tt.Texts())
	}
	h.tt.ClickAt(commits.X+commits.W/2, commits.Y+commits.H+4+commits.H/2)
	h.tt.Frame()
	if h.u.middleTab != 2 {
		t.Fatalf("strip Search left tab %d", h.u.middleTab)
	}
	h.click(h.u.t("chromeCurrentChanges"))
	if h.u.middleTab != 0 {
		t.Fatalf("strip Current changes left tab %d", h.u.middleTab)
	}
	// The branch icon unfolds the column so the tree can be used.
	h.click(h.u.t("branchesTitle"))
	if h.u.prefs.NavHidden {
		t.Fatal("branch icon did not unfold the navigation")
	}
}

func TestChromeNavShortcutToggles(t *testing.T) {
	h := navCollapseRepo(t)
	h.tt.Key(ui.Cmd, ui.KeyBackslash)
	h.tt.Frame()
	if !h.u.prefs.NavHidden {
		t.Fatal("⌘\\ did not collapse the navigation")
	}
	h.tt.Key(ui.Cmd, ui.KeyBackslash)
	h.tt.Frame()
	if h.u.prefs.NavHidden {
		t.Fatal("⌘\\ did not expand the navigation")
	}
}

func TestChromeNavHiddenPersists(t *testing.T) {
	h, store := chromeHarness(t, 1280, 800)
	dir := h.Repo()
	gittest.Write(t, filepath.Join(dir, "seed.txt"), "s\n")
	h.Commit(dir, "Initial")
	h.open(dir)
	h.click(h.u.t("navCollapse"))
	if !store.p.NavHidden {
		t.Fatalf("saved preferences lost the collapse: %+v", store.p)
	}

	// A new window starts from the saved preferences.
	h.u.CloseRepository()
	u2 := New(Options{
		Workflow:    workflow.New(h.Env.Runner),
		Preferred:   []string{"en-US"},
		Go:          func(fn func()) { fn() },
		Preferences: store.p,
	})
	tt2 := ui.NewTester(chromeWindow(u2), 1280, 800)
	u2.OpenPath(dir)
	tt2.Frame()
	if !u2.prefs.NavHidden {
		t.Fatalf("reload lost the collapse: %+v", u2.prefs)
	}
	if _, ok := tt2.Find(u2.t("navExpand")); !ok {
		t.Fatalf("reloaded window is not collapsed: %q", tt2.Texts())
	}
}

func TestChromeNavDrawerIgnoresCollapse(t *testing.T) {
	h, _ := chromeRepo(t, 1024, 800)
	h.u.prefs.NavHidden = true
	h.tt.Frame()
	h.click(sidebarShowLabel(h.u))
	h.tt.Advance(time.Second) // the drawer slides in first
	h.want("Current changes", "All commits")
	if _, ok := h.tt.Find(h.u.t("chromeNavFilter")); !ok {
		t.Fatal("drawer navigation lost its tree filter")
	}
}
