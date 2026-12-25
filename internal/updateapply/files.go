package updateapply

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/raydak-labs/travo/internal/atomicfile"
	"golang.org/x/sys/unix"
)

const freeFloor = 20 << 20

// ErrNoSpace: the update does not fit beside the free-space floor.
var ErrNoSpace = errors.New("insufficient update space")

// Owned by install.sh (docs/adr/0007): listed in the manifest, never replaced by an update.
var installerFiles = []string{
	"/etc/hotplug.d/button/50-travo", "/etc/init.d/travo",
	"/etc/uci-defaults/90-travo", "/lib/upgrade/keep.d/travo",
}

type layout struct {
	root, binary, ui, manifest, lock string
}

func realLayout() layout {
	return layout{"/etc/travo/update-operation", "/usr/bin/travo", "/www/travo", "/etc/travo/manifest.txt", "/var/lock/travo-update.lock"}
}

func (l layout) path(parts ...string) string {
	return filepath.Join(append([]string{l.root}, parts...)...)
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return f.Sync()
}

func syncRootDir(root *os.Root, name string) error {
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return f.Sync()
}

func regular(path string) (os.FileInfo, error) {
	f, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !f.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular file: %s", path)
	}
	return f, nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	srcRoot, err := os.OpenRoot(filepath.Dir(src))
	if err != nil {
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	dstRoot, err := os.OpenRoot(filepath.Dir(dst))
	if err != nil {
		return err
	}
	defer func() { _ = dstRoot.Close() }()
	return copyRootFile(srcRoot, filepath.Base(src), dstRoot, filepath.Base(dst), mode)
}

// openRegularNoFollow walks rel under root without following any symlink (os.Root alone
// follows symlinks whose target stays inside the root) and verifies the opened descriptor
// is a regular file.
func openRegularNoFollow(root *os.Root, rel string) (*os.File, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	parts := strings.Split(rel, "/")
	for _, part := range parts[:len(parts)-1] {
		fd, err := unix.Openat(int(dir.Fd()), part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		_ = dir.Close()
		if err != nil {
			return nil, err
		}
		dir = os.NewFile(uintptr(fd), part)
	}
	base := parts[len(parts)-1]
	fd, err := unix.Openat(int(dir.Fd()), base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	_ = dir.Close()
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), rel)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		_ = f.Close()
		return nil, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		_ = f.Close()
		return nil, fmt.Errorf("expected regular file: %s", rel)
	}
	return f, nil
}

func copyRootFile(srcRoot *os.Root, srcName string, dstRoot *os.Root, dstName string, mode os.FileMode) error {
	in, err := openRegularNoFollow(srcRoot, srcName)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := dstRoot.OpenFile(dstName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}

func uiPaths(prefix string, files []string) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, prefix+"/"+f)
	}
	return out
}

func (l layout) replacementManifest(next []string) ([]byte, error) {
	current, err := tree(l.ui)
	if err != nil {
		return nil, err
	}
	if _, err = regular(l.manifest); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(l.manifest)
	if err != nil {
		return nil, err
	}
	allowed := append([]string{l.binary}, installerFiles...)
	expected := append(slices.Clone(allowed), uiPaths(l.ui, current)...)
	entries := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	slices.Sort(entries)
	slices.Sort(expected)
	if !slices.Equal(entries, expected) {
		return nil, errors.New("installed manifest does not match owned files")
	}
	result := slices.Concat(allowed, uiPaths(l.ui, next))
	slices.Sort(result)
	return []byte(strings.Join(result, "\n") + "\n"), nil
}

type allocation struct {
	path  string
	bytes uint64
}

func fileBytes(path string) (uint64, error) {
	st, err := regular(path)
	if err != nil {
		return 0, err
	}
	// Charge one extra block per file to cover filesystem allocation rounding.
	return uint64(st.Size()) + 4096, nil
}

func space(allocations []allocation) error {
	type volume struct{ free, needed uint64 }
	volumes := map[uint64]volume{}
	for _, a := range allocations {
		path := a.path
		var st unix.Stat_t
		err := unix.Stat(path, &st)
		for errors.Is(err, unix.ENOENT) && path != filepath.Dir(path) {
			path = filepath.Dir(path)
			err = unix.Stat(path, &st)
		}
		if err != nil {
			return err
		}
		var fs unix.Statfs_t
		if err := unix.Statfs(path, &fs); err != nil {
			return err
		}
		dev := uint64(st.Dev)
		v := volumes[dev]
		v.free = uint64(fs.Bavail) * uint64(fs.Bsize)
		v.needed += a.bytes
		volumes[dev] = v
	}
	for _, v := range volumes {
		if v.free < freeFloor || v.free-freeFloor < v.needed {
			return fmt.Errorf("%w: need %d KiB beside %d KiB reserve, %d KiB free", ErrNoSpace, v.needed>>10, uint64(freeFloor)>>10, v.free>>10)
		}
	}
	return nil
}

// demand is the flash an update writes, per directory, and the manifest it installs. The old
// binary costs nothing: rollback and recovery link to it, and the new one is renamed over it.
func (l layout) demand(payload string) ([]allocation, []byte, error) {
	incomingUI := filepath.Join(payload, "root", "www", "travo")
	next, err := tree(incomingUI)
	if err != nil {
		return nil, nil, err
	}
	manifest, err := l.replacementManifest(next)
	if err != nil {
		return nil, nil, err
	}
	oldUI, err := treeBytes(l.ui)
	if err != nil {
		return nil, nil, err
	}
	newBin, err := fileBytes(filepath.Join(payload, "root", "usr", "bin", "travo"))
	if err != nil {
		return nil, nil, err
	}
	newUI, err := treeBytes(incomingUI)
	if err != nil {
		return nil, nil, err
	}
	oldManifest, err := fileBytes(l.manifest)
	if err != nil {
		return nil, nil, err
	}
	return []allocation{
		{l.root, oldUI + oldManifest + newBin + newUI + uint64(len(manifest)) + 65536},
		{filepath.Dir(l.ui), max(oldUI, newUI)},
		{filepath.Dir(l.manifest), max(oldManifest, uint64(len(manifest))+4096)},
	}, manifest, nil
}

func (l layout) prepare(payload, recovery string) error {
	incomingBin := filepath.Join(payload, "root", "usr", "bin", "travo")
	incomingUI := filepath.Join(payload, "root", "www", "travo")
	allocations, manifest, err := l.demand(payload)
	if err != nil {
		return err
	}
	if err := space(allocations); err != nil {
		return err
	}
	if err := os.MkdirAll(l.root, 0700); err != nil {
		return err
	}
	if err := syncDir(filepath.Dir(l.root)); err != nil {
		return err
	}
	if err := l.cleanScratch(); err != nil {
		return err
	}
	if err := os.Mkdir(l.path("next"), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(l.path("rollback"), 0700); err != nil {
		return err
	}
	if err := linkFile(recovery, l.path("recovery")); err != nil {
		return err
	}
	if err := copyFile(incomingBin, l.path("next", "binary"), 0755); err != nil {
		return err
	}
	if err := copyTree(incomingUI, l.path("next", "ui")); err != nil {
		return err
	}
	if err := atomicfile.Write(l.path("next", "manifest"), manifest, 0600); err != nil {
		return err
	}
	return l.saveRollback()
}

func (l layout) saveRollback() error {
	if err := linkFile(l.binary, l.path("rollback", "binary")); err != nil {
		return err
	}
	if err := copyTree(l.ui, l.path("rollback", "ui")); err != nil {
		return err
	}
	if err := copyFile(l.manifest, l.path("rollback", "manifest"), 0600); err != nil {
		return err
	}
	if err := syncDir(l.path("rollback")); err != nil {
		return err
	}
	return syncDir(l.root)
}

func (l layout) cleanScratch() error {
	for _, name := range []string{"next", "rollback", "recovery"} {
		if err := os.RemoveAll(l.path(name)); err != nil {
			return err
		}
	}
	return syncDir(l.root)
}

func installFile(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return atomicfile.Write(dst, data, mode)
}

// linkFile atomically makes dst the same file as src, without a second copy of its data.
// Nothing may write either name in place; install.sh waits for the guard to be released.
func linkFile(src, dst string) error {
	from, err := regular(src)
	if err != nil {
		return err
	}
	// rename does nothing when both names are one file, and would leave the temp name.
	if to, err := os.Lstat(dst); err == nil && os.SameFile(from, to) {
		return nil
	}
	tmp := dst + ".update-next"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Link(src, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return syncDir(filepath.Dir(dst))
}

func (l layout) installAssets(slot string) error {
	if err := linkFile(l.path(slot, "binary"), l.binary); err != nil {
		return err
	}
	// The service is stopped. The durable journal covers the interval without a UI tree.
	tmp := l.ui + ".update-next"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := copyTree(l.path(slot, "ui"), tmp); err != nil {
		return err
	}
	if err := os.RemoveAll(l.ui); err != nil {
		return err
	}
	if err := os.Rename(tmp, l.ui); err != nil {
		return err
	}
	if err := syncDir(filepath.Dir(l.ui)); err != nil {
		return err
	}
	return installFile(l.path(slot, "manifest"), l.manifest, 0600)
}

func (l layout) promote() error {
	if _, err := os.Lstat(l.path("rollback")); err == nil {
		if _, err := os.Lstat(l.path(".old")); err == nil {
			if err := os.Rename(l.path(".old"), l.path(".old-retired")); err != nil {
				return err
			}
			if err := syncDir(l.root); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(l.path("rollback"), l.path(".old")); err != nil {
			return err
		}
		if err := syncDir(l.root); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := regular(l.path(".old", "binary")); err != nil {
		return err
	}
	if _, err := tree(l.path(".old", "ui")); err != nil {
		return err
	}
	if _, err := regular(l.path(".old", "manifest")); err != nil {
		return err
	}
	if err := os.RemoveAll(l.path(".old-retired")); err != nil {
		return err
	}
	return syncDir(l.root)
}
