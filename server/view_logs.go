package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type logEntry struct {
	time   string
	level  string
	msg    string
	fields string
	parsed bool
}

func (d *desktop) logsView(c *ui.Context) {
	c.After(2 * time.Second)
	lines := d.rt.logger.Recent(100)
	entries := make([]logEntry, len(lines))
	for i, line := range lines {
		entries[i] = parseLogLine(line)
	}
	ui.Column(c).Grow(1).Padding(24, 28, 24, 28).Children(func() {
		ui.Row(c).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				ui.Text(c, "日志").Font(displayFont).FontSize(34).FontWeight(500).LineHeight(1.2).
					LetterSpacing(-0.34).TextColor(colInk).SingleLine()
				ui.Text(c, "最近 100 行，按时间顺序排列，每 2 秒刷新。").
					FontSize(13).TextColor(colMuted).Margin(6, 0, 0, 0)
			})
			actionButton(c, "打开日志文件夹", iconFolder, 36, 14, btnOutline, false, func() {
				go func() {
					if err := mygo.Shell.OpenPath(d.rt.logger.Dir()); err != nil {
						d.rt.logger.Warn("open log folder failed", "error", err)
					}
				}()
			})
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Margin(16, 0, 0, 0).Children(func() {
			ui.Text(c, "日志文件").FontSize(12).TextColor(colMuted).Shrink(0).SingleLine()
			path := d.rt.logger.Path()
			ui.Text(c, path).Font("monospace").FontSize(12).TextColor(colMuted).Grow(1).
				SingleLine().Tooltip(path).Selectable()
		})

		ui.Column(c).Grow(1).Margin(16, 0, 0, 0).Background(colPaper).Border(1, colLine).Radius(4).Clip().
			Children(func() {
				ui.Row(c).Height(36).Shrink(0).AlignItems(ui.Center).PaddingX(20).
					BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
					ui.Text(c, "时间").FontSize(12).FontWeight(500).TextColor(colMuted).
						Width(120).Shrink(0).SingleLine()
					ui.Text(c, "级别").FontSize(12).FontWeight(500).TextColor(colMuted).
						Width(72).Shrink(0).SingleLine()
					ui.Text(c, "消息").FontSize(12).FontWeight(500).TextColor(colMuted).
						Grow(1).SingleLine()
				})

				ui.List(c, &d.logState, len(entries), func(i int) {
					entry := entries[i]
					row := ui.Row(c).AlignItems(ui.Start).MinHeight(38).Padding(10, 20).Selectable()
					if i < len(entries)-1 {
						row = row.BorderWidth(0, 0, 1, 0).BorderColor(colLineSoft)
					}
					row.Children(func() {
						ui.Text(c, entry.time).Font("monospace").FontSize(12).LineHeight(1.55).
							TextColor(colMuted).FontFeatures("tnum").Width(120).Shrink(0).SingleLine()

						ui.Box(c).Width(72).Shrink(0).Children(func() {
							if entry.parsed && entry.level != "" {
								level := entry.level
								pill := ui.Row(c).Width(44).Height(20).Radius(3).Shrink(0).
									Justify(ui.Center).AlignItems(ui.Center)
								fg := colMuted
								switch level {
								case "WARN":
									fg = colWarn
									pill.Background(colWarnBg)
								case "ERROR":
									fg = colDanger
									pill.Background(colDangerBg)
								default:
									pill.Background(colInk06)
								}
								pill.TextColor(fg).Children(func() {
									ui.Text(c, level).FontSize(11).FontWeight(600).TextColor(fg).SingleLine()
								})
							}
						})

						if entry.parsed {
							spans := []ui.Span{{Text: entry.msg, Color: colInk}}
							if entry.fields != "" {
								spans = append(spans, ui.Span{Text: " " + entry.fields, Color: colMuted})
							}
							ui.RichText(c, spans...).Font("monospace").FontSize(12).LineHeight(1.55).
								TextColor(colInk).Grow(1)
						} else {
							ui.Text(c, entry.msg).Font("monospace").FontSize(12).LineHeight(1.55).
								TextColor(colInk).Grow(1)
						}
					})
				}).Grow(1).Children(func() {
					if len(entries) == 0 {
						ui.Text(c, "暂无日志").FontSize(12).TextColor(colMuted).Padding(10, 20)
					}
				})
			})
	})
}

// parseLogLine splits one slog TextHandler line into the three table columns.
// Lines that do not start with time=, level= and msg= are kept verbatim in
// the message column.
func parseLogLine(line string) logEntry {
	rest := line
	vals := make(map[string]string, 3)
	for range 3 {
		key, val, next, ok := scanLogAttr(rest)
		if !ok {
			return logEntry{msg: line}
		}
		switch key {
		case "time", "level", "msg":
			if _, dup := vals[key]; dup {
				return logEntry{msg: line}
			}
			vals[key] = val
		default:
			return logEntry{msg: line}
		}
		rest = next
		if key == "msg" {
			break
		}
	}
	t, okTime := vals["time"]
	l, okLevel := vals["level"]
	msg, okMsg := vals["msg"]
	if !okTime || !okLevel || !okMsg {
		return logEntry{msg: line}
	}
	return logEntry{
		time:   formatLogTime(t),
		level:  strings.ToUpper(l),
		msg:    msg,
		fields: strings.TrimSpace(rest),
		parsed: true,
	}
}

func scanLogAttr(s string) (key, val, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", "", "", false
	}
	eq := strings.IndexByte(s, '=')
	if eq <= 0 {
		return "", "", "", false
	}
	key = s[:eq]
	if strings.ContainsAny(key, " \t\"") {
		return "", "", "", false
	}
	s = s[eq+1:]
	if strings.HasPrefix(s, `"`) {
		i := 1
		for i < len(s) {
			switch s[i] {
			case '\\':
				i += 2
			case '"':
				raw := s[:i+1]
				v, err := strconv.Unquote(raw)
				if err != nil {
					return "", "", "", false
				}
				return key, v, s[i+1:], true
			default:
				i++
			}
		}
		return "", "", "", false
	}
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return key, s[:i], s[i:], true
	}
	return key, s, "", true
}

func formatLogTime(v string) string {
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t.Format("15:04:05.000")
	}
	if i := strings.IndexByte(v, 'T'); i >= 0 {
		rest := v[i+1:]
		if len(rest) >= 12 {
			return rest[:12]
		}
		return rest
	}
	return v
}
