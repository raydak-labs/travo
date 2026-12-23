package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const fdbCapture = "../../../testdata/container/openwrt-25.12.6/bridge-fdb/"

// sysfsBridge rebuilds /sys/class/net/br-fdb from the verbatim container capture.
func sysfsBridge(t *testing.T, table []byte) *Device {
	t.Helper()
	portNo, err := os.ReadFile(fdbCapture + "port_no-fdb0.txt")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	port := filepath.Join(root, "br-fdb", "brif", "fdb0")
	if err := os.MkdirAll(port, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string][]byte{
		filepath.Join(port, "port_no"):             portNo,
		filepath.Join(root, "br-fdb", "brforward"): table,
	} {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return &Device{SysNet: root}
}

func TestBridgePortsFromCapture(t *testing.T) {
	table, err := os.ReadFile(fdbCapture + "brforward.bin")
	if err != nil {
		t.Fatal(err)
	}
	got, err := sysfsBridge(t, table).BridgePorts(t.Context(), "br-fdb")
	// The second record is the port's own (local) address.
	if want := map[string][]string{"06:65:cd:97:d2:55": {"fdb0"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
}

func TestBridgePortsUnusableInputIsAnError(t *testing.T) {
	table, err := os.ReadFile(fdbCapture + "brforward.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sysfsBridge(t, table[:20]).BridgePorts(t.Context(), "br-fdb"); err == nil {
		t.Error("torn table accepted")
	}
	if _, err := parseFDB(table, map[int]string{2: "lan2"}); err == nil {
		t.Error("record of an unknown port accepted")
	}
	d := sysfsBridge(t, table)
	for _, name := range []string{"", ".", "..", "../br-fdb", "lan1"} {
		if _, err := d.BridgePorts(t.Context(), name); err == nil {
			t.Errorf("%q: want an error", name)
		}
	}
}
