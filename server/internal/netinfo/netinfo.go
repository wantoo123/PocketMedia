// Package netinfo lists the private IPv4 addresses PocketMedia can serve on
// and classifies their adapters for the desktop picker.
package netinfo

import (
	"fmt"
	"net"
	"sort"
	"strings"
)

// Addr is one selectable IPv4 address.
type Addr struct {
	IP        string
	Interface string
	Kind      string
	Label     string
	Loopback  bool
	LinkLocal bool
}

var privateNets = mustCIDRs(
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"127.0.0.0/8",
	"169.254.0.0/16",
)

func mustCIDRs(cidrs ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, s := range cidrs {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}

// IsPrivateIPv4 reports whether ip is in the V1 allowlist: 10/8, 172.16/12,
// 192.168/16, 127/8 or 169.254/16. CGNAT 100.64/10 is deliberately excluded.
func IsPrivateIPv4(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	for _, n := range privateNets {
		if n.Contains(ip4) {
			return true
		}
	}
	return false
}

// List returns private IPv4 addresses, LAN addresses first and loopback last.
func List() []Addr {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []Addr{loopbackAddr()}
	}
	type candidate struct {
		addr  Addr
		score int
		order int
	}
	var candidates []candidate
	order := 0
	seenLabels := map[string]int{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		kind, score := classify(iface.Name, iface.Flags&net.FlagLoopback != 0)
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			default:
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil || !IsPrivateIPv4(ip4) {
				continue
			}
			isLoop := ip4.IsLoopback()
			linkLocal := ip4[0] == 169 && ip4[1] == 254
			label := ""
			if isLoop {
				label = ip4.String() + " · 本机（仅本机测试）"
			} else {
				label = ip4.String() + " · " + kind
				if iface.Name != "" && !nameRepeatsKind(kind, iface.Name) {
					label += " (" + iface.Name + ")"
				}
			}
			if n := seenLabels[label]; n > 0 {
				seenLabels[label] = n + 1
				label = fmt.Sprintf("%s #%d", label, n+1)
			} else {
				seenLabels[label] = 1
			}
			sc := score
			if linkLocal {
				sc = 40
			}
			if isLoop {
				sc = 100
			}
			candidates = append(candidates, candidate{
				addr: Addr{
					IP:        ip4.String(),
					Interface: iface.Name,
					Kind:      kind,
					Label:     label,
					Loopback:  isLoop,
					LinkLocal: linkLocal,
				},
				score: sc,
				order: order,
			})
			order++
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score < candidates[j].score
		}
		return candidates[i].order < candidates[j].order
	})
	out := make([]Addr, 0, len(candidates)+1)
	haveLoopback := false
	for _, c := range candidates {
		haveLoopback = haveLoopback || c.addr.Loopback
		out = append(out, c.addr)
	}
	if !haveLoopback {
		out = append(out, loopbackAddr())
	}
	return out
}

func nameRepeatsKind(kind, name string) bool {
	k := strings.ToLower(strings.TrimSpace(kind))
	n := strings.ToLower(strings.TrimSpace(name))
	return k != "" && (n == k || strings.Contains(n, k))
}

func loopbackAddr() Addr {
	return Addr{
		IP:        "127.0.0.1",
		Interface: "Loopback",
		Kind:      "本机",
		Label:     "127.0.0.1 · 本机（仅本机测试）",
		Loopback:  true,
	}
}

func classify(name string, loopback bool) (string, int) {
	lower := strings.ToLower(name)
	if loopback {
		return "本机", 100
	}
	virtualWords := []string{
		"vethernet", "virtual", "vmware", "vbox", "virtualbox", "hyper-v",
		"wsl", "docker", "tailscale", "zerotier", "vpn", "tap", "tun",
		"npcap", "loopback", "bluetooth", "蓝牙",
	}
	for _, word := range virtualWords {
		if strings.Contains(lower, word) {
			return "虚拟网卡", 30
		}
	}
	wifiWords := []string{"wi-fi", "wifi", "wlan", "wireless", "无线"}
	for _, word := range wifiWords {
		if strings.Contains(lower, word) {
			return "Wi-Fi", 0
		}
	}
	ethWords := []string{"ethernet", "以太网", "本地连接", "lan"}
	for _, word := range ethWords {
		if strings.Contains(lower, word) {
			return "以太网", 10
		}
	}
	return "网络", 20
}
