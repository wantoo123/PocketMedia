package main

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"pocketmedia/internal/netinfo"
)

func (d *desktop) overview(c *ui.Context, snap runtimeSnapshot) {
	ui.Row(c).Grow(1).AlignItems(ui.Start).Gap(28).Padding(24, 28, 24, 28).Children(func() {
		d.ticket(c, snap)
		ui.Column(c).Grow(1).AlignSelf(ui.Stretch).Children(func() {
			if snap.CfgLoad.Recovered || snap.LibraryErr != "" {
				ui.Column(c).Gap(6).Margin(0, 0, 12, 0).Children(func() {
					if snap.CfgLoad.Recovered {
						ui.Text(c, "配置文件损坏，已备份到 "+snap.CfgLoad.BackupPath+" 并恢复默认值。").
							FontSize(12).TextColor(colWarn).Selectable()
					}
					if snap.LibraryErr != "" {
						ui.Text(c, snap.LibraryErr+"。当前列表为空，修正“视频库目录”后重启程序。").
							FontSize(12).TextColor(colDanger).Selectable()
					}
				})
			}

			title := "手机已可扫码观看"
			switch {
			case !snap.Running && snap.Starting:
				title = "正在启动服务"
			case !snap.Running && snap.ServerErr != "":
				title = "服务启动失败"
			case !snap.Running:
				title = "网络服务未运行"
			}
			ui.Text(c, title).Font(displayFont).FontSize(34).FontWeight(500).LineHeight(1.2).
				LetterSpacing(-0.34).TextColor(colInk).SingleLine()
			ui.Text(c, "同一 Wi-Fi 下用手机相机扫左侧票根即可进入，无需输入地址；令牌随程序重启更新。").
				FontSize(13).LineHeight(1.6).TextColor(colMuted).Margin(8, 0, 0, 0)

			ui.Column(c).Grow(1).Margin(24, 0, 0, 0).Children(func() {
				ui.Row(c).Grow(1).AlignItems(ui.Start).GapX(40).Children(func() {
					d.serviceSection(c, snap)
					d.librarySection(c, snap)
				})
				ui.Row(c).Grow(1).AlignItems(ui.Start).GapX(40).Children(func() {
					d.toolsSection(c, snap)
					d.cacheSection(c, snap)
				})
			})
		})
	})
}

func (d *desktop) ticket(c *ui.Context, snap runtimeSnapshot) {
	port := snap.Port
	if port <= 0 {
		port = snap.Config.Server.Port
	}
	ui.Column(c).Width(336).Shrink(0).AlignSelf(ui.Start).Background(colPaper).Radius(4).
		Shadow(0, 18, 36, -22, colShadow).Children(func() {
		ui.Box(c).Height(8).FillWidth().Background(colRed).Radius(4, 4, 0, 0)

		ui.Column(c).Padding(20, 28, 0, 28).Children(func() {
			ui.Row(c).AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "手机入场券").FontSize(13).FontWeight(600).TextColor(colInk).SingleLine()
				ui.Text(c, fmt.Sprintf("No. %d", port)).Font("monospace").FontSize(12).
					TextColor(colMuted).FontFeatures("tnum").SingleLine()
			})
			ui.Row(c).Justify(ui.Center).Margin(20, 0, 0, 0).Children(func() {
				if d.qr != nil {
					ui.Image(c, d.qr).Size(248, 248)
				} else {
					ui.Box(c).Size(248, 248).Background(colGround).Radius(4).Center().Gap(4).Children(func() {
						ui.Text(c, "服务未启动").FontSize(13).TextColor(colMuted)
						ui.Text(c, "暂无二维码").FontSize(13).TextColor(colMuted)
					})
				}
			})
		})

		// Dashed tear line with two 22px punch-outs centered on the ticket
		// edges. The row spans the full ticket width so the half-outside
		// circles can be absolute children.
		tear := ui.Box(c).Height(1).FillWidth().Margin(20, 0, 20, 0).
			BorderWidth(1, 0, 0, 0).BorderColor(colLine).BorderStyle(ui.BorderDashed)
		tear.Children(func() {
			ui.Box(c).Absolute().Left(-11).Top(-11).Size(22, 22).Radius(11).Background(colGround)
			ui.Box(c).Absolute().Right(-11).Top(-11).Size(22, 22).Radius(11).Background(colGround)
		})

		ui.Column(c).Padding(0, 28, 24, 28).Children(func() {
			ui.Text(c, "访问地址").FontSize(11.5).TextColor(colMuted).SingleLine()
			addr := d.rt.accessURL(d.selectedIP)
			if addr != "" {
				ui.Text(c, addr).Font("monospace").FontSize(12).LineHeight(1.5).TextColor(colInk).
					Selectable().Margin(4, 0, 0, 0)
			} else {
				ui.Text(c, "—").Font("monospace").FontSize(12).LineHeight(1.5).TextColor(colMuted).
					Margin(4, 0, 0, 0)
			}
			ui.Text(c, "同一 Wi-Fi 下用手机相机扫码，无需输入地址；令牌在程序重启后更新。").
				FontSize(12).LineHeight(1.55).TextColor(colMuted).Margin(12, 0, 0, 0)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Margin(20, 0, 0, 0).Children(func() {
				actionButton(c, "复制访问链接", iconCopy, 36, 12, btnInk, !snap.Running, func() {
					url := d.rt.accessURL(d.selectedIP)
					if url == "" {
						c.Toast("服务尚未启动")
						return
					}
					c.WriteClipboard(url)
					c.Toast("访问链接已复制（含令牌）")
				}).Grow(1)
				actionButton(c, "重新生成令牌", nil, 36, 12, btnOutline, !snap.Running, func() {
					if _, err := d.rt.resetToken(); err != nil {
						c.Toast("重新生成令牌失败：" + err.Error())
						return
					}
					d.qrURL = ""
					d.ensureQR()
					c.Toast("令牌已更新，已连接的设备需要重新扫码")
				})
			})
		})
	})
}

func overviewSection(c *ui.Context, title string, aside func(), content func()) ui.Element {
	return ui.Column(c).Grow(1).BorderWidth(1, 0, 0, 0).BorderColor(colStrong).
		Padding(14, 0, 0, 0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(colMuted).Grow(1).SingleLine()
			if aside != nil {
				aside()
			}
		})
		ui.Column(c).Margin(12, 0, 0, 0).Children(content)
	})
}

func kvRow(c *ui.Context, label, value string, mono bool) ui.Element {
	return ui.Row(c).AlignItems(ui.Baseline).Gap(12).Padding(3, 0, 3, 0).MinHeight(28).Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(colMuted).Width(76).Shrink(0).SingleLine()
		val := ui.Text(c, value).FontSize(13.5).TextColor(colInk).Grow(1).Selectable()
		if mono {
			val = val.Font("monospace").FontSize(12).SingleLine().Tooltip(value)
		} else {
			val = val.FontFeatures("tnum")
		}
	})
}

func (d *desktop) serviceSection(c *ui.Context, snap runtimeSnapshot) {
	overviewSection(c, "服务", nil, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "访问网卡").FontSize(12.5).TextColor(colMuted).Width(76).Shrink(0).SingleLine()
			if len(d.addrs) > 0 {
				if selectControl(c, &d.selectedLabel, d.addrLabels()).Grow(1).Changed() {
					d.applyAddrSelection()
					c.Invalidate()
				}
			} else {
				ui.Text(c, "未找到私有 IPv4 地址").FontSize(13).TextColor(colWarn).Grow(1)
			}
		})
		if a := d.selectedAddr(); a != nil {
			var warning string
			switch {
			case a.Loopback:
				warning = "当前为本机地址，只有这台电脑能访问；手机需要选择 Wi-Fi/以太网地址。"
			case a.Kind == "虚拟网卡":
				warning = "当前为虚拟网卡，手机可能无法访问；建议选择 Wi-Fi 或以太网。"
			case a.LinkLocal:
				warning = "当前为链路本地地址，通常表示尚未连接 Wi-Fi/路由器。"
			}
			if warning != "" {
				ui.Text(c, warning).FontSize(12).LineHeight(1.55).TextColor(colWarn).Margin(8, 0, 0, 0)
			}
		}
		if snap.Running {
			ui.Column(c).Margin(8, 0, 0, 0).Children(func() {
				kvRow(c, "监听端口", fmt.Sprintf("%d", snap.Port), false)
				kvRow(c, "并发播放", fmt.Sprintf("最多 %d 路，超出返回 503", snap.Config.Server.MaxConcurrentStreams), false)
				kvRow(c, "会话", fmt.Sprintf("%d 小时滑动过期", snap.Config.Access.SessionHours), false)
			})
		} else {
			ui.Column(c).Margin(8, 0, 0, 0).Children(func() {
				switch {
				case snap.ServerErr != "":
					ui.Text(c, "启动失败："+snap.ServerErr).FontSize(13).TextColor(colDanger).Selectable()
				case snap.Starting:
					ui.Text(c, "正在启动网络服务…").FontSize(13).TextColor(colMuted)
				default:
					ui.Text(c, "网络服务未运行").FontSize(13).TextColor(colMuted)
				}
			})
		}
		if !snap.Running {
			ui.Row(c).Margin(12, 0, 0, 0).Children(func() {
				actionButton(c, "重试启动", nil, 32, 12, btnOutline, d.startingServe.Load(), func() {
					if d.startingServe.CompareAndSwap(false, true) {
						c.Toast("正在重试启动网络服务…")
						go func() {
							defer d.startingServe.Store(false)
							d.rt.startServer()
						}()
					}
				})
			})
		}
	})
}

func (d *desktop) selectedAddr() *netinfo.Addr {
	for i := range d.addrs {
		if d.addrs[i].IP == d.selectedIP {
			return &d.addrs[i]
		}
	}
	return nil
}

func (d *desktop) librarySection(c *ui.Context, snap runtimeSnapshot) {
	overviewSection(c, "视频库", nil, func() {
		kvRow(c, "目录", snap.LibraryDir, true)
		if snap.Scanning {
			ui.Column(c).Margin(6, 0, 0, 0).Children(func() {
				ui.Progress(c, -1).Height(6).Background(colInk10).TextColor(colRed)
				ui.Text(c, fmt.Sprintf("正在扫描… 已发现 %d 个视频", snap.ScanFound)).
					FontSize(12).TextColor(colMuted).Margin(6, 0, 0, 0)
			})
		} else {
			kvRow(c, "视频", fmt.Sprintf("%d 个 · %s", snap.Count, formatBytes(snap.TotalBytes)), false)
			kvRow(c, "最近扫描", formatTime(snap.ScannedAt), false)
		}
		if snap.ScanErr != "" {
			ui.Text(c, "扫描失败："+snap.ScanErr).FontSize(12).TextColor(colDanger).
				Selectable().Margin(4, 0, 0, 0)
		}
		if filepath.IsAbs(snap.Config.Library.Dir) {
			ui.Text(c, "视频库为绝对路径，不随程序目录一起移动。").FontSize(12).
				TextColor(colWarn).Margin(4, 0, 0, 0)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Margin(14, 0, 0, 0).Children(func() {
			actionButton(c, "重新扫描", iconRefresh, 32, 12, btnOutline, snap.Scanning, d.rt.StartScan)
			actionButton(c, "打开视频文件夹", iconFolder, 32, 10, btnText, false, func() {
				go func() {
					if err := mygo.Shell.OpenPath(snap.LibraryDir); err != nil {
						d.rt.logger.Warn("open video folder failed", "error", err)
					}
				}()
			})
		})
	})
}

func (d *desktop) toolsSection(c *ui.Context, snap runtimeSnapshot) {
	overviewSection(c, "媒体工具", func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			if d.redetecting.Load() {
				ui.Spinner(c).Size(14, 14).TextColor(colMuted)
				ui.Text(c, "检测中…").FontSize(12).TextColor(colMuted).SingleLine()
			}
			subtleTextButton(c, "重新检测", 12.5, d.redetecting.Load(), func() {
				if d.redetecting.CompareAndSwap(false, true) {
					go func() {
						defer d.redetecting.Store(false)
						d.rt.redetectTools()
						d.rt.changedSignal()
					}()
				}
			})
		})
	}, func() {
		ui.Column(c).Gap(6).Children(func() {
			toolRow(c, "ffmpeg", snap.Tools.FFmpeg, snap.Tools.FFmpegVersion)
			toolRow(c, "ffprobe", snap.Tools.FFprobe, snap.Tools.FFprobeVersion)
		})
		ui.Text(c, "缺少工具时仍可播放 MP4/WebM，MKV/TS 与缩略图不可用。").
			FontSize(12).LineHeight(1.55).TextColor(colMuted).Margin(8, 0, 0, 0)
	})
}

func toolRow(c *ui.Context, name string, ok bool, version string) {
	ui.Row(c).Height(28).AlignItems(ui.Center).Gap(10).Children(func() {
		color := colDanger
		if ok {
			color = colOk
		}
		ui.Box(c).Size(6, 6).Radius(3).Background(color).Shrink(0)
		ui.Text(c, name).FontSize(13).FontWeight(500).TextColor(colInk).Width(58).Shrink(0).SingleLine()
		if ok {
			if version == "" {
				version = "已就绪"
			}
			ui.Text(c, version).Font("monospace").FontSize(12).TextColor(colMuted).Grow(1).
				SingleLine().Tooltip(version)
		} else {
			ui.Text(c, "缺失").FontSize(12).TextColor(colDanger).Grow(1).SingleLine()
		}
	})
}

func (d *desktop) cacheSection(c *ui.Context, snap runtimeSnapshot) {
	overviewSection(c, "缓存", nil, func() {
		frac := float64(0)
		if snap.CacheLimit > 0 {
			frac = float64(snap.CacheUsed) / float64(snap.CacheLimit)
		}
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		ui.Row(c).AlignItems(ui.Baseline).Gap(6).Children(func() {
			ui.Text(c, formatBytes(snap.CacheUsed)).Font(displayFont).FontSize(28).FontWeight(500).
				LineHeight(1).TextColor(colInk).FontFeatures("tnum")
			ui.Text(c, "/ "+formatBytes(snap.CacheLimit)).FontSize(13).TextColor(colMuted).
				FontFeatures("tnum")
		})
		ratio := float32(frac)
		ui.Box(c).Height(6).FillWidth().Background(colInk10).Radius(3).Margin(12, 0, 0, 0).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if ratio > 0 {
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * ratio, H: r.H}, colRed, 3)
				}
			})
		if frac >= 0.9 {
			ui.Text(c, "缓存接近上限，将按 LRU 清理最久未播放的缓存；正在播放的文件不会被删除。").
				FontSize(12).LineHeight(1.55).TextColor(colWarn).Margin(10, 0, 0, 0)
		} else {
			ui.Text(c, "缓存位于 data/cache，按 LRU 自动清理；正在播放的文件不会被删除。").
				FontSize(12).LineHeight(1.55).TextColor(colMuted).Margin(10, 0, 0, 0)
		}
	})
}
