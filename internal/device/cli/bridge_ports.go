package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/raydak-labs/travo/internal/device"
)

// fdbRecord is the size of the kernel's struct __fdb_entry (linux/if_bridge.h).
const fdbRecord = 16

// BridgePorts reads /sys/class/net/<bridge>/brforward. sysfs reads are in-memory and do
// not block, so no timeout tier applies.
func (d *Device) BridgePorts(ctx context.Context, bridge string) (map[string][]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if bridge == "" || bridge != filepath.Base(bridge) || strings.HasPrefix(bridge, ".") {
		return nil, fmt.Errorf("bridge %q: bad name", bridge)
	}
	dir := filepath.Join(cmp.Or(d.SysNet, SysClassNet), bridge)
	names, err := bridgePortNames(filepath.Join(dir, "brif"))
	if err != nil {
		return nil, err
	}
	raw, err := readFDB(filepath.Join(dir, "brforward"))
	if err != nil {
		return nil, err
	}
	return parseFDB(raw, names)
}

func bridgePortNames(brif string) (map[int]string, error) {
	entries, err := os.ReadDir(brif)
	if err != nil {
		return nil, err
	}
	names := make(map[int]string, len(entries))
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(brif, e.Name(), "port_no"))
		if err != nil {
			return nil, err
		}
		no, err := strconv.ParseInt(strings.TrimSpace(string(b)), 0, 32)
		if err != nil {
			return nil, fmt.Errorf("bridge port %s: %w", e.Name(), err)
		}
		names[int(no)] = e.Name()
	}
	return names, nil
}

// readFDB: the kernel answers whole records only, and nothing at all to a buffer smaller
// than one, so os.ReadFile's growing buffer could end the table early.
func readFDB(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []byte
	buf := make([]byte, 256*fdbRecord)
	for {
		n, err := f.Read(buf)
		out = append(out, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func parseFDB(raw []byte, names map[int]string) (map[string][]string, error) {
	if len(raw)%fdbRecord != 0 {
		return nil, fmt.Errorf("bridge forwarding table: %d bytes is no whole number of records", len(raw))
	}
	ports := map[string][]string{}
	for ; len(raw) > 0; raw = raw[fdbRecord:] {
		if local := raw[7] != 0; local {
			continue
		}
		no := int(raw[6]) | int(raw[12])<<8
		name, ok := names[no]
		if !ok {
			return nil, fmt.Errorf("bridge forwarding table: unknown port %d", no)
		}
		mac := net.HardwareAddr(raw[:6]).String()
		ports[mac] = append(ports[mac], name)
	}
	return ports, nil
}

var _ device.BridgePortReader = (*Device)(nil)
