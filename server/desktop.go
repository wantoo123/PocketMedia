package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"pocketmedia/internal/netinfo"
	qrimg "pocketmedia/internal/qr"
)

type desktop struct {
	rt  *runtimeState
	win *mygo.Window

	tab    int
	logo   *ui.Bitmap
	qr     *ui.Bitmap
	qrURL  string
	closed atomic.Bool

	addrs         []netinfo.Addr
	selectedIP    string
	selectedLabel string

	form settingsForm

	logState ui.ListState

	startupPort int
	startupDir  string

	redetecting   atomic.Bool
	startingServe atomic.Bool
}

type settingsForm struct {
	dir        string
	port       float64
	maxStreams float64
	cacheGB    float64
	remux      bool
	thumbnails bool
	logLevel   string
	theme      string
	language   string
	note       string
	err        string
}

// Color tokens from HANDOFF.md section 3.
var (
	colGround   = ui.Hex("#e4e8ec")
	colPaper    = ui.Hex("#ffffff")
	colPanel    = ui.Hex("#f6f8fa")
	colInk      = ui.Hex("#111a22")
	colMuted    = ui.Hex("#56616d")
	colRed      = ui.Hex("#c2372a")
	colLine     = ui.Hex("#c9d1da")
	colStrong   = ui.RGBA(17, 26, 34, 0.25)
	colOk       = ui.Hex("#1d7f4f")
	colWarn     = ui.Hex("#a5650a")
	colDanger   = ui.Hex("#b3261e")
	colInk06    = ui.RGBA(17, 26, 34, 0.06)
	colInk10    = ui.RGBA(17, 26, 34, 0.10)
	colInk20    = ui.RGBA(17, 26, 34, 0.20)
	colLineSoft = ui.RGBA(201, 209, 218, 0.6)
	colWarnBg   = ui.RGBA(165, 101, 10, 0.15)
	colDangerBg = ui.RGBA(179, 38, 30, 0.15)
	colShadow   = ui.RGBA(17, 26, 34, 0.5)
)

// Lucide-style stroke icons, tinted by ui.Icon from the surrounding text color.
var (
	iconCopy    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>`))
	iconRefresh = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/></svg>`))
	iconFolder  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/></svg>`))
	iconShield  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/></svg>`))
	iconChevron = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`))
)

type buttonVariant int

const (
	btnInk buttonVariant = iota
	btnOutline
	btnText
)

func appTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = colGround
	t.Surface = colPaper
	t.SurfaceHover = ui.Hex("#f1f4f7")
	t.SurfacePressed = ui.Hex("#e7ebef")
	t.Border = colLine
	t.Text = colInk
	t.TextMuted = colMuted
	t.Accent = colInk
	t.AccentHover = ui.Hex("#1e2a34")
	t.AccentPressed = ui.Hex("#0b1219")
	t.AccentText = colPaper
	t.Danger = colDanger
	t.Warning = colWarn
	t.Success = colOk
	t.Selection = ui.RGBA(17, 26, 34, 0.16)
	t.Focus = ui.RGBA(17, 26, 34, 0.45)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Scrollbar = ui.RGBA(17, 26, 34, 0.28)
	t.InactiveAccent = colInk
	t.Radius = 4
	t.Spacing = 4
	t.FontSize = 13
	t.Font = bodyFont
	return t
}

func newDesktop(rt *runtimeState, state windowState) *desktop {
	d := &desktop{
		rt:       rt,
		addrs:    rt.snapshot().Addrs,
		logState: ui.ListState{FollowEnd: true},
	}
	if bmp, err := ui.DecodeBitmap(iconPNG); err == nil {
		d.logo = bmp
	}
	cfg := rt.config()
	d.startupPort = cfg.Server.Port
	d.startupDir = cfg.Library.Dir
	d.chooseAddr(state.AddrIP)
	d.resetForm()
	return d
}

func (d *desktop) attachWindow(win *mygo.Window) {
	d.win = win
	go d.signalLoop()
}

func (d *desktop) signalLoop() {
	for {
		select {
		case <-d.rt.changed:
			mygo.RunOnMain(func() {
				if d.closed.Load() || d.win == nil || d.win.IsDestroyed() {
					return
				}
				d.ensureQR()
				d.win.Invalidate()
			})
		case <-d.rt.ctx.Done():
			return
		}
	}
}

func (d *desktop) chooseAddr(savedIP string) {
	d.selectedIP = ""
	d.selectedLabel = ""
	if len(d.addrs) == 0 {
		return
	}
	if savedIP != "" {
		for _, a := range d.addrs {
			if a.IP == savedIP {
				d.selectedIP, d.selectedLabel = a.IP, a.Label
				return
			}
		}
	}
	for _, a := range d.addrs {
		if !a.Loopback {
			d.selectedIP, d.selectedLabel = a.IP, a.Label
			return
		}
	}
	d.selectedIP, d.selectedLabel = d.addrs[0].IP, d.addrs[0].Label
}

func (d *desktop) addrLabels() []string {
	labels := make([]string, len(d.addrs))
	for i, a := range d.addrs {
		labels[i] = a.Label
	}
	return labels
}

func (d *desktop) applyAddrSelection() {
	for _, a := range d.addrs {
		if a.Label == d.selectedLabel {
			d.selectedIP = a.IP
			d.qrURL = ""
			d.ensureQR()
			return
		}
	}
}

func (d *desktop) ensureQR() {
	url := d.rt.accessURL(d.selectedIP)
	if url == "" {
		d.qr = nil
		d.qrURL = ""
		return
	}
	if url == d.qrURL && d.qr != nil {
		return
	}
	img, err := qrimg.Image(url, 248)
	if err != nil {
		d.rt.logger.Warn("generate QR code failed", "error", err)
		d.qr = nil
		d.qrURL = ""
		return
	}
	d.qr = ui.NewBitmap(img)
	d.qrURL = url
}

func (d *desktop) saveWindowState() {
	st := loadWindowState(d.rt.dataDir)
	if d.win != nil && !d.win.IsDestroyed() && !d.win.IsMaximized() && !d.win.IsMinimized() {
		b := d.win.Bounds()
		if b.Width >= 880 && b.Height >= 620 {
			st.X, st.Y, st.Width, st.Height = b.X, b.Y, b.Width, b.Height
		}
	}
	st.AddrIP = d.selectedIP
	if err := saveWindowState(d.rt.dataDir, st); err != nil {
		d.rt.logger.Warn("save window state failed", "error", err)
	}
}

func (d *desktop) resetForm() {
	cfg := d.rt.config()
	d.form = settingsForm{
		dir:        cfg.Library.Dir,
		port:       float64(cfg.Server.Port),
		maxStreams: float64(cfg.Server.MaxConcurrentStreams),
		cacheGB:    float64(cfg.Media.CacheMaxGB),
		remux:      cfg.Media.Remux,
		thumbnails: cfg.Media.Thumbnails,
		logLevel:   levelLabel(cfg.Logging.Level),
		theme:      themeLabel(cfg.UI.Theme),
		language:   "简体中文",
	}
}

func (d *desktop) applySettings(c *ui.Context) {
	cfg := d.rt.config()
	dir := strings.TrimSpace(d.form.dir)
	if dir == "" {
		d.form.err = "视频库目录不能为空"
		c.Toast("视频库目录不能为空")
		return
	}
	cfg.Library.Dir = dir
	cfg.Server.Port = int(d.form.port)
	cfg.Server.MaxConcurrentStreams = int(d.form.maxStreams)
	cfg.Media.CacheMaxGB = int(d.form.cacheGB)
	cfg.Media.Remux = d.form.remux
	cfg.Media.Thumbnails = d.form.thumbnails
	cfg.Logging.Level = levelValue(d.form.logLevel)
	cfg.UI.Theme = themeValue(d.form.theme)
	cfg.UI.Language = "zh-CN"
	if err := d.rt.ApplyConfig(cfg); err != nil {
		d.form.err = err.Error()
		c.Toast("保存失败：" + err.Error())
		return
	}
	mygo.Theme.SetSource(themeSource(cfg.UI.Theme))
	cfg = d.rt.config()
	d.form = settingsForm{
		dir:        cfg.Library.Dir,
		port:       float64(cfg.Server.Port),
		maxStreams: float64(cfg.Server.MaxConcurrentStreams),
		cacheGB:    float64(cfg.Media.CacheMaxGB),
		remux:      cfg.Media.Remux,
		thumbnails: cfg.Media.Thumbnails,
		logLevel:   levelLabel(cfg.Logging.Level),
		theme:      themeLabel(cfg.UI.Theme),
		language:   "简体中文",
	}
	if cfg.Server.Port != d.startupPort || cfg.Library.Dir != d.startupDir {
		d.form.note = "端口或视频库目录的修改将在重启程序后生效。"
	}
	d.rt.logger.Info("settings applied from desktop")
	c.Toast("设置已保存")
}

func (d *desktop) view(c *ui.Context) {
	// The redesign is light-only (HANDOFF.md section 3). The theme setting
	// stays in config and still calls mygo.Theme.SetSource, but the client
	// always renders with the fixed light palette.
	c.SetTheme(appTheme())
	snap := d.rt.snapshot()
	ui.Column(c).Fill().Background(colGround).Children(func() {
		d.header(c, snap)
		switch d.tab {
		case 0:
			d.overview(c, snap)
		case 1:
			d.settingsView(c, snap)
		case 2:
			d.logsView(c)
		}
	})
}

func (d *desktop) header(c *ui.Context, snap runtimeSnapshot) {
	ui.Row(c).Height(56).Shrink(0).AlignItems(ui.Center).PaddingX(28).
		BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		if d.logo != nil {
			ui.Image(c, d.logo).Size(28, 28).Radius(9).Shrink(0)
		}
		ui.Text(c, "PocketMedia").FontSize(15).FontWeight(600).LetterSpacing(-0.15).
			TextColor(colInk).Margin(0, 0, 0, 10).SingleLine()
		ui.Text(c, "移动硬盘里的私人视频站").FontSize(12).TextColor(colMuted).
			Margin(0, 0, 0, 12).SingleLine()

		ui.Row(c).Height(55).Margin(0, 0, 0, 40).AlignItems(ui.Center).Gap(28).Children(func() {
			labels := []string{"概览", "设置", "日志"}
			for i, label := range labels {
				idx := i
				active := d.tab == idx
				tab := ui.ButtonBase(c).Height(55).Padding(0).Gap(0).Justify(ui.Center)
				color := colMuted
				weight := 400
				if active {
					color = colInk
					weight = 600
				} else if tab.Hovered() {
					color = colInk
				}
				tab.TextColor(color).Children(func() {
					ui.Text(c, label).FontSize(14).FontWeight(weight).TextColor(color).SingleLine()
					if active {
						ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(2).Background(colRed)
					}
				})
				tab.OnClick(func() { d.tab = idx })
			}
		})

		ui.Spacer(c)
		status, color := statusLabel(snap)
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(color)
			ui.Text(c, status).FontSize(13).FontWeight(500).TextColor(color).SingleLine()
		})
		ui.Text(c, "v"+version).FontSize(12).TextColor(colMuted).FontFeatures("tnum").
			Margin(0, 0, 0, 20).SingleLine()
	})
}

func statusLabel(snap runtimeSnapshot) (string, ui.Color) {
	switch {
	case snap.Running:
		return "运行中", colOk
	case snap.Starting:
		return "正在启动…", colWarn
	case snap.ServerErr != "":
		return "启动失败", colDanger
	default:
		return "已停止", colMuted
	}
}

// actionButton draws the three button styles of the design: ink primary,
// paper outlined, and borderless text (with an optional leading icon).
func actionButton(c *ui.Context, label string, icon *ui.SVG, height, padX float32, variant buttonVariant, disabled bool, onClick func()) ui.Element {
	b := ui.ButtonBase(c).Height(height).Radius(4).PaddingX(padX)
	if icon != nil {
		b.Gap(6)
	} else {
		b.Gap(0)
	}
	if disabled {
		b.Disabled(true)
	}
	hovered := b.Hovered() && !disabled
	fg := colInk
	switch variant {
	case btnInk:
		bg := colInk
		if hovered {
			bg = ui.RGBA(17, 26, 34, 0.9)
		}
		b.Background(bg).TextColor(colPaper)
		fg = colPaper
	case btnOutline:
		border := colLine
		if hovered {
			border = ui.RGBA(17, 26, 34, 0.4)
		}
		b.Background(colPaper).Border(1, border).TextColor(colInk)
	case btnText:
		fg = colMuted
		if hovered {
			fg = colInk
		}
		b.TextColor(fg)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(14).TextColor(fg).Shrink(0)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}

func subtleTextButton(c *ui.Context, label string, size float32, disabled bool, onClick func()) ui.Element {
	b := ui.ButtonBase(c).Height(18).Padding(0).Gap(0)
	if disabled {
		b.Disabled(true)
	}
	fg := colMuted
	if b.Hovered() && !disabled {
		fg = colInk
	}
	b.TextColor(fg).Children(func() {
		ui.Text(c, label).FontSize(size).FontWeight(400).TextColor(fg).SingleLine()
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}

func selectControl(c *ui.Context, selected *string, options []string) ui.Element {
	sel := ui.SelectBase(c, selected)
	tr := sel.Trigger
	tr.Height(36).Radius(4).Padding(0, 12).Background(colPaper).Border(1, colLine).TextColor(colInk)
	switch {
	case tr.Focused() || sel.Open():
		tr.BorderColor(ui.RGBA(17, 26, 34, 0.6))
	case tr.Hovered():
		tr.BorderColor(ui.RGBA(17, 26, 34, 0.3))
	}
	tr.Children(func() {
		ui.Text(c, *selected).FontSize(14).TextColor(colInk).Grow(1).SingleLine()
		ui.Icon(c, iconChevron).FontSize(14).TextColor(colMuted).Shrink(0)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Padding(4).Radius(4).Background(colPaper).Border(1, colLine).
			Shadow(0, 6, 18, 0, ui.RGBA(17, 26, 34, 0.14))
		for _, opt := range options {
			item := sel.Item(opt).Height(32).Padding(0, 10).Radius(3).TextColor(colInk)
			if item.Highlighted() {
				item.Background(colInk06)
			}
			item.Children(func() {
				ui.Text(c, opt).FontSize(13).TextColor(colInk).SingleLine()
			})
		}
	})
	return tr
}

func textInputStyled(c *ui.Context, value *string, mono bool) ui.Element {
	in := ui.TextInput(c, value).Height(36).Padding(0, 12).Radius(4).
		Background(colPaper).Border(1, colLine).TextColor(colInk).FontSize(14)
	if mono {
		in = in.Font("monospace").FontSize(13)
	}
	return in
}

func numberInput(c *ui.Context, value *float64, lo, hi float64) ui.Element {
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) }
	row := ui.Row(c)
	text := ui.Local(row, "number-text", func() string { return format(*value) })
	row.Children(func() {
		in := ui.TextInput(c, text).Height(36).Padding(0, 12).Radius(4).
			Background(colPaper).Border(1, colLine).TextColor(colInk).FontSize(14).
			FontFeatures("tnum").Grow(1)
		if in.Focused() {
			if v, err := strconv.ParseFloat(strings.TrimSpace(*text), 64); err == nil && v >= lo && v <= hi {
				*value = math.Round(v)
			}
		} else {
			*text = format(*value)
		}
		if in.Shortcut(0, ui.KeyUp) {
			v := min(hi, *value+1)
			*value = v
			*text = format(v)
		}
		if in.Shortcut(0, ui.KeyDown) {
			v := max(lo, *value-1)
			*value = v
			*text = format(v)
		}
	})
	return row
}

func switchControl(c *ui.Context, on *bool) ui.Element {
	sw := ui.SwitchBase(c, on).Size(36, 20).Radius(10).FocusRingColor(colInk)
	bg := colInk20
	if *on {
		bg = colInk
	} else if sw.Hovered() {
		bg = ui.RGBA(17, 26, 34, 0.28)
	}
	sw.Background(bg)
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X + 2
		if *on {
			x = r.X + r.W - 18
		}
		p.Fill(ui.Rect{X: x, Y: r.Y + 2, W: 16, H: 16}, colPaper, 8)
	})
	return sw
}

func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit && exp < 4; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02 15:04")
}

func levelLabel(v string) string {
	switch v {
	case "debug":
		return "调试 (debug)"
	case "warn":
		return "警告 (warn)"
	case "error":
		return "错误 (error)"
	default:
		return "信息 (info)"
	}
}

func levelValue(label string) string {
	switch label {
	case "调试 (debug)":
		return "debug"
	case "警告 (warn)":
		return "warn"
	case "错误 (error)":
		return "error"
	default:
		return "info"
	}
}

func themeLabel(v string) string {
	switch v {
	case "dark":
		return "深色"
	case "light":
		return "浅色"
	default:
		return "跟随系统"
	}
}

func themeValue(label string) string {
	switch label {
	case "深色":
		return "dark"
	case "浅色":
		return "light"
	default:
		return "system"
	}
}

func themeSource(v string) mygo.ThemeSource {
	switch v {
	case "dark":
		return mygo.ThemeDark
	case "light":
		return mygo.ThemeLight
	default:
		return mygo.ThemeSystem
	}
}
