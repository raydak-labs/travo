package updateapply

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// install.sh writes every packaging/files entry into the manifest; an update must accept it.
func TestInstallerFilesMatchPackaging(t *testing.T) {
	var packaged []string
	err := fs.WalkDir(os.DirFS("../../packaging/files"), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			packaged = append(packaged, "/"+name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(slices.Values(installerFiles))
	if !slices.Equal(packaged, want) {
		t.Fatalf("packaging/files %v, installerFiles %v", packaged, want)
	}
}

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files, err := tree(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(b)
	}
	return out
}

var oldUI = map[string]string{"index.html": "old", "index-AbCd1234.js": "flat"}

var kitUI = map[string]string{
	"index.html":                          "new",
	"csp.json":                            "{}",
	"app/version.json":                    "{}",
	"app/immutable/chunks/-NZQC4Ay.js":    "chunk",
	"app/immutable/chunks/-NZQC4Ay.js.gz": "gz",
	"app/immutable/nodes/0.CWE2rGxL.js":   "node",
}

func TestTreeListsNestedFiles(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, kitUI)
	got, err := tree(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(maps.Keys(kitUI))
	if !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}
	if d := dirs(got); !slices.Equal(d, []string{"app", "app/immutable", "app/immutable/chunks", "app/immutable/nodes"}) {
		t.Fatalf("dirs %v", d)
	}
}

func TestTreeRefusesUnexpectedEntries(t *testing.T) {
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"secret.js": "x"})
	for name, setup := range map[string]func(dir string) error{
		"symlinked file": func(dir string) error {
			return os.Symlink(filepath.Join(outside, "secret.js"), filepath.Join(dir, "app", "x.js"))
		},
		"symlinked folder": func(dir string) error {
			return os.Symlink(outside, filepath.Join(dir, "app", "immutable", "assets"))
		},
		"hidden file": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "app", ".env"), nil, 0o644)
		},
		"hidden folder": func(dir string) error {
			return os.MkdirAll(filepath.Join(dir, "app", ".git"), 0o755)
		},
		"double dot": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "a..b.js"), nil, 0o644)
		},
		"line break": func(dir string) error {
			badName := "a\nb.js"
			return os.WriteFile(filepath.Join(dir, "app", badName), nil, 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, kitUI)
			if err := setup(dir); err != nil {
				t.Fatal(err)
			}
			if _, err := tree(dir); err == nil {
				t.Fatal("accepted")
			}
			if err := copyTree(dir, filepath.Join(t.TempDir(), "copy")); err == nil {
				t.Fatal("copied")
			}
		})
	}
}

func TestCopyTreeAndBytesNested(t *testing.T) {
	src := t.TempDir()
	writeTree(t, src, kitUI)
	dst := filepath.Join(t.TempDir(), "ui")
	if err := copyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, dst); !maps.Equal(got, kitUI) {
		t.Fatalf("copy %v", got)
	}
	if err := copyTree(src, dst); err == nil {
		t.Fatal("copy over an existing tree")
	}
	var content uint64
	for _, body := range kitUI {
		content += uint64(len(body)) + 4096
	}
	// root, app, app/immutable, chunks, nodes
	if got, err := treeBytes(src); err != nil || got != content+5*4096 {
		t.Fatalf("treeBytes %d %v, want %d", got, err, content+5*4096)
	}
}

func testLayout(t *testing.T, ui map[string]string) layout {
	t.Helper()
	base := t.TempDir()
	l := layout{
		root:     filepath.Join(base, "etc", "travo", "update-operation"),
		binary:   filepath.Join(base, "usr", "bin", "travo"),
		ui:       filepath.Join(base, "www", "travo"),
		manifest: filepath.Join(base, "etc", "travo", "manifest.txt"),
		lock:     filepath.Join(base, "lock"),
	}
	writeTree(t, l.ui, ui)
	writeTree(t, filepath.Dir(l.binary), map[string]string{"travo": "old binary"})
	files, err := tree(l.ui)
	if err != nil {
		t.Fatal(err)
	}
	manifest := append(append([]string{l.binary}, installerFiles...), uiPaths(l.ui, files)...)
	writeTree(t, filepath.Dir(l.manifest), map[string]string{"manifest.txt": strings.Join(manifest, "\n") + "\n"})
	return l
}

func payload(t *testing.T, ui map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, filepath.Join(dir, "root", "www", "travo"), ui)
	writeTree(t, filepath.Join(dir, "root", "usr", "bin"), map[string]string{"travo": "new binary"})
	writeTree(t, dir, map[string]string{"recovery": "recovery"})
	return dir, filepath.Join(dir, "recovery")
}

// From a flat UI (0.15.x) to SvelteKit's nested tree and back: install, roll back, promote.
func TestNestedUIInstallAndRollback(t *testing.T) {
	l := testLayout(t, oldUI)
	dir, recovery := payload(t, kitUI)
	if err := l.prepare(dir, recovery); err != nil {
		t.Fatal(err)
	}
	if err := l.installAssets("next"); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, l.ui); !maps.Equal(got, kitUI) {
		t.Fatalf("installed %v", got)
	}
	manifest, err := os.ReadFile(l.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), l.ui+"/app/immutable/chunks/-NZQC4Ay.js\n") {
		t.Fatalf("manifest lacks the nested files:\n%s", manifest)
	}
	if err := l.installAssets("rollback"); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, l.ui); !maps.Equal(got, oldUI) {
		t.Fatalf("rolled back %v", got)
	}

	// Forward again, then the next update stages from the nested install.
	if err := l.installAssets("next"); err != nil {
		t.Fatal(err)
	}
	if err := l.promote(); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, l.path(".old", "ui")); !maps.Equal(got, oldUI) {
		t.Fatalf(".old ui %v", got)
	}
	next := maps.Clone(kitUI)
	delete(next, "app/immutable/nodes/0.CWE2rGxL.js")
	next["app/immutable/nodes/0.Zz9Yy8Xx.js"] = "node 2"
	dir, recovery = payload(t, next)
	if err := l.prepare(dir, recovery); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, l.path("rollback", "ui")); !maps.Equal(got, kitUI) {
		t.Fatalf("rollback copy %v", got)
	}
	if err := l.installAssets("next"); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, l.ui); !maps.Equal(got, next) {
		t.Fatalf("second install %v", got)
	}
}

func TestReplacementManifestRefusesStrayNestedFile(t *testing.T) {
	l := testLayout(t, kitUI)
	writeTree(t, l.ui, map[string]string{"app/immutable/chunks/stray.js": "left behind"})
	files, err := tree(l.ui)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.replacementManifest(files); err == nil {
		t.Fatal("accepted a UI file the manifest does not list")
	}
}

func TestCopyListedTreeRefusesSymlinkSwappedAfterListing(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, swap := range map[string]func(src string) error{
		"file swapped for outside symlink": func(src string) error {
			target := filepath.Join(src, "app", "immutable", "chunks", "-NZQC4Ay.js")
			if err := os.Remove(target); err != nil {
				return err
			}
			return os.Symlink(outside, target)
		},
		"file swapped for inside symlink": func(src string) error {
			target := filepath.Join(src, "app", "immutable", "chunks", "-NZQC4Ay.js")
			if err := os.Remove(target); err != nil {
				return err
			}
			return os.Symlink("../../../index.html", target)
		},
		"dir swapped for outside symlink": func(src string) error {
			outsideDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(outsideDir, "-NZQC4Ay.js"), []byte("evil"), 0o644); err != nil {
				return err
			}
			target := filepath.Join(src, "app", "immutable", "chunks")
			if err := os.RemoveAll(target); err != nil {
				return err
			}
			return os.Symlink(outsideDir, target)
		},
		"dir swapped for inside symlink": func(src string) error {
			target := filepath.Join(src, "app", "immutable", "chunks")
			if err := os.RemoveAll(target); err != nil {
				return err
			}
			return os.Symlink("nodes", target)
		},
	} {
		t.Run(name, func(t *testing.T) {
			src := t.TempDir()
			writeTree(t, src, kitUI)
			srcRoot, err := openDirRoot(src)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = srcRoot.Close() }()
			files, err := treeRoot(srcRoot)
			if err != nil {
				t.Fatal(err)
			}
			if err := swap(src); err != nil {
				t.Fatal(err)
			}
			if err := copyListedTree(srcRoot, files, filepath.Join(t.TempDir(), "dst")); err == nil {
				t.Fatal("copy accepted a symlink swapped in after listing")
			}
		})
	}
}

// The AXT1800 has about 55 MB free of 82 MB: an update that keeps extra copies of the old
// daemon there does not fit.
func TestPrepareSharesTheOldBinary(t *testing.T) {
	l := testLayout(t, oldUI)
	dir, _ := payload(t, kitUI)
	if err := l.prepare(dir, l.binary); err != nil {
		t.Fatal(err)
	}
	for _, copy := range []string{l.path("recovery"), l.path("rollback", "binary")} {
		if !sameFile(t, copy, l.binary) {
			t.Errorf("%s is a second copy of the old binary", copy)
		}
	}
}

func TestSpaceDemandLeavesTheOldBinaryOut(t *testing.T) {
	const size = 12 << 20
	l := testLayout(t, oldUI)
	dir, _ := payload(t, kitUI)
	for _, p := range []string{l.binary, filepath.Join(dir, "root", "usr", "bin", "travo")} {
		if err := os.Truncate(p, size); err != nil {
			t.Fatal(err)
		}
	}
	allocations, _, err := l.demand(dir)
	if err != nil {
		t.Fatal(err)
	}
	var total uint64
	for _, a := range allocations {
		total += a.bytes
	}
	if total < size || total >= 2*size {
		t.Fatalf("demand %d, want room for the new binary only", total)
	}
}

func TestBinarySwitchAndRollbackKeepBothVersions(t *testing.T) {
	l := testLayout(t, oldUI)
	dir, _ := payload(t, kitUI)
	if err := l.prepare(dir, l.binary); err != nil {
		t.Fatal(err)
	}
	// A rollback before the switch finds both names on one file, where rename does nothing.
	for _, step := range []struct{ slot, want string }{
		{"rollback", "old binary"}, {"next", "new binary"}, {"rollback", "old binary"},
	} {
		if err := l.installAssets(step.slot); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(l.binary); err != nil || string(got) != step.want {
			t.Fatalf("%s: binary %q %v", step.slot, got, err)
		}
		left, err := filepath.Glob(l.binary + "?*")
		if err != nil || len(left) != 0 {
			t.Fatalf("%s: left %v %v", step.slot, left, err)
		}
	}
	for slot, want := range map[string]string{"next": "new binary", "rollback": "old binary"} {
		if got, err := os.ReadFile(l.path(slot, "binary")); err != nil || string(got) != want {
			t.Fatalf("saved %s: %q %v", slot, got, err)
		}
	}
}

func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	ai, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	bi, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(ai, bi)
}
