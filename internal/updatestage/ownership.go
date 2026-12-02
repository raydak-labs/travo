package updatestage

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func privateOwner(st unix.Stat_t, mode os.FileMode) bool {
	return int(st.Uid) == os.Geteuid() && os.FileMode(st.Mode)&os.ModePerm == mode
}

func lockRoot(root string) (*os.File, error) {
	if err := os.Mkdir(root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	var rootStat unix.Stat_t
	if err := unix.Lstat(root, &rootStat); err != nil || rootStat.Mode&unix.S_IFMT != unix.S_IFDIR || !privateOwner(rootStat, 0700) {
		return nil, errors.New("staging root is not a private directory")
	}
	lock, err := os.OpenFile(filepath.Join(root, "lock"), os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	var lockStat unix.Stat_t
	if err := unix.Fstat(int(lock.Fd()), &lockStat); err != nil || lockStat.Mode&unix.S_IFMT != unix.S_IFREG || !privateOwner(lockStat, 0600) {
		_ = lock.Close()
		return nil, errors.New("invalid staging lock")
	}
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = lock.Close()
		return nil, err
	}
	return lock, nil
}

func cleanStale(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !stageName.MatchString(entry.Name()) || !entry.IsDir() {
			continue
		}
		target := filepath.Join(root, entry.Name())
		var st unix.Stat_t
		if err := unix.Lstat(target, &st); err != nil {
			return err
		}
		if st.Mode&unix.S_IFMT == unix.S_IFDIR && privateOwner(st, 0700) {
			if err := os.RemoveAll(target); err != nil {
				return err
			}
		}
	}
	return nil
}
