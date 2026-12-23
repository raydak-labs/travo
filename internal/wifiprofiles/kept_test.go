package wifiprofiles

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/wifi"
)

func joinStatus(id string, state txn.State) txn.Status {
	return txn.Status{ID: id, WindowSeconds: 60, State: state}
}

const joinID = "0000000000000001"

func mustList(t *testing.T, s *Service) List {
	t.Helper()
	list, err := s.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestJoinIsSavedOnceKept(t *testing.T) {
	s, _, _ := newService(t)
	if got := s.Joined(neighbor, joinStatus(joinID, txn.Confirmed)); got != Saved {
		t.Fatal("join kept for a wired caller", got)
	}
	if got := s.Joined(home, joinStatus(joinID, txn.Pending)); got != "" {
		t.Fatal(got)
	}
	if got := s.Settled(joinStatus(joinID, txn.Pending)); got != "" || len(mustList(t, s).Profiles) != 1 {
		t.Fatal("saved before the join was kept", got)
	}
	if got := s.Settled(joinStatus("0000000000000002", txn.Confirmed)); got != "" {
		t.Fatal("another transaction saved the join", got)
	}
	if got := s.Settled(joinStatus(joinID, txn.Confirmed)); got != Saved {
		t.Fatal(got)
	}
	list := mustList(t, s)
	if len(list.Profiles) != 2 || list.Profiles[1].SSID != home.SSID {
		t.Fatal(list)
	}
	if req, err := s.snapshot(list.Profiles[1].ID); err != nil || req != home {
		t.Fatal("credentials not saved", err)
	}
	if got := s.Settled(joinStatus(joinID, txn.Confirmed)); got != "" {
		t.Fatal("credentials held after saving", got)
	}
}

func TestJoinNotKeptSavesNothing(t *testing.T) {
	for _, state := range []txn.State{txn.RolledBack, txn.Restoring, txn.RollbackFailed} {
		s, path, _ := newService(t)
		if got := s.Joined(home, joinStatus(joinID, state)); got != "" {
			t.Fatal(state, got)
		}
		s.Joined(home, joinStatus(joinID, txn.Pending))
		s.Settled(joinStatus(joinID, state))
		if got := s.Settled(joinStatus(joinID, txn.Confirmed)); got != "" {
			t.Fatal(state, "credentials held after the join was undone")
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(state, "store written", err)
		}
	}
}

func TestExpiredJoinDropsItsCredentials(t *testing.T) {
	for _, tc := range []struct {
		after time.Duration
		want  SaveResult
	}{{60 * time.Second, Saved}, {60*time.Second + expiryGrace, ""}} {
		s, _, _ := newService(t)
		synctest.Test(t, func(t *testing.T) {
			s.Joined(home, joinStatus(joinID, txn.Pending))
			time.Sleep(tc.after)
			synctest.Wait()
			if got := s.Settled(joinStatus(joinID, txn.Confirmed)); got != tc.want {
				t.Fatalf("after %s: got %q, want %q", tc.after, got, tc.want)
			}
		})
	}
}

func TestNewerJoinOutlivesTheOlderExpiry(t *testing.T) {
	s, _, _ := newService(t)
	synctest.Test(t, func(t *testing.T) {
		s.Joined(home, joinStatus(joinID, txn.Pending))
		time.Sleep(50 * time.Second)
		s.Joined(neighbor, joinStatus("0000000000000002", txn.Pending))
		time.Sleep(60 * time.Second)
		if got := s.Settled(joinStatus("0000000000000002", txn.Confirmed)); got != Saved {
			t.Fatal(got)
		}
	})
}

func TestKeptJoinUpdatesSavedPasswordInPlace(t *testing.T) {
	s, path, _ := newService(t)
	a, b := mustCreate(t, s, home), mustCreate(t, s, neighbor)
	changed := home
	changed.Key, changed.Security = "changed-secret-5678", wifi.SecurityWPA2WPA3
	if got := s.Joined(changed, joinStatus(joinID, txn.Confirmed)); got != Saved {
		t.Fatal(got)
	}
	if list := mustList(t, s); !slices.Equal(ids(list), []string{a.ID, b.ID}) {
		t.Fatal("duplicated or reordered", list)
	}
	if req, err := s.snapshot(a.ID); err != nil || req != changed {
		t.Fatal("password not updated", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	s.writeJSON = func(string, any, os.FileMode) error { t.Fatal("unchanged credentials written"); return nil }
	if got := s.Joined(changed, joinStatus(joinID, txn.Confirmed)); got != Saved {
		t.Fatal(got)
	}
}

func TestKeptJoinWithFullList(t *testing.T) {
	s, path, _ := newService(t)
	for i := range maxProfiles {
		mustCreate(t, s, wifi.JoinRequest{SSID: "net" + string(rune('A'+i)), Security: wifi.SecurityWPA2, Key: secret})
	}
	before, _ := os.ReadFile(path)
	if got := s.Joined(neighbor, joinStatus(joinID, txn.Confirmed)); got != SaveLimit {
		t.Fatal(got)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("a full list changed")
	}
	known := wifi.JoinRequest{SSID: "netA", Security: wifi.SecurityWPA2, Key: "changed-secret-5678"}
	if got := s.Joined(known, joinStatus(joinID, txn.Confirmed)); got != Saved {
		t.Fatal("a full list must still take a new password", got)
	}
}

func TestKeptJoinNeverOverwritesAnUnreadableStore(t *testing.T) {
	s, path, _ := newService(t)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.Joined(home, joinStatus(joinID, txn.Confirmed)); got != SaveFailed {
		t.Fatal(got)
	}
	if b, _ := os.ReadFile(path); string(b) != "{" {
		t.Fatal("unreadable store overwritten")
	}
}
