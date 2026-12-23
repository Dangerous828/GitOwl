package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"gitowl/internal/desktop/designicons"
	"gitowl/internal/prefs"
)

// Magpie is the local AI gateway GitOwl can take its draft service from.
const (
	// magpieBaseURL is Magpie's OpenAI-compatible API on this Mac.
	magpieBaseURL = "http://127.0.0.1:3425/v1"
	// magpieProbeTimeout bounds one model-list request.
	magpieProbeTimeout = 2 * time.Second
	// magpiePollDelay and magpiePollTries wait up to ten seconds for
	// Magpie's service after the app is opened.
	magpiePollDelay = 500 * time.Millisecond
	magpiePollTries = 20
)

// magpieModel is one model in Magpie's model list.
type magpieModel struct {
	ID            string `json:"id"`
	DisplayName   string `json:"display_name"`
	ContextLength int    `json:"context_length"`
}

// magpieState is the "Use Magpie" action on the AI settings page: its
// progress, the hint under the button, and the model list it read.
type magpieState struct {
	connecting bool
	// hint is the message key under the button; hintErr says it is a
	// failure rather than progress.
	hint    string
	hintErr bool

	// models is what Magpie serves, shown by the chooser while picker is
	// open with filter as its search text.
	models []magpieModel
	picker bool
	filter string

	// These are replaced by tests; nil uses the real Mac.
	probe   func(baseURL string) ([]magpieModel, error)
	openApp func() error
	readKey func() (string, error)
	wait    func(time.Duration)
}

// magpieBaseURLSetting is the Service URL row with the Use Magpie button,
// its hint, and the model chooser once models are read.
func (u *UI) magpieBaseURLSetting() settingsItem {
	f := &u.form
	return settingsItem{ID: "baseURL", Title: u.t("aiBaseURL"), Description: u.t("aiBaseURLHint"),
		Build: func(c *ui.Context) {
			tk := kitDesignTokens(c.Theme().Dark)
			m := &u.magpie
			ui.Column(c).FillWidth().MinWidth(0).Gap(8).Key("ai:baseURL").Children(func() {
				ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						box := ui.TextInput(c, &f.baseURL).FillWidth().Height(kitFieldH).
							Label(u.t("aiBaseURL")).Placeholder("https://api.openai.com/v1")
						if box.Changed() {
							p := u.prefs
							p.AI.BaseURL = f.baseURL
							u.setPreferences(p)
							if strings.TrimSpace(f.baseURL) != magpieBaseURL {
								u.magpie.models, u.magpie.picker = nil, false
							}
						}
					})
					if kitSecondaryButton(c, u.t("magpieUse"), tk, m.connecting).Clicked() && !m.connecting {
						u.magpieConnect()
					}
					open := ui.ButtonBase(c).Key("magpie:open").Height(kitFieldH).Padding(0, 10).
						Radius(10).AlignItems(ui.Center).Label(u.t("magpieOpen"))
					if open.Hovered() {
						open.Background(tk.text.Alpha(.05))
					}
					open.Children(func() {
						ui.Text(c, u.t("magpieOpen")).FontSize(12).FontWeight(500).SingleLine().TextColor(tk.acx)
					})
					if open.Clicked() {
						u.magpieOpen()
					}
				})
				if m.hint != "" {
					color := tk.muted
					if m.hintErr {
						color = tk.del
					}
					ui.Text(c, u.t(m.hint)).FontSize(12).Wrap().TextColor(color)
				}
				if len(m.models) == 0 {
					return
				}
				u.magpieModelChooser(c, tk)
			})
		}}
}

// magpieConnect fills the draft service from Magpie: its local API address,
// its key when none is saved yet, and the models it serves. The service is
// probed in the background; when it does not answer, Magpie is opened and
// probed again for ten seconds.
func (u *UI) magpieConnect() {
	m := &u.magpie
	if m.connecting {
		return
	}
	m.connecting, m.hint, m.hintErr = true, "magpieConnecting", false
	probe := m.probe
	if probe == nil {
		probe = probeMagpie
	}
	openApp := m.openApp
	if openApp == nil {
		openApp = openMagpie
	}
	readKey := m.readKey
	if readKey == nil {
		readKey = readMagpieKey
	}
	wait := m.wait
	if wait == nil {
		wait = time.Sleep
	}
	u.background(func() func() {
		models, err := probe(magpieBaseURL)
		opened := true
		if err != nil {
			if openErr := openApp(); openErr != nil {
				opened = false
			}
			for tries := 0; tries < magpiePollTries && err != nil; tries++ {
				wait(magpiePollDelay)
				models, err = probe(magpieBaseURL)
			}
		}
		if err != nil {
			return func() {
				m.connecting = false
				m.hintErr = true
				if opened {
					m.hint = "magpieUnavailable"
				} else {
					m.hint = "magpieOpenFailed"
				}
			}
		}
		key, _ := readKey()
		hasKey, saved := false, false
		var keyErr error
		if u.wf != nil {
			hasKey, keyErr = u.wf.HasAPIKey()
			if keyErr == nil && !hasKey && key != "" {
				keyErr = u.wf.SaveAPIKey(key)
				saved = keyErr == nil
			}
		}
		return func() {
			m.connecting = false
			m.hint, m.hintErr = "", false
			m.models, m.picker, m.filter = models, len(models) > 0, ""
			p := u.prefs
			p.AI.BaseURL = magpieBaseURL
			u.form.baseURL = magpieBaseURL
			u.setPreferences(p)
			if keyErr != nil {
				u.form.keyErr = keyErr.Error()
			}
			if saved {
				u.form.key = ""
			}
			if saved || hasKey {
				u.form.hasKey, u.form.keyLoaded = true, true
			}
		}
	})
}

// magpieOpen opens the Magpie app on request, without probing its service.
func (u *UI) magpieOpen() {
	m := &u.magpie
	openApp := m.openApp
	if openApp == nil {
		openApp = openMagpie
	}
	u.background(func() func() {
		err := openApp()
		return func() {
			if m.connecting {
				return
			}
			if err != nil {
				m.hint, m.hintErr = "magpieOpenFailed", true
				return
			}
			m.hint, m.hintErr = "", false
		}
	})
}

// magpieSelectModel makes a model and its context size the draft settings.
func (u *UI) magpieSelectModel(model magpieModel) {
	p := u.prefs
	p.AI.Model = model.ID
	if n := magpieContext(model.ContextLength); n > 0 {
		p.AI.ContextTokens = n
		u.form.contextCustom, u.form.contextErr = false, false
		u.form.contextText = strconv.Itoa(n)
	}
	u.form.model = model.ID
	u.magpie.picker = false
	u.setPreferences(p)
}

// magpieContext fits a model's context length to the sizes GitOwl accepts,
// and is 0 when the model reports none.
func magpieContext(n int) int {
	if n <= 0 {
		return 0
	}
	return min(max(n, prefs.MinContextTokens), prefs.MaxContextTokens)
}

// magpieModelChooser is the model dropdown: a trigger naming the current
// model and, while open, a search field over Magpie's list.
func (u *UI) magpieModelChooser(c *ui.Context, tk kitTokens) {
	m := &u.magpie
	label := u.prefs.AI.Model
	if label == "" {
		label = u.t("magpieChooseModel")
	}
	trigger := ui.ButtonBase(c).Key("magpie:choose").FillWidth().Height(kitFieldH).Padding(0, 12).
		Radius(11).Background(tk.surf).Border(1, tk.bd2).AlignItems(ui.Center).Justify(ui.Start).
		Label(u.t("magpieChooseModel"))
	if m.picker {
		trigger.Background(tk.sel)
	}
	trigger.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(500).SingleLine().Ellipsis("…").Grow(1).
			MinWidth(0).TextColor(tk.text)
		ui.Icon(c, designicons.ChevronDown()).Size(14, 14).TextColor(tk.muted)
	})
	if trigger.Clicked() {
		m.picker = !m.picker
		if m.picker {
			m.filter = ""
		}
	}
	if !m.picker {
		return
	}
	ui.Column(c).FillWidth().MinWidth(0).Gap(6).Padding(8).Radius(12).
		Background(tk.surf).Border(1, tk.bd2).Children(func() {
		ui.TextInput(c, &m.filter).FillWidth().Height(kitFieldH).
			Label(u.t("magpieSearchModels")).Placeholder(u.t("magpieSearchModels") + "…")
		filter := strings.ToLower(strings.TrimSpace(m.filter))
		shown := 0
		ui.Scroll(c).FillWidth().MaxHeight(220).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for _, model := range m.models {
					name := model.DisplayName
					if name == "" {
						name = model.ID
					}
					if filter != "" && !strings.Contains(strings.ToLower(name+" "+model.ID), filter) {
						continue
					}
					shown++
					u.magpieModelRow(c, tk, model, name)
				}
			})
		})
		if shown == 0 {
			ui.Text(c, u.t("magpieNoModels")).FontSize(12).TextColor(tk.muted)
		}
	})
}

// magpieModelRow is one model: its name, id and context size.
func (u *UI) magpieModelRow(c *ui.Context, tk kitTokens, model magpieModel, name string) {
	on := u.prefs.AI.Model == model.ID
	b := ui.ButtonBase(c).Key("magpie:model:"+model.ID).FillWidth().Height(40).Padding(0, 10).
		Radius(8).AlignItems(ui.Center).Justify(ui.Start).Label(name)
	if on {
		b.Background(tk.sel)
	} else if b.Hovered() {
		b.Background(tk.text.Alpha(.05))
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, name).FontSize(13).FontWeight(500).SingleLine().Ellipsis("…").TextColor(tk.text)
				ui.Text(c, model.ID).FontSize(11).SingleLine().Ellipsis("…").TextColor(tk.muted)
			})
			if model.ContextLength > 0 {
				ui.Text(c, u.t("aiContextPreset", "k", model.ContextLength/1024, "tokens", model.ContextLength)).
					FontSize(11).TextColor(tk.muted).Shrink(0)
			}
		})
	})
	if b.Clicked() {
		u.magpieSelectModel(model)
	}
}

// probeMagpie reads Magpie's model list from its OpenAI-compatible API.
func probeMagpie(baseURL string) ([]magpieModel, error) {
	return fetchMagpieModels(baseURL, &http.Client{Timeout: magpieProbeTimeout})
}

// fetchMagpieModels gets and decodes the model list at baseURL+"/models".
func fetchMagpieModels(baseURL string, client *http.Client) ([]magpieModel, error) {
	resp, err := client.Get(strings.TrimRight(baseURL, "/") + "/models")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("magpie: models: %s", resp.Status)
	}
	var reply struct {
		Data []magpieModel `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return nil, err
	}
	return reply.Data, nil
}

// openMagpie opens the Magpie app, which starts its local service.
func openMagpie() error { return exec.Command("open", "-a", "Magpie").Run() }

// readMagpieKey reads Magpie's LAN API key from its settings file.
func readMagpieKey() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return readMagpieKeyFile(filepath.Join(home, ".config", "magpie", "settings.json"))
}

// readMagpieKeyFile reads the lanKey field of one Magpie settings file.
func readMagpieKeyFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var settings struct {
		LANKey string `json:"lanKey"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return "", err
	}
	return strings.TrimSpace(settings.LANKey), nil
}
