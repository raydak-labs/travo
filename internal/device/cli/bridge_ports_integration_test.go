//go:build integration

package cli

import (
	"net"
	"os/exec"
	"slices"
	"testing"
	"time"
)

// Real kernel bridge (needs NET_ADMIN): a station behind a port is reported on that port.
func TestRealBridgePorts(t *testing.T) {
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	run("brctl", "addbr", "br-fdb")
	t.Cleanup(func() { _ = exec.Command("ip", "link", "del", "br-fdb").Run() })
	before := linkNames(t)
	run("ip", "link", "add", "fdb0", "type", "veth")
	t.Cleanup(func() { _ = exec.Command("ip", "link", "del", "fdb0").Run() })
	peer := ""
	for _, name := range linkNames(t) { // BusyBox ip lets the kernel name the peer
		if name != "fdb0" && !slices.Contains(before, name) {
			peer = name
		}
	}
	run("brctl", "addif", "br-fdb", "fdb0")
	for _, link := range []string{"br-fdb", "fdb0", peer} {
		run("ip", "link", "set", link, "up")
	}
	run("ip", "addr", "add", "10.99.0.2/24", "dev", peer)
	station, err := net.InterfaceByName(peer)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string][]string
	for range 10 {
		_ = exec.Command("ping", "-c1", "-W1", "10.99.0.9").Run() // its ARP request is the traffic
		if got, err = New().BridgePorts(t.Context(), "br-fdb"); err != nil {
			t.Fatal(err)
		}
		if slices.Equal(got[station.HardwareAddr.String()], []string{"fdb0"}) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("station %s not on fdb0: %v", station.HardwareAddr, got)
}

func linkNames(t *testing.T) []string {
	t.Helper()
	links, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(links))
	for _, l := range links {
		names = append(names, l.Name)
	}
	return names
}
