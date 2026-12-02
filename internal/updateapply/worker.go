package updateapply

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// Work is invoked only by the trusted detached executable with inherited descriptors.
func (s *Service) Work(activation bool) error {
	lock := os.NewFile(3, "update lock")
	if lock == nil {
		return ErrUnavailable
	}
	defer func() { _ = lock.Close() }()
	unix.CloseOnExec(3)
	st, err := lock.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(s.lock)
	if err != nil || !os.SameFile(st, current) {
		return ErrUnavailable
	}
	// The inherited open description already holds the lock. This also checks
	// that a caller cannot supply an unrelated descriptor while an update runs.
	if err := unix.Flock(3, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return err
	}
	if !activation {
		return s.work(nil)
	}
	if err := makeAckNonblocking(); err != nil {
		return err
	}
	ack := os.NewFile(4, "update acknowledgement")
	if ack == nil {
		return ErrUnavailable
	}
	defer func() { _ = ack.Close() }()
	return s.work(ack)
}

func makeAckNonblocking() error {
	unix.CloseOnExec(4)
	return unix.SetNonblock(4, true)
}

func acknowledge(ack *os.File) bool {
	if err := ack.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return false
	}
	var b [1]byte
	_, err := io.ReadFull(ack, b[:])
	return err == nil && b[0] == 1
}

func (s *Service) work(ack *os.File) error {
	present, err := s.guarded()
	if err != nil || !present {
		return err
	}
	j, err := s.load()
	if err != nil {
		return err
	}
	switch j.Phase {
	case "succeeded", "rolled_back", "aborted":
		return s.finalize(j, j.Phase)
	case "awaiting_ack":
		if ack == nil || !acknowledge(ack) {
			return s.finalize(j, "aborted")
		}
		j.Phase = "switching"
		if err := s.save(j); err != nil {
			return err
		}
		if err = s.switchAssets(&j, "next", j.Version); err == nil {
			return s.finalize(j, "succeeded")
		}
		slog.Warn("update activation failed, restoring previous release", "err", err)
	}
	if err := s.switchAssets(&j, "rollback", j.PreviousVersion); err != nil {
		j.Phase, j.State = "recovery_required", "recovery_required"
		return errors.Join(fmt.Errorf("update rollback: %w", err), s.save(j))
	}
	return s.finalize(j, "rolled_back")
}

func (s *Service) finalize(j journal, result string) error {
	j.Phase, j.State = result, result
	if err := s.save(j); err != nil {
		return err
	}
	if result == "succeeded" {
		if err := s.promote(); err != nil {
			return err
		}
	}
	// Keep the saved worker until the guard is released so finalization remains retryable.
	if err := s.guards.Release(GuardName); err != nil {
		return err
	}
	if err := syncDir(s.guards.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return s.cleanScratch()
}
