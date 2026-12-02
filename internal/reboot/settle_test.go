package reboot

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSettleChangedBootReleasesGuardAndRecord(t *testing.T) {
	svc, dev, guards, recordPath, now := testService(t)
	seedRequest(t, guards, recordPath, "old-boot", now.Add(-time.Minute))
	dev.SetBootID("new-boot")
	if err := svc.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if guardExists(t, guards, GuardName) {
		t.Fatal("guard retained after new boot")
	}
	if _, err := os.Stat(recordPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("record retained: %v", err)
	}
}

func TestSettleSameBootKeepsGuardAndRecord(t *testing.T) {
	svc, _, guards, recordPath, now := testService(t)
	seedRequest(t, guards, recordPath, "mock-boot-0", now.Add(-time.Minute))
	if err := svc.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !guardExists(t, guards, GuardName) {
		t.Fatal("same-boot guard released")
	}
	if _, err := os.Stat(recordPath); err != nil {
		t.Fatalf("same-boot record removed: %v", err)
	}
}

func TestSettleRemovesRecordWithoutGuard(t *testing.T) {
	svc, _, _, recordPath, now := testService(t)
	writeRecord(t, recordPath, "old-boot", now.Add(-time.Minute))
	if err := svc.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(recordPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("record retained: %v", err)
	}
}

func TestSettleUnreadableBootKeepsGuard(t *testing.T) {
	svc, dev, guards, recordPath, now := testService(t)
	seedRequest(t, guards, recordPath, "old-boot", now.Add(-time.Minute))
	dev.BootIDErr = errTest
	if err := svc.Settle(t.Context()); err == nil {
		t.Fatal("expected boot id error")
	}
	if !guardExists(t, guards, GuardName) {
		t.Fatal("guard released without proof of a new boot")
	}
	if _, err := os.Stat(recordPath); err != nil {
		t.Fatalf("record removed: %v", err)
	}
}

func TestSettleUnknownBootKeepsGuardAndWarns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T, string)
	}{
		{name: "missing record", setup: func(*testing.T, string) {}},
		{name: "unreadable record", setup: func(t *testing.T, path string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, guards, recordPath, now := testService(t)
			guards.Now = func() time.Time { return now.Add(-time.Minute) }
			if err := guards.Acquire(GuardName); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, recordPath)
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			if err := svc.Settle(t.Context()); err != nil {
				t.Fatal(err)
			}
			if !guardExists(t, guards, GuardName) {
				t.Fatal("guard released without a known boot")
			}
			if output := logs.String(); !strings.Contains(output, "level=WARN") || !strings.Contains(output, "unknown boot") {
				t.Fatalf("warning log = %q", output)
			}
		})
	}
}
