package dnslayer

import (
	"errors"
	"os"
	"testing"
)

func applied(t *testing.T, s *Service, name Name) bool {
	t.Helper()
	ok, err := s.Applied(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestAppliedComparesTheRecordWithLiveDnsmasq(t *testing.T) {
	s, d, a := setup(t, listFixture)
	if applied(t, s, AdGuard) {
		t.Fatal("no record: nothing is applied")
	}
	if err := s.Push(ctx, layers[AdGuard]); err != nil {
		t.Fatal(err)
	}
	if !applied(t, s, AdGuard) {
		t.Fatal("applied after Push")
	}
	if applied(t, s, VPN) {
		t.Fatal("a layer the record does not list is not applied")
	}

	sec, _, err := ReadState(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	// rebind_protection is not part of the comparison.
	if err := d.Set(ctx, "dhcp", sec, "rebind_protection", "0"); err != nil {
		t.Fatal(err)
	}
	if !applied(t, s, AdGuard) {
		t.Fatal("rebind_protection must not count as drift")
	}

	// A restore or hand edit removes the forwarding behind the record's back.
	if err := d.DeleteOption(ctx, "dhcp", sec, "server"); err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(ctx, "dhcp"); err != nil {
		t.Fatal(err)
	}
	writes := a.n
	if applied(t, s, AdGuard) {
		t.Fatal("dnsmasq does not forward: not applied")
	}
	if a.n != writes || guarded(t, s) {
		t.Fatal("Applied must stay read-only")
	}
}

func TestAppliedNeedsNoResolvToo(t *testing.T) {
	s, d, _ := setup(t, listFixture)
	if err := s.Push(ctx, layers[AdGuard]); err != nil {
		t.Fatal(err)
	}
	sec, _, err := ReadState(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteOption(ctx, "dhcp", sec, "noresolv"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Applied(ctx, AdGuard); !errors.Is(err, ErrForeignStaged) {
		t.Fatalf("a staged edit is not live yet: %v", err)
	}
	if err := d.Commit(ctx, "dhcp"); err != nil {
		t.Fatal(err)
	}
	if applied(t, s, AdGuard) {
		t.Fatal("without noresolv dnsmasq also asks the uplink resolver: not applied")
	}
}

func TestAppliedFailsOnCorruptRecord(t *testing.T) {
	s, _, _ := setup(t, listFixture)
	if err := os.WriteFile(s.RecordPath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Applied(ctx, AdGuard); err == nil || ok {
		t.Fatalf("applied = %v, err = %v", ok, err)
	}
}
