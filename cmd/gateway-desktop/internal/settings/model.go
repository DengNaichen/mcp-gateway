package settings

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// Bounds mirror the gateway's validateSettings so obvious mistakes are
// caught before a round trip; the gateway remains the authority.
const (
	minTools, maxTools     = 1, 12
	minTimeout, maxTimeout = 5, 180
	newProfileTools        = 6
	newProfileTimeout      = 45
)

type pingState struct {
	running bool
	ok      bool
	text    string
}

// modelState is the profile dialog's form. gen increments on every open
// so a late save or ping answer never lands on a different form.
type modelState struct {
	open    bool
	gen     int
	profile apitypes.ModelProfile // zero ID: new profile

	baseURL  string
	shownURL string // the redacted URL prefilled into baseURL
	model    string
	apiKey   string
	timeout  string
	maxTools string
	clearKey bool

	busy          bool
	confirmDelete bool
	err           string
	ping          pingState

	activating string
}

// displayEndpoint drops user info, query and fragment, which can carry
// credentials, before a base URL is shown.
func displayEndpoint(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment = nil, "", false, ""
	return u.String()
}

func endpointLabel(raw string) string {
	u, err := url.Parse(displayEndpoint(raw))
	if err != nil || u.Host == "" {
		return displayEndpoint(raw)
	}
	return u.Host + strings.TrimSuffix(u.Path, "/")
}

func (u *Page) credentialsPersistent() bool {
	return u.State != nil && u.State.CredentialsPersistent
}

func (u *Page) keyStatus(c *ui.Context, p apitypes.ModelProfile) {
	switch {
	case !p.KeyConfigured:
		theme.SailQuietStatus(c, i18n.T("settings.model.key.none"), theme.SailInkFaint, theme.SailInkMuted)
	case u.credentialsPersistent():
		theme.SailQuietStatus(c, i18n.T("settings.model.key.saved"), theme.SailSuccessInk, theme.SailInkMuted)
	default:
		theme.SailQuietStatus(c, i18n.T("settings.model.key.memory"), theme.SailWarningInk, theme.SailWarningInk)
	}
}

func (u *Page) renderModel(c *ui.Context) {
	if u.State == nil {
		return
	}
	profiles := u.State.Profiles
	if len(profiles) == 0 {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, i18n.T("settings.model.section")).FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong)
			theme.SailEmptyState(c, i18n.T("settings.model.empty_title"), i18n.T("settings.model.empty_desc"),
				i18n.T("settings.model.empty_action"), func() { u.openProfile(apitypes.ModelProfile{}) })
		})
		return
	}
	if !u.credentialsPersistent() && anyKeyConfigured(u.Core) {
		theme.SailAlertBox(c, theme.ToneWarning, "", i18n.T("settings.model.keychain_warning"))
	}
	add := func() {
		if theme.SailSmallButton(c.Key("settings-add-profile"), "＋ "+i18n.T("settings.model.add")).Clicked() {
			u.openProfile(apitypes.ModelProfile{})
		}
	}
	group(c, i18n.T("settings.model.section"), add, func() {
		for i, p := range profiles {
			u.renderProfileRow(c, i == 0, p)
		}
	})

	for _, p := range profiles {
		if !p.Active {
			continue
		}
		group(c, i18n.T("settings.model.params"), nil, func() {
			row(c, true, i18n.T("settings.model.timeout"), "", func() {
				monoValue(c, i18n.T("settings.model.timeout_value", p.TimeoutSeconds))
			})
			row(c, false, i18n.T("settings.model.max_tools"), i18n.T("settings.model.max_tools_hint"), func() {
				monoValue(c, strconv.Itoa(p.MaxTools))
			})
		})
	}
}

func (u *Page) renderProfileRow(c *ui.Context, first bool, p apitypes.ModelProfile) {
	r := ui.Row(c.Key("profile-row-"+p.ID)).FillWidth().MinHeight(56).Padding(10, 16).Gap(12).AlignItems(ui.Center)
	if !first {
		r.BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	}
	r.Children(func() {
		u.renderActivateRadio(c, p)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Model).FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine().Shrink(1).MinWidth(0).Tooltip(p.Model)
				if p.Active {
					theme.SailBadge(c, i18n.T("settings.model.current"), theme.ToneAccent).Shrink(0)
				}
			})
			ui.Text(c, endpointLabel(p.BaseURL)).Font("monospace").FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine().Tooltip(displayEndpoint(p.BaseURL))
		})
		ui.Row(c).Shrink(0).Gap(10).AlignItems(ui.Center).Children(func() {
			u.keyStatus(c, p)
			if theme.SailSmallButton(c.Key("profile-edit-"+p.ID), i18n.T("settings.model.edit")).Clicked() {
				u.openProfile(p)
			}
		})
	})
}

func (u *Page) renderActivateRadio(c *ui.Context, p apitypes.ModelProfile) {
	busy := u.model.activating != ""
	btn := ui.ButtonBase(c.Key("profile-activate-"+p.ID)).
		Size(18, 18).
		Radius(9).
		Center().
		Shrink(0).
		Background(theme.SailBgControl).
		Disabled(busy && !p.Active).
		Label(i18n.T("settings.model.activate"))
	ring := theme.SailBorderStrong
	if p.Active || u.model.activating == p.ID {
		ring = theme.SailAccent
	} else if btn.Hovered() {
		ring = theme.SailInkMuted
	}
	btn.Border(1.5, ring)
	if !p.Active {
		btn.Cursor(ui.CursorPointer).Tooltip(i18n.T("settings.model.activate"))
	}
	btn.Children(func() {
		if p.Active {
			ui.Box(c).Size(8, 8).Radius(4).Background(theme.SailAccent)
		}
	})
	if btn.Clicked() && !p.Active && !busy {
		u.activateProfile(p)
	}
}

func (u *Page) activateProfile(p apitypes.ModelProfile) {
	if u.Client == nil {
		return
	}
	u.model.activating = p.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := u.Client.ActivateModelProfile(ctx, p.ID)
		if err == nil {
			err = u.RefreshSync()
		}
		u.UpdateUI(func() {
			u.model.activating = ""
			if err != nil {
				u.Toasts.Push(err.Error())
				return
			}
			u.Toasts.Push(i18n.T("settings.model.activated", p.Model))
		})
	}()
}

func (u *Page) openProfile(p apitypes.ModelProfile) {
	shown := displayEndpoint(p.BaseURL)
	timeout, tools := p.TimeoutSeconds, p.MaxTools
	if p.ID == "" {
		timeout, tools = newProfileTimeout, newProfileTools
	}
	u.model = modelState{
		open:     true,
		gen:      u.model.gen + 1,
		profile:  p,
		baseURL:  shown,
		shownURL: shown,
		model:    p.Model,
		timeout:  strconv.Itoa(timeout),
		maxTools: strconv.Itoa(tools),
	}
}

// formSettings validates the form. The base URL it returns is the saved
// one when the redacted prefill was left untouched.
func (u *Page) formSettings() (apitypes.Settings, bool) {
	f := &u.model
	base := strings.TrimSpace(f.baseURL)
	model := strings.TrimSpace(f.model)
	if base == "" || model == "" {
		f.err = i18n.T("settings.profile.err_required")
		return apitypes.Settings{}, false
	}
	tools, err1 := strconv.Atoi(strings.TrimSpace(f.maxTools))
	timeout, err2 := strconv.Atoi(strings.TrimSpace(f.timeout))
	if err1 != nil || err2 != nil || tools < minTools || tools > maxTools || timeout < minTimeout || timeout > maxTimeout {
		f.err = i18n.T("settings.profile.err_range")
		return apitypes.Settings{}, false
	}
	if f.profile.ID != "" && base == f.shownURL {
		base = f.profile.BaseURL
	}
	f.err = ""
	return apitypes.Settings{BaseURL: base, Model: model, MaxTools: tools, TimeoutSeconds: timeout}, true
}

func (u *Page) pingProfile() {
	f := &u.model
	s, ok := u.formSettings()
	if !ok || u.Client == nil {
		return
	}
	gen, id := f.gen, f.profile.ID
	key, clear := strings.TrimSpace(f.apiKey), f.clearKey
	f.ping = pingState{running: true}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.TimeoutSeconds+10)*time.Second)
		defer cancel()
		res, err := u.Client.PingModel(ctx, s, id, key, clear)
		u.UpdateUI(func() {
			if !u.model.open || u.model.gen != gen {
				return
			}
			switch {
			case err != nil:
				u.model.ping = pingState{text: err.Error()}
			case !res.OK:
				u.model.ping = pingState{text: i18n.T("settings.profile.ping_failed")}
			default:
				u.model.ping = pingState{ok: true, text: i18n.T("settings.profile.ping_ok", res.Model, res.DurationMS)}
			}
		})
	}()
}

func (u *Page) saveProfile() {
	f := &u.model
	s, ok := u.formSettings()
	if !ok || u.Client == nil {
		return
	}
	key := strings.TrimSpace(f.apiKey)
	req := apitypes.SaveModelProfileRequest{
		ModelProfile: apitypes.ModelProfile{
			ID:             f.profile.ID,
			BaseURL:        s.BaseURL,
			Model:          s.Model,
			MaxTools:       s.MaxTools,
			TimeoutSeconds: s.TimeoutSeconds,
		},
		KeyUpdate: apitypes.KeyUpdate{APIKey: key, ClearKey: f.clearKey && key == ""},
		// Saving never blocks on the model answering; the dialog has
		// its own test button.
		SkipPing: true,
		// The first profile becomes the active one; others keep the
		// current choice until the user switches.
		KeepActive: !f.profile.Active && len(u.State.Profiles) > 0,
	}
	gen := f.gen
	f.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := u.Client.SaveModelProfileRequest(ctx, req)
		if err == nil {
			err = u.RefreshSync()
		}
		u.UpdateUI(func() {
			if u.model.gen != gen {
				return
			}
			u.model.busy = false
			if err != nil {
				u.model.err = err.Error()
				return
			}
			u.model.open = false
			u.model.apiKey = ""
			msg := i18n.T("settings.profile.saved")
			if key != "" && !u.credentialsPersistent() {
				msg = i18n.T("settings.profile.saved_memory")
			}
			u.Toasts.Push(msg)
		})
	}()
}

func (u *Page) deleteProfile() {
	f := &u.model
	if u.Client == nil || f.profile.ID == "" {
		return
	}
	gen, id := f.gen, f.profile.ID
	f.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := u.Client.DeleteModelProfile(ctx, id)
		if err == nil {
			err = u.RefreshSync()
		}
		u.UpdateUI(func() {
			if u.model.gen != gen {
				return
			}
			u.model.busy = false
			if err != nil {
				u.model.err = err.Error()
				return
			}
			u.model.open = false
			u.Toasts.Push(i18n.T("settings.profile.deleted"))
		})
	}()
}

func (u *Page) keyHint() string {
	f := &u.model
	switch {
	case f.clearKey:
		return i18n.T("settings.profile.key_hint.clearing")
	case f.profile.KeyConfigured && u.credentialsPersistent():
		return i18n.T("settings.profile.key_hint.saved")
	case f.profile.KeyConfigured:
		return i18n.T("settings.profile.key_hint.memory")
	case u.credentialsPersistent():
		return i18n.T("settings.profile.key_hint.new")
	default:
		return i18n.T("settings.profile.key_hint.new_memory")
	}
}

func formField(c *ui.Context, label string, first bool, field func(), hint string) {
	r := ui.Row(c).FillWidth().Padding(10, 20).Gap(16).AlignItems(ui.Start)
	if !first {
		r.BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	}
	r.Children(func() {
		ui.Text(c, label).Width(120).Shrink(0).Padding(8, 0, 0, 0).FontSize(13).TextColor(theme.SailInkStrong).SingleLine()
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(field)
			if hint != "" {
				ui.Text(c, hint).FontSize(12).TextColor(theme.SailInkMuted)
			}
		})
	})
}

func (u *Page) renderProfileDialog(c *ui.Context) {
	f := &u.model
	if !f.open {
		return
	}
	isNew := f.profile.ID == ""
	title := i18n.T("settings.profile.title_edit")
	if isNew {
		title = i18n.T("settings.profile.title_new")
	}
	ui.DialogBase(c.Key("settings-profile-dialog"), &f.open, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop).Padding(24)
		panel.Width(580).MaxWidthPercent(94)
		theme.ApplyModalSurface(panel).Clip()

		ui.Row(c).FillWidth().Padding(16, 20).BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).
			AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(theme.SailInkStrong)
		})

		ui.Column(c).FillWidth().Padding(6, 0).Children(func() {
			formField(c, i18n.T("settings.profile.base_url"), true, func() {
				theme.SailTextInput(c.Key("profile-base-url"), &f.baseURL).Grow(1).Font("monospace").
					Placeholder("https://api.example.com/v1").Disabled(f.busy)
			}, "")
			formField(c, i18n.T("settings.profile.model"), false, func() {
				theme.SailTextInput(c.Key("profile-model"), &f.model).Grow(1).Font("monospace").
					Placeholder("model-id").Disabled(f.busy)
			}, "")
			formField(c, i18n.T("settings.profile.api_key"), false, func() {
				placeholder := "sk-…"
				if f.profile.KeyConfigured && !f.clearKey {
					placeholder = "••••••••"
				}
				if theme.SailTextInput(c.Key("profile-api-key"), &f.apiKey).Grow(1).Password().
					Placeholder(placeholder).Disabled(f.busy).Changed() && f.apiKey != "" {
					f.clearKey = false
				}
				if f.profile.KeyConfigured && !f.clearKey && f.apiKey == "" {
					if theme.SailSmallButton(c.Key("profile-clear-key"), i18n.T("settings.profile.clear_key")).Disabled(f.busy).Clicked() {
						f.clearKey = true
					}
				}
			}, u.keyHint())
			formField(c, i18n.T("settings.model.timeout"), false, func() {
				theme.SailTextInput(c.Key("profile-timeout"), &f.timeout).Width(96).Font("monospace").Disabled(f.busy)
				ui.Text(c, i18n.T("settings.profile.seconds")).FontSize(12).TextColor(theme.SailInkMuted)
			}, "")
			formField(c, i18n.T("settings.profile.max_tools"), false, func() {
				theme.SailTextInput(c.Key("profile-max-tools"), &f.maxTools).Width(96).Font("monospace").Disabled(f.busy)
			}, "")
		})

		if f.err != "" {
			ui.Column(c).FillWidth().Padding(0, 20, 12, 20).Children(func() {
				theme.SailAlertBox(c, theme.ToneDanger, "", f.err)
			})
		}

		ui.Row(c).FillWidth().Padding(12, 20, 16, 20).Gap(8).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
			u.renderDialogLeft(c, isNew)
			ui.Box(c).Grow(1)
			if theme.SailButton(c.Key("profile-cancel"), i18n.T("settings.profile.cancel")).Disabled(f.busy).Clicked() {
				f.open = false
			}
			testLabel := i18n.T("settings.profile.test")
			if f.ping.running {
				testLabel = i18n.T("settings.profile.testing")
			}
			if theme.SailButton(c.Key("profile-test"), testLabel).Disabled(f.busy || f.ping.running).Clicked() {
				u.pingProfile()
			}
			saveLabel := i18n.T("settings.profile.save")
			if f.busy {
				saveLabel = i18n.T("settings.profile.saving")
			}
			if theme.SailPrimaryButton(c.Key("profile-save"), saveLabel).Disabled(f.busy).Clicked() {
				u.saveProfile()
			}
		})
	})
}

// renderDialogLeft shows delete (with a confirm step) and the last ping.
func (u *Page) renderDialogLeft(c *ui.Context, isNew bool) {
	f := &u.model
	if !isNew {
		label := i18n.T("settings.profile.delete")
		if f.confirmDelete {
			label = i18n.T("settings.profile.confirm_delete")
		}
		if theme.SailDangerButton(c.Key("profile-delete"), label).Disabled(f.busy).Clicked() {
			if f.confirmDelete {
				u.deleteProfile()
			} else {
				f.confirmDelete = true
			}
		}
	}
	switch {
	case f.ping.running:
		ui.Spinner(c).Size(14, 14)
	case f.ping.text != "" && f.ping.ok:
		theme.SailQuietStatus(c, f.ping.text, theme.SailSuccessInk, theme.SailSuccessInk).Shrink(1).MinWidth(0)
	case f.ping.text != "":
		theme.SailQuietStatus(c, f.ping.text, theme.SailDangerInk, theme.SailDangerInk).Shrink(1).MinWidth(0)
	}
}
