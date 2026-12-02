package updateapply

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// tree lists the regular files under path as slash-separated relative names, sorted. The UI is
// a tree of plain directories and regular files (SvelteKit's app/immutable/..., docs/adr/0042):
// a symlink, special file, or name with a leading dot, ".." (install.sh never removes such a
// path) or a line break is refused.
func tree(path string) ([]string, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("expected directory: %s", path)
	}
	var files []string
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == path {
			return err
		}
		rel, err := filepath.Rel(path, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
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
	files, err := tree(src)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		return err
	}
	subdirs := dirs(files)
	for _, d := range subdirs {
		if err := os.Mkdir(filepath.Join(dst, filepath.FromSlash(d)), 0755); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err := copyFile(filepath.Join(src, filepath.FromSlash(f)), filepath.Join(dst, filepath.FromSlash(f)), 0644); err != nil {
			return err
		}
	}
	for _, d := range slices.Backward(subdirs) {
		if err := syncDir(filepath.Join(dst, filepath.FromSlash(d))); err != nil {
			return err
		}
	}
	return syncDir(dst)
}

func treeBytes(path string) (uint64, error) {
	files, err := tree(path)
	if err != nil {
		return 0, err
	}
	// One block per directory, the root included.
	total := uint64(4096) * uint64(1+len(dirs(files)))
	for _, f := range files {
		bytes, err := fileBytes(filepath.Join(path, filepath.FromSlash(f)))
		if err != nil {
			return 0, err
		}
		total += bytes
	}
	return total, nil
}
