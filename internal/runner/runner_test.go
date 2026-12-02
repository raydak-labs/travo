package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCancellationStopsCommandChildren(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  Runner
	}{
		{"Exec", Exec},
		{"RunInput", func(ctx context.Context, name string, args ...string) (string, int, error) {
			return RunInput(ctx, "input\n", name, args...)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			ready, pidFile := filepath.Join(dir, "ready"), filepath.Join(dir, "child.pid")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, _, err := tc.run(ctx, "/bin/sh", "-c",
					`sh -c 'echo $$ > "$1"; exec sleep 30' sh "$2" & touch "$1"; wait`, "sh", ready, pidFile)
				done <- err
			}()
			deadline := time.Now().Add(5 * time.Second)
			var childPID int
			for {
				raw, err := os.ReadFile(pidFile)
				if err == nil {
					if pid, parseErr := strconv.Atoi(strings.TrimSpace(string(raw))); parseErr == nil && pid > 0 {
						if _, statErr := os.Stat(ready); statErr == nil {
							childPID = pid
							break
						}
					}
				}
				if time.Now().After(deadline) {
					t.Fatal("command did not start")
				}
				time.Sleep(10 * time.Millisecond)
			}
			cancel()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("canceled command reported success")
				}
			case <-time.After(2 * commandWaitDelay):
				t.Fatal("canceled command waited for its child's output pipe")
			}
			killDeadline := time.Now().Add(2 * time.Second)
			for {
				if err := syscall.Kill(childPID, 0); errors.Is(err, syscall.ESRCH) {
					break
				}
				if time.Now().After(killDeadline) {
					_ = syscall.Kill(childPID, syscall.SIGKILL)
					t.Fatalf("child pid %d continued after cancellation", childPID)
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}
func TestRunInputSeparatesStderr(t *testing.T) {
	_, code, err := RunInput(t.Context(), "", "sh", "-c", "printf 'first line\\nsecond line\\n' >&2; exit 7")
	if code != 7 || err == nil {
		t.Fatalf("exit code %d, error %v", code, err)
	}
	stderr, ok := Stderr(err)
	if !ok || stderr != "first line\nsecond line" {
		t.Fatalf("stderr %q, %v", stderr, ok)
	}
	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Fatalf("command cause lost: %v", err)
	}
}
