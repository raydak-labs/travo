package txn

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// ShellSpawner runs the watchdog with /bin/sh. Start puts it in its own session so the
// daemon's death (crash, SIGKILL, procd restart) does not take it down.
type ShellSpawner struct {
	Shell string
	// RunTimeout bounds an immediate restore (reload included).
	RunTimeout time.Duration
}

func (s ShellSpawner) Start(script string, args ...string) (int, error) {
	cmd := exec.Command(s.Shell, append([]string{script}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	go func() { _ = cmd.Wait() }() // reap; the process outlives us if we die first
	return pid, nil
}

func (s ShellSpawner) Run(script string, args ...string) error {
	cmd := exec.Command(s.Shell, append([]string{script}, args...)...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("watchdog: %w: %s", err, errb.String())
		}
		return nil
	case <-time.After(s.RunTimeout):
		_ = cmd.Process.Kill()
		return fmt.Errorf("watchdog: restore timed out after %s", s.RunTimeout)
	}
}

// ProcRunning lists the processes that run script, from /proc/<pid>/cmdline (Linux).
func ProcRunning(script string) ([]int, error) {
	files, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("no process list in /proc") // at least our own must show
	}
	var pids []int
	for _, f := range files {
		b, err := os.ReadFile(f)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue // exited meanwhile
		}
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(b, []byte(script)) {
			continue
		}
		pid, err := strconv.Atoi(filepath.Base(filepath.Dir(f)))
		if err != nil {
			return nil, err
		}
		pids = append(pids, pid)
	}
	return pids, nil
}
