package market

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	Local *MarketPageState
}

type marketIconEntry struct {
	loading bool
	failed  bool
	Img     ui.ImageSource
	Svg     *ui.SVG
}

type MarketPageState struct {
	Loaded        bool
	Loading       bool
	query         string
	RegistryQuery string
	filter        string // "all" | "http" | "stdio" | "installed"
	Items         []apitypes.MarketServer
	registryErr   string
	fetchErr      string

	InstallingID string
	showModal    bool
	modalItem    *apitypes.MarketServer
	modalInputs  map[string]string
	modalErr     string

	iconMu sync.Mutex
	icons  map[string]*marketIconEntry
}

func (u *Page) MarketState() *MarketPageState {
	if u.Local == nil {
		u.Local = &MarketPageState{
			filter:      "all",
			modalInputs: map[string]string{},
			icons:       map[string]*marketIconEntry{},
		}
	}
	return u.Local
}

type marketViewModel struct {
	installedCount   int
	featuredFiltered []apitypes.MarketServer
	registryFiltered []apitypes.MarketServer
}

func buildMarketViewModel(state *apitypes.Bootstrap, st *MarketPageState) marketViewModel {
	installedByID := make(map[string]bool)
	if state != nil {
		for _, s := range state.Registry.Servers {
			if !s.Demo {
				installedByID[s.ID] = true
			}
		}
	}

	var vm marketViewModel
	q := strings.ToLower(strings.TrimSpace(st.query))
	for _, item := range st.Items {
		item.Installed = item.Installed || installedByID[item.ServerID]
		if item.Installed {
			vm.installedCount++
		}
		if !marketMatchesFilter(item, st.filter) {
			continue
		}
		if q != "" && !marketMatchesLocalQuery(item, q) {
			continue
		}
		if item.Featured {
			vm.featuredFiltered = append(vm.featuredFiltered, item)
		} else {
			vm.registryFiltered = append(vm.registryFiltered, item)
		}
	}
	return vm
}

func (u *Page) RenderMarketContent(c *ui.Context) {
	st := u.MarketState()
	if !st.Loaded && !st.Loading && u.Client != nil {
		u.FetchMarket(st, "")
	}

	vm := buildMarketViewModel(u.State, st)

	u.renderMarketSearchBar(c, st)
	renderMarketFilterBar(c, st, vm.installedCount)

	if st.fetchErr != "" {
		theme.SailAlertBox(c, theme.ToneDanger, i18n.T("market.error.load"), st.fetchErr)
	}
	if st.registryErr != "" {
		theme.SailAlertBox(c, theme.ToneWarning, i18n.T("market.warning.registry_down"), st.registryErr)
	}

	u.renderMarketBody(c, st, vm)

	if st.showModal && st.modalItem != nil {
		u.renderMarketInstallModal(c, st, *st.modalItem)
	}
}

func (u *Page) renderMarketSearchBar(c *ui.Context, st *MarketPageState) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		inp := theme.SailTextInput(c.Key("mkt-search"), &st.query).
			Placeholder(i18n.T("market.search.placeholder")).
			Grow(1).
			MinWidth(0)
		if inp.Changed() && strings.TrimSpace(st.query) == "" && st.RegistryQuery != "" {
			u.FetchMarket(st, "")
		}
		if inp.Submitted() {
			u.FetchMarket(st, strings.TrimSpace(st.query))
		}

		regBtnLabel := i18n.T("market.search.registry")
		if st.Loading && st.RegistryQuery != "" {
			regBtnLabel = i18n.T("common.searching")
		}
		if theme.SailButton(c.Key("mkt-search-reg"), regBtnLabel).Disabled(st.Loading).Clicked() {
			u.FetchMarket(st, strings.TrimSpace(st.query))
		}
	})
}

func renderMarketFilterBar(c *ui.Context, st *MarketPageState, installedCount int) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		renderMarketFilterPill(c, st, "all", i18n.T("common.all"))
		renderMarketFilterPill(c, st, "http", i18n.T("market.filter.cloud"))
		renderMarketFilterPill(c, st, "stdio", i18n.T("market.filter.local"))
		renderMarketFilterPill(c, st, "installed", fmt.Sprintf(i18n.T("market.filter.installed"), installedCount))
	})
}

func (u *Page) renderMarketBody(c *ui.Context, st *MarketPageState, vm marketViewModel) {
	winW, _ := c.Size()
	cols := 3
	if winW > 0 && winW < 1040 {
		cols = 2
	}

	if st.Loading && len(st.Items) == 0 {
		theme.SailCard(c, func() {
			theme.SailQuietStatus(c, i18n.T("market.loading"), theme.SailWarningInk, theme.SailInkMuted)
		})
		return
	}
	if len(vm.featuredFiltered) == 0 && len(vm.registryFiltered) == 0 {
		actionLbl := ""
		var onAction func()
		qTrim := strings.TrimSpace(st.query)
		if qTrim != "" && qTrim != st.RegistryQuery {
			actionLbl = i18n.T("market.search.registry_cta")
			onAction = func() { u.FetchMarket(st, qTrim) }
		}
		theme.SailEmptyState(c, i18n.T("market.empty.title"), i18n.T("market.empty.subtitle"), actionLbl, onAction)
		return
	}

	if len(vm.featuredFiltered) > 0 {
		u.renderMarketGrid(c, st, vm.featuredFiltered, cols, "feat")
	}
	if len(vm.registryFiltered) > 0 {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, i18n.T("market.section.registry_results")).FontSize(13).FontWeight(600).TextColor(theme.SailInkBody)
				ui.Text(c, "registry.modelcontextprotocol.io").Font("monospace").FontSize(11.5).TextColor(theme.SailInkMuted)
			})
			u.renderMarketGrid(c, st, vm.registryFiltered, cols, "reg")
		})
	}
}

func renderMarketFilterPill(c *ui.Context, st *MarketPageState, id, label string) {
	if st.filter == id {
		if theme.SailSmallPrimaryButton(c.Key("mkt-flt-"+id), label).Clicked() {
			st.filter = id
		}
		return
	}
	if theme.SailSmallButton(c.Key("mkt-flt-"+id), label).Clicked() {
		st.filter = id
	}
}

func marketMatchesFilter(item apitypes.MarketServer, filter string) bool {
	switch filter {
	case "http":
		return item.Transport == "http"
	case "stdio":
		return item.Transport == "stdio"
	case "installed":
		return item.Installed
	default:
		return true
	}
}

func marketMatchesLocalQuery(item apitypes.MarketServer, q string) bool {
	if !item.Featured {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.ID, item.ServerID, item.Title, item.Publisher, item.Description, item.Endpoint, item.Command, strings.Join(item.Args, " "),
	}, " "))
	return strings.Contains(haystack, q)
}

func (u *Page) renderMarketGrid(c *ui.Context, st *MarketPageState, items []apitypes.MarketServer, cols int, prefix string) {
	for start := 0; start < len(items); start += cols {
		end := start + cols
		if end > len(items) {
			end = len(items)
		}
		rowIdx := start / cols
		ui.Row(c).Key(fmt.Sprintf("mkt-row-%s-%d", prefix, rowIdx)).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
			for i := start; i < end; i++ {
				item := items[i]
				ui.Column(c).Key("mkt-cell-" + prefix + "-" + item.ID).Grow(1).MinWidth(0).Children(func() {
					u.renderMarketCard(c, st, item)
				})
			}
			for pad := end - start; pad < cols; pad++ {
				ui.Box(c).Grow(1).MinWidth(0)
			}
		})
	}
}

func (u *Page) renderMarketCard(c *ui.Context, st *MarketPageState, item apitypes.MarketServer) {
	theme.ApplyCardElevation(
		ui.Column(c).
			FillWidth().
			Grow(1).
			Padding(16).
			Gap(12).
			Radius(10).
			Background(theme.SailBgSurface),
	).Justify(ui.SpaceBetween).Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				u.renderMarketIcon(c, st, item)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, item.Title).FontSize(13.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, item.Publisher).FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
						renderMarketChip(c, marketRunsLabel(item.Runs))
						if chip := marketAuthChipLabel(item); chip != "" {
							renderMarketChip(c, chip)
						}
					})
				})
			})

			ui.Text(c, item.Description).
				FontSize(12.5).
				LineHeight(1.45).
				TextColor(theme.SailInkBody).
				MaxLines(2)
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Text(c, item.ServerID).Font("monospace").FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine().Grow(1).MinWidth(0)
			if item.Installed {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					theme.SailQuietStatus(c, i18n.T("common.connected"), theme.SailSuccessInk, theme.SailSuccessInk)
					if theme.SailSmallButton(c.Key("mkt-view-"+item.ID), i18n.T("common.view")).Clicked() {
						u.OpenServiceDetail(item.ServerID)
					}
				})
			} else {
				busy := st.InstallingID == item.ID
				btnLabel := i18n.T("common.add")
				if marketHasRequiredInputs(item) {
					btnLabel = i18n.T("market.action.add_with_inputs")
				}
				if busy {
					if item.SignIn {
						btnLabel = i18n.T("common.signing_in")
					} else {
						btnLabel = i18n.T("common.adding")
					}
				}
				if theme.SailSmallButton(c.Key("mkt-add-"+item.ID), btnLabel).Disabled(st.InstallingID != "").Clicked() {
					if marketHasRequiredInputs(item) {
						copyItem := item
						st.modalItem = &copyItem
						st.modalInputs = map[string]string{}
						st.modalErr = ""
						st.showModal = true
					} else {
						u.installFromMarket(st, item, nil)
					}
				}
			}
		})
	})
}

func renderMarketChip(c *ui.Context, label string) {
	ui.Row(c).
		Padding(1, 6).
		Radius(4).
		Background(theme.SailBgMuted).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()
		})
}

// marketRunsLabel localizes the runtime token the backend puts on the wire:
// hosted remotes arrive as the zh-CN placeholder for "remote", while local
// runners (npx, uvx, ...) are already language-neutral.
func marketRunsLabel(runs string) string {
	if runs == i18n.TLang(i18n.LangZH, "market.runs.remote") {
		return i18n.T("market.runs.remote")
	}
	return runs
}

func marketHasRequiredInputs(item apitypes.MarketServer) bool {
	for _, inp := range item.Inputs {
		if inp.Required {
			return true
		}
	}
	return false
}

func marketAuthChipLabel(item apitypes.MarketServer) string {
	if item.SignIn {
		return i18n.T("market.badge.sign_in")
	}
	hasSecret := false
	hasRequired := false
	for _, inp := range item.Inputs {
		if inp.Required {
			hasRequired = true
			if inp.Secret {
				hasSecret = true
			}
		}
	}
	if hasSecret {
		return i18n.T("market.badge.credentials")
	}
	if hasRequired {
		return i18n.T("market.badge.params")
	}
	return ""
}

func (u *Page) renderMarketIcon(c *ui.Context, st *MarketPageState, item apitypes.MarketServer) {
	entry := u.MarketIcon(st, item)

	ui.Box(c).
		Size(34, 34).
		Radius(8).
		Background(theme.SailBgSubtle).
		Border(1, theme.SailBorder).
		Clip().
		Center().
		Shrink(0).
		Children(func() {
			if entry != nil && entry.Img != nil {
				ui.Image(c, entry.Img).Size(34, 34)
				return
			}
			if entry != nil && entry.Svg != nil {
				ui.Icon(c, entry.Svg).Size(22, 22)
				return
			}
			r, _ := utf8.DecodeRuneInString(strings.TrimSpace(item.Title))
			initial := "?"
			if r != utf8.RuneError && r != 0 {
				initial = strings.ToUpper(string(r))
			}
			ui.Text(c, initial).FontSize(13).FontWeight(700).TextColor(theme.SailInkStrong)
		})
}

// marketIcon shares the cached brand asset between market cards and service headers.
func (u *Page) MarketIcon(st *MarketPageState, item apitypes.MarketServer) *marketIconEntry {
	var entry *marketIconEntry
	if item.Icon != "" && u.Client != nil {
		st.iconMu.Lock()
		entry = st.icons[item.Icon]
		if entry == nil {
			entry = &marketIconEntry{loading: true}
			st.icons[item.Icon] = entry
			st.iconMu.Unlock()
			u.loadMarketIconAsync(st, item.ID, item.Icon)
		} else {
			st.iconMu.Unlock()
		}
	}

	return entry
}

func (u *Page) loadMarketIconAsync(st *MarketPageState, id, iconURL string) {
	if u.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		data, ct, err := u.Client.MarketIcon(ctx, id, iconURL)
		var decoded ui.ImageSource
		var parsedSVG *ui.SVG
		if err == nil && len(data) > 0 {
			if strings.Contains(ct, "svg") || strings.Contains(strings.ToLower(iconURL), ".svg") {
				parsedSVG, err = ui.ParseSVG(data)
			} else {
				decoded, err = ui.DecodeImage(data)
			}
		}
		u.UpdateUI(func() {
			st.iconMu.Lock()
			entry := st.icons[iconURL]
			if entry != nil {
				entry.loading = false
				if err != nil {
					entry.failed = true
				} else {
					entry.Img = decoded
					entry.Svg = parsedSVG
				}
			}
			st.iconMu.Unlock()
		})
	}()
}

func (u *Page) renderMarketInstallModal(c *ui.Context, st *MarketPageState, item apitypes.MarketServer) {
	ui.DialogBase(c.Key("mkt-install-dialog"), &st.showModal, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop)
		panel.Width(500).
			MaxWidthPercent(92).
			Padding(22).
			Gap(14)
		theme.ApplyModalSurface(panel)

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Grow(1).MinWidth(0).Children(func() {
				u.renderMarketIcon(c, st, item)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, i18n.T("market.modal.title", item.Title)).FontSize(15).FontWeight(700).TextColor(theme.SailInkStrong).SingleLine()
					ui.Text(c, item.Publisher+" · "+marketRunsLabel(item.Runs)).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
				})
			})
			if theme.SailSmallButton(c.Key("mkt-modal-close"), i18n.T("common.close")).Clicked() {
				st.showModal = false
			}
		})

		target := item.Endpoint
		if item.Transport == "stdio" {
			target = strings.TrimSpace(item.Command + " " + strings.Join(item.Args, " "))
		}
		ui.Box(c).FillWidth().Padding(8, 10).Radius(6).Background(theme.SailBgSubtle).Border(1, theme.SailBorder).Children(func() {
			ui.Text(c, target).Font("monospace").FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
		})

		if st.modalErr != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("market.modal.error_title"), st.modalErr)
		}

		for _, inp := range item.Inputs {
			field := inp
			val := st.modalInputs[field.Key]
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					label := field.Label
					if field.Required {
						label += " *"
					}
					ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
					renderMarketChip(c, field.Where)
				})
				ti := ui.TextInput(c.Key("mkt-inp-"+item.ID+"-"+field.Key), &val).
					Font("monospace").
					Placeholder(field.Placeholder).
					FillWidth()
				if field.Secret {
					ti.Password()
				}
				if ti.Changed() {
					st.modalInputs[field.Key] = val
				}
				if field.Description != "" {
					ui.Text(c, field.Description).FontSize(11.5).TextColor(theme.SailInkMuted)
				}
			})
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			if theme.SailButton(c.Key("mkt-modal-cancel"), i18n.T("common.cancel")).Disabled(st.InstallingID != "").Clicked() {
				st.showModal = false
			}
			confirmLabel := i18n.T("market.modal.confirm")
			if st.InstallingID == item.ID {
				confirmLabel = i18n.T("common.adding")
			}
			if theme.SailPrimaryButton(c.Key("mkt-modal-submit"), confirmLabel).Disabled(st.InstallingID != "").Clicked() {
				for _, inp := range item.Inputs {
					if inp.Required && strings.TrimSpace(st.modalInputs[inp.Key]) == "" {
						st.modalErr = i18n.T("market.modal.required_missing", inp.Label)
						return
					}
				}
				st.modalErr = ""
				u.installFromMarket(st, item, st.modalInputs)
			}
		})
	})
}

func (u *Page) FetchMarket(st *MarketPageState, query string) {
	if st.Loading || u.Client == nil {
		return
	}
	st.Loading = true
	st.fetchErr = ""
	st.registryErr = ""
	st.RegistryQuery = query

	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := u.Client.MarketServers(ctx, query)
		if err != nil {
			if apiclient.IsUnauthorized(err) {
				u.UpdateUI(func() { st.Loading = false })
				return err
			}
			u.UpdateUI(func() {
				st.Loading = false
				st.Loaded = true
				st.fetchErr = err.Error()
			})
			return nil
		}
		u.UpdateUI(func() {
			st.Loading = false
			st.Loaded = true
			st.Items = res.Items
			st.registryErr = res.RegistryError
		})
		return nil
	})
}

func (u *Page) installFromMarket(st *MarketPageState, item apitypes.MarketServer, inputs map[string]string) {
	if st.InstallingID != "" || u.Client == nil {
		return
	}
	st.InstallingID = item.ID
	copiedInputs := make(map[string]string, len(inputs))
	for k, v := range inputs {
		copiedInputs[k] = v
	}
	spec := item
	req := apitypes.InstallMarketRequest{
		ID:     item.ID,
		Inputs: copiedInputs,
	}
	if !item.Featured {
		req.Server = &spec
	}

	u.RunAsync(func() error {
		timeout := 35 * time.Second
		if item.SignIn {
			timeout = 305 * time.Second
			u.Notify(i18n.T("services.toast.oauth_opened", item.Title))
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		res, err := u.Client.InstallMarketServer(ctx, req)
		if err != nil {
			if apiclient.IsUnauthorized(err) {
				u.UpdateUI(func() { st.InstallingID = "" })
				return err
			}
			title, detail := telemetry.SplitAPIError(err)
			msg := title
			if detail != "" {
				msg += i18n.T("market.modal.separator") + detail
			}
			u.UpdateUI(func() {
				st.InstallingID = ""
				if st.showModal {
					st.modalErr = msg
				} else {
					st.fetchErr = msg
				}
			})
			return nil
		}

		_ = u.RefreshSync()
		u.UpdateUI(func() {
			st.InstallingID = ""
			st.showModal = false
			st.modalItem = nil
			st.modalInputs = map[string]string{}
			for i := range st.Items {
				if st.Items[i].ID == item.ID || st.Items[i].ServerID == res.Server.ID {
					st.Items[i].Installed = true
				}
			}
		})
		if res.SyncError != "" {
			u.Notify(fmt.Sprintf(i18n.T("market.toast.added_sync_failed"), item.Title))
		} else {
			u.Notify(fmt.Sprintf(i18n.T("market.toast.installed"), item.Title, res.ToolCount))
		}
		return nil
	})
}
