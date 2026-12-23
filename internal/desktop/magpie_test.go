package desktop

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gitowl/internal/gittest"
	"gitowl/internal/prefs"
	"gitowl/internal/secrets"
	"gitowl/internal/workflow"
)

// newMagpieHarness is a harness with the AI settings open and an in-memory
// Keychain.
func newMagpieHarness(t *testing.T) (*harness, *secrets.Memory) {
	t.Helper()
	g := gittest.New(t)
	keys := &secrets.Memory{}
	wf := workflow.New(g.Runner)
	wf.SetAI(workflow.AIConfig{Secrets: keys})
	p := prefs.Default()
	p.Language = "en"
	u := New(Options{Workflow: wf, Preferred: []string{"en-US"}, Preferences: p,
		Go: func(fn func()) { fn() }})
	tt := ui.NewTester(window(u), 1280, 800)
	u.openAISettings()
	tt.Frame()
	tt.Advance(time.Second) // let the dialog finish its entrance
	tt.Frame()
	return &harness{Env: g, u: u, tt: tt}, keys
}

// magpieServer serves Magpie's model list.
func magpieServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"object":"list","data":[
			{"id":"kimi/k3.1-pro","display_name":"Kimi K3.1 Pro","context_length":131072},
			{"id":"auto/hy4flash-free","display_name":"HY4 Flash Free","context_length":32768}
		]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMagpieOpenButton(t *testing.T) {
	h, _ := newMagpieHarness(t)
	opens := 0
	h.u.magpie.openApp = func() error { opens++; return nil }
	h.u.magpie.probe = func(string) ([]magpieModel, error) {
		t.Error("opening Magpie probed its service")
		return nil, errors.New("unexpected")
	}
	if err := h.tt.Click(h.u.t("magpieOpen")); err != nil {
		t.Fatalf("%v %q", err, h.tt.Texts())
	}
	h.tt.Frame()
	if opens != 1 {
		t.Fatalf("%d opens", opens)
	}
	// A failure is explained under the buttons.
	h.u.magpie.openApp = func() error { opens++; return errors.New("no app") }
	h.tt.Frame()
	if err := h.tt.Click(h.u.t("magpieOpen")); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if opens != 2 || h.u.magpie.hint != "magpieOpenFailed" || !h.u.magpie.hintErr {
		t.Fatalf("%d opens, magpie %+v", opens, h.u.magpie)
	}
}

func TestMagpieSettingsConnect(t *testing.T) {
	h, keys := newMagpieHarness(t)
	keys.Set(secrets.APIKeyAccount, "sk-existing")
	srv := magpieServer(t)
	h.u.magpie.probe = func(string) ([]magpieModel, error) { return fetchMagpieModels(srv.URL, srv.Client()) }
	h.u.magpie.openApp = func() error { t.Error("opened Magpie although its service answered"); return nil }
	h.u.magpie.readKey = func() (string, error) { return "sk-magpie-new", nil }

	if err := h.tt.Click(h.u.t("magpieUse")); err != nil {
		t.Fatalf("%v %q", err, h.tt.Texts())
	}
	h.tt.Frame()
	if h.u.prefs.AI.BaseURL != magpieBaseURL || h.u.form.baseURL != magpieBaseURL {
		t.Fatalf("base URL %q form %q", h.u.prefs.AI.BaseURL, h.u.form.baseURL)
	}
	if len(h.u.magpie.models) != 2 || !h.u.magpie.picker || h.u.magpie.connecting {
		t.Fatalf("magpie %+v", h.u.magpie)
	}
	// The existing key is not overwritten.
	if k, _ := keys.Get(secrets.APIKeyAccount); k != "sk-existing" {
		t.Fatalf("key %q", k)
	}
	for _, want := range []string{"Kimi K3.1 Pro", "kimi/k3.1-pro", "128K (131,072 tokens)", "HY4 Flash Free"} {
		if !h.tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, h.tt.Texts())
		}
	}
	// The search field narrows the list.
	if err := h.tt.Click(h.u.t("magpieSearchModels")); err != nil {
		t.Fatalf("%v %q", err, h.tt.Texts())
	}
	h.tt.Type("hy4")
	h.tt.Frame()
	if !h.tt.HasText("HY4 Flash Free") || h.tt.HasText("Kimi K3.1 Pro") {
		t.Fatalf("filtered list %q", h.tt.Texts())
	}
	// Choosing a model sets it and its context size.
	if err := h.tt.Click("HY4 Flash Free"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.u.prefs.AI.Model != "auto/hy4flash-free" || h.u.prefs.AI.ContextTokens != 32768 {
		t.Fatalf("AI %+v", h.u.prefs.AI)
	}
	if h.u.form.model != "auto/hy4flash-free" || h.u.magpie.picker {
		t.Fatalf("form %+v magpie %+v", h.u.form, h.u.magpie)
	}
}

func TestMagpieKeyKeepsSavedAndLeavesMissingEmpty(t *testing.T) {
	// A saved key stays; the one Magpie would give is ignored.
	h, keys := newMagpieHarness(t)
	keys.Set(secrets.APIKeyAccount, "sk-existing")
	h.u.magpie.probe = func(string) ([]magpieModel, error) {
		return []magpieModel{{ID: "m", DisplayName: "M", ContextLength: 8192}}, nil
	}
	h.u.magpie.readKey = func() (string, error) { return "sk-magpie-new", nil }
	h.u.magpieConnect()
	h.tt.Frame()
	if k, _ := keys.Get(secrets.APIKeyAccount); k != "sk-existing" || !h.u.form.hasKey {
		t.Fatalf("key %q form %+v", k, h.u.form)
	}

	// No saved key and none readable: the field stays empty for typing.
	h2, keys2 := newMagpieHarness(t)
	h2.u.magpie.probe = h.u.magpie.probe
	h2.u.magpie.readKey = func() (string, error) { return "", os.ErrNotExist }
	h2.u.magpieConnect()
	h2.tt.Frame()
	if k, _ := keys2.Get(secrets.APIKeyAccount); k != "" {
		t.Fatalf("key %q", k)
	}
	if h2.u.form.key != "" || h2.u.form.hasKey {
		t.Fatalf("form %+v", h2.u.form)
	}
}

func TestMagpieOpensAppAndPollsWhenNotRunning(t *testing.T) {
	h, _ := newMagpieHarness(t)
	probes, opens := 0, 0
	h.u.magpie.probe = func(string) ([]magpieModel, error) {
		probes++
		return nil, errors.New("connection refused")
	}
	h.u.magpie.openApp = func() error { opens++; return nil }
	h.u.magpie.readKey = func() (string, error) { t.Error("read the key without a service"); return "", nil }
	h.u.magpie.wait = func(time.Duration) {}
	h.u.magpieConnect()
	h.tt.Frame()
	if opens != 1 || probes != 1+magpiePollTries {
		t.Fatalf("%d opens, %d probes", opens, probes)
	}
	if h.u.magpie.hint != "magpieUnavailable" || !h.u.magpie.hintErr || h.u.magpie.connecting {
		t.Fatalf("magpie %+v", h.u.magpie)
	}
	if !h.tt.HasText(h.u.t("magpieUnavailable")) {
		t.Fatalf("hint missing in %q", h.tt.Texts())
	}
}

func TestMagpieConnectsAfterOpening(t *testing.T) {
	h, keys := newMagpieHarness(t)
	probes, opens := 0, 0
	h.u.magpie.probe = func(string) ([]magpieModel, error) {
		probes++
		if probes < 3 {
			return nil, errors.New("connection refused")
		}
		return []magpieModel{{ID: "kimi/k3.1-pro", DisplayName: "Kimi K3.1 Pro", ContextLength: 131072}}, nil
	}
	h.u.magpie.openApp = func() error { opens++; return nil }
	h.u.magpie.readKey = func() (string, error) { return "sk-magpie-key", nil }
	h.u.magpie.wait = func(time.Duration) {}
	h.u.magpieConnect()
	h.tt.Frame()
	if opens != 1 || probes != 3 {
		t.Fatalf("%d opens, %d probes", opens, probes)
	}
	if h.u.magpie.hint != "" || len(h.u.magpie.models) != 1 || h.u.prefs.AI.BaseURL != magpieBaseURL {
		t.Fatalf("magpie %+v AI %+v", h.u.magpie, h.u.prefs.AI)
	}
	if k, _ := keys.Get(secrets.APIKeyAccount); k != "sk-magpie-key" {
		t.Fatalf("key %q", k)
	}
}

func TestMagpieKeyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"lanKey":"sk-magpie-abc","other":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if key, err := readMagpieKeyFile(path); err != nil || key != "sk-magpie-abc" {
		t.Fatalf("key %q err %v", key, err)
	}
	if _, err := readMagpieKeyFile(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing file read without an error")
	}
}
