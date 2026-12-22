package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCommittedContainsReadsTheConfigFile(t *testing.T) {
	d := &Device{ConfigDir: t.TempDir()}
	if found, err := d.CommittedContains(t.Context(), "mwan3", "abc"); err != nil || found {
		t.Fatalf("missing config = %v, %v", found, err)
	}
	if err := os.WriteFile(filepath.Join(d.ConfigDir, "mwan3"), []byte("config policy 'p'\n\toption travo_apply 'abc'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for token, want := range map[string]bool{"abc": true, "xyz": false} {
		if found, err := d.CommittedContains(t.Context(), "mwan3", token); err != nil || found != want {
			t.Fatalf("%s = %v, %v", token, found, err)
		}
	}
}
