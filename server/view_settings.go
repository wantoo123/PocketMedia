package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (d *desktop) settingsView(c *ui.Context, snap runtimeSnapshot) {
	ui.Column(c).Grow(1).Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(24, 28, 24, 28).Children(func() {
				ui.Row(c).AlignItems(ui.Baseline).Gap(16).Children(func() {
					ui.Text(c, "设置").Font(displayFont).FontSize(34).FontWeight(500).LineHeight(1.2).
						LetterSpacing(-0.34).TextColor(colInk).SingleLine()
					ui.Text(c, "改动写入 data\\config.json，只保存在程序目录里，不安装、不写注册表。").
						FontSize(13).TextColor(colMuted).SingleLine()
				})

				if d.form.err != "" {
					ui.Text(c, d.form.err).FontSize(13).TextColor(colDanger).
						Selectable().Margin(16, 0, 0, 0)
				}
				if d.form.note != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Margin(16, 0, 0, 0).Children(func() {
						ui.Text(c, d.form.note).FontSize(12).TextColor(colWarn).Grow(1)
						actionButton(c, "立即重启", nil, 32, 12, btnOutline, false, func() {
							mygo.App.Relaunch()
						})
					})
				}

				ui.Row(c).AlignItems(ui.Start).Gap(56).Margin(24, 0, 0, 0).Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						d.librarySettingsSection(c)
						d.serviceSettingsSection(c)
					})
					ui.Column(c).Grow(1).Children(func() {
						d.mediaSettingsSection(c)
						d.appearanceSettingsSection(c, snap)
					})
				})
			})
		})
		ui.Row(c).Height(64).Shrink(0).AlignItems(ui.Center).Gap(10).PaddingX(28).
			BorderWidth(1, 0, 0, 0).BorderColor(colLine).Children(func() {
			actionButton(c, "保存设置", nil, 36, 16, btnInk, false, func() {
				d.applySettings(c)
			})
			actionButton(c, "放弃修改", nil, 36, 16, btnOutline, false, d.resetForm)
			ui.Spacer(c)
			ui.Text(c, "配置只写在程序目录，删除目录即完成卸载。").
				FontSize(12).TextColor(colMuted).SingleLine()
		})
	})
}

func settingsSection(c *ui.Context, title string, content func()) {
	ui.Column(c).BorderWidth(1, 0, 0, 0).BorderColor(colStrong).Padding(16, 0, 24, 0).Children(func() {
		ui.Text(c, title).Font(displayFont).FontSize(22).FontWeight(500).LineHeight(1).
			TextColor(colInk).SingleLine()
		ui.Column(c).Margin(16, 0, 0, 0).Gap(16).Children(content)
	})
}

func formField(c *ui.Context, label, hint string, control func()) {
	ui.Column(c).Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine()
		ui.Column(c).Margin(6, 0, 0, 0).Children(control)
		if hint != "" {
			ui.Text(c, hint).FontSize(12).LineHeight(1.55).TextColor(colMuted).Margin(6, 0, 0, 0)
		}
	})
}

func (d *desktop) librarySettingsSection(c *ui.Context) {
	settingsSection(c, "视频库", func() {
		formField(c, "视频库目录",
			"相对程序目录，可填 \".\" 让程序目录本身作为视频库；绝对路径不随程序移动。修改后需重启程序。",
			func() {
				textInputStyled(c, &d.form.dir, true).Placeholder("videos")
			})
		dir := strings.TrimSpace(d.form.dir)
		resolved := resolveLibraryDir(d.rt.baseDir, dir)
		ui.Column(c).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "解析为").FontSize(12).TextColor(colMuted).Shrink(0).SingleLine()
				ui.Text(c, resolved).Font("monospace").FontSize(12).TextColor(colMuted).Grow(1).
					SingleLine().Tooltip(resolved).Selectable()
			})
			if filepath.IsAbs(dir) {
				ui.Text(c, "当前填写的是绝对路径（非便携）。").FontSize(12).
					TextColor(colWarn).Margin(6, 0, 0, 0)
			}
		})
	})
}

func (d *desktop) serviceSettingsSection(c *ui.Context) {
	settingsSection(c, "服务", func() {
		ui.Row(c).AlignItems(ui.Start).Gap(16).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				formField(c, "端口", "1024–65535；被占用时自动顺延。修改后需重启程序。", func() {
					numberInput(c, &d.form.port, 1024, 65535)
				})
			})
			ui.Column(c).Grow(1).Children(func() {
				formField(c, "最大并发流", "超出后新的播放请求返回 503。", func() {
					numberInput(c, &d.form.maxStreams, 1, 32)
				})
			})
		})
		ui.Row(c).AlignItems(ui.Start).Gap(10).BorderWidth(1, 0, 0, 0).BorderColor(colLine).
			Padding(14, 0, 0, 0).Children(func() {
			ui.Row(c).Height(19).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, iconShield).FontSize(14).TextColor(colOk)
			})
			ui.Text(c, "仅接受私有 IPv4 来源；二维码令牌 + HttpOnly 会话；无 PIN、无账号、无下载。").
				FontSize(12).LineHeight(1.6).TextColor(colMuted).Grow(1)
		})
	})
}

func (d *desktop) mediaSettingsSection(c *ui.Context) {
	settingsSection(c, "媒体", func() {
		switchRow(c, "MKV / TS remux", "容器不兼容但编码兼容时，复制为 MP4 缓存后播放；画质不变。", &d.form.remux)
		switchRow(c, "缩略图", "用 ffmpeg 抽取 1 秒画面（失败回退首帧）；缺失工具时使用渐变封面。", &d.form.thumbnails)
		formField(c, "缓存上限 (GB)", "5–50 GB，超出后按 LRU 清理最久未播放的缓存。", func() {
			numberInput(c, &d.form.cacheGB, 5, 50).Width(190)
		})
	})
}

func (d *desktop) appearanceSettingsSection(c *ui.Context, snap runtimeSnapshot) {
	settingsSection(c, "日志与外观", func() {
		ui.Row(c).AlignItems(ui.Start).Gap(16).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				formField(c, "日志级别", "debug 会记录每次请求的 IP/状态码/耗时，不记录令牌或会话。", func() {
					selectControl(c, &d.form.logLevel, []string{"调试 (debug)", "信息 (info)", "警告 (warn)", "错误 (error)"})
				})
			})
			ui.Column(c).Grow(1).Children(func() {
				formField(c, "主题", "跟随系统，或固定深色/浅色。", func() {
					selectControl(c, &d.form.theme, []string{"跟随系统", "深色", "浅色"})
				})
			})
		})
		ui.Row(c).AlignItems(ui.Start).Gap(16).BorderWidth(1, 0, 0, 0).BorderColor(colLine).
			Padding(14, 0, 0, 0).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				ui.Text(c, "语言").FontSize(12).TextColor(colMuted).SingleLine()
				ui.Text(c, "简体中文").FontSize(13.5).TextColor(colInk).Margin(4, 0, 0, 0).SingleLine()
			})
			ui.Column(c).Grow(1).Children(func() {
				ui.Text(c, "数据目录").FontSize(12).TextColor(colMuted).SingleLine()
				ui.Text(c, snap.DataDir).Font("monospace").FontSize(12).TextColor(colInk).Margin(4, 0, 0, 0).
					SingleLine().Tooltip(snap.DataDir).Selectable()
			})
		})
	})
}

func switchRow(c *ui.Context, title, desc string, on *bool) {
	ui.Row(c).AlignItems(ui.Start).Gap(24).Padding(4, 0, 4, 0).Children(func() {
		ui.Column(c).Grow(1).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(500).TextColor(colInk).SingleLine()
			ui.Text(c, desc).FontSize(12.5).LineHeight(1.55).TextColor(colMuted).Margin(2, 0, 0, 0)
		})
		switchControl(c, on).Margin(2, 0, 0, 0)
	})
}
