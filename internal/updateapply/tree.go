package updateapply

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

func openDirRoot(dir string) (*os.Root, error) {
	st, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("expected directory: %s", dir)
	}
	return os.OpenRoot(dir)
}

// tree lists the regular files under dir as slash-separated relative names, sorted. The UI is
// a tree of plain directories and regular files (SvelteKit's app/immutable/..., docs/adr/0042):
// a symlink, special file, or name with a leading dot, ".." (install.sh never removes such a
// path) or a line break is refused.
func tree(dir string) ([]string, error) {
	root, err := openDirRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return treeRoot(root)
}

func treeRoot(root *os.Root) ([]string, error) {
	var files []string
	err := fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || rel == "." {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") || strings.Contains(d.Name(), "..") || strings.ContainsAny(d.Name(), "\r\n") {
			return fmt.Errorf("unexpected UI file: %s", rel)
		}
		switch {
		case d.IsDir():
			return nil
		case d.Type().IsRegular():
			files = append(files, rel)
			return nil
		}
		return fmt.Errorf("unexpected UI file: %s", rel)
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	return files, nil
}

// dirs lists the directories that hold files, parents before children, without the root.
func dirs(files []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		for d := path.Dir(f); d != "." && !seen[d]; d = path.Dir(d) {
			seen[d] = true
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), strings.Compare(a, b))
	})
	return out
}

func copyTree(src, dst string) error {
	srcRoot, err := openDirRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	files, err := treeRoot(srcRoot)
	if err != nil {
		return err
	}
	return copyListedTree(srcRoot, files, dst)
}

func copyListedTree(srcRoot *os.Root, files []string, dst string) error {
	if err := os.Mkdir(dst, 0755); err != nil {
		return err
	}
	dstRoot, err := openDirRoot(dst)
	if err != nil {
		return err
	}
	defer func() { _ = dstRoot.Close() }()
	subdirs := dirs(files)
	for _, d := range subdirs {
		if err := dstRoot.Mkdir(d, 0755); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err := copyRootFile(srcRoot, f, dstRoot, f, 0644); err != nil {
			return err
		}
	}
	for _, d := range slices.Backward(subdirs) {
		if err := syncRootDir(dstRoot, d); err != nil {
			return err
		}
	}
	return syncRootDir(dstRoot, ".")
}

func treeBytes(dir string) (uint64, error) {
	root, err := openDirRoot(dir)
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()
	files, err := treeRoot(root)
	if err != nil {
		return 0, err
	}
	// One block per directory, the root included.
	total := uint64(4096) * uint64(1+len(dirs(files)))
	for _, f := range files {
		st, err := root.Lstat(f)
		if err != nil {
			return 0, err
		}
		if !st.Mode().IsRegular() {
			return 0, fmt.Errorf("expected regular file: %s", f)
		}
		total += uint64(st.Size()) + 4096
	}
	return total, nil
}
