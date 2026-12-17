package netinfo

import (
	"net"
	"testing"
)

func TestIsPrivateIPv4(t *testing.T) {
	private := []string{"10.0.0.1", "10.255.255.255", "172.16.0.1", "172.31.255.254", "192.168.1.10", "127.0.0.1", "169.254.1.2"}
	for _, s := range private {
		if !IsPrivateIPv4(net.ParseIP(s)) {
			t.Errorf("%s should be private", s)
		}
	}
	public := []string{"8.8.8.8", "1.1.1.1", "172.15.0.1", "172.32.0.1", "192.169.1.1", "100.64.0.1", "2001:db8::1"}
	for _, s := range public {
		if IsPrivateIPv4(net.ParseIP(s)) {
			t.Errorf("%s should be rejected", s)
		}
	}
}

func TestListHasLoopback(t *testing.T) {
	list := List()
	if len(list) == 0 {
		t.Fatal("no addresses")
	}
	found := false
	for _, a := range list {
		if a.Loopback && a.IP == "127.0.0.1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("loopback missing from %+v", list)
	}
}
