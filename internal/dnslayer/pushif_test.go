package dnslayer

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"
)

type lockingApplier struct {
	*commitApplier
	lockOnly []string
	applying bool
}

func (a *lockingApplier) ApplyWithLocks(ctx context.Context, configs, lockOnly []string, stage func(context.Context) error) error {
	a.lockOnly, a.applying = lockOnly, true
	defer func() { a.applying = false }()
	return a.Apply(ctx, configs, stage)
}

func TestPushIfFailsClosedWithoutLockingApplier(t *testing.T) {
	s, d, a := setup(t, listFixture)
	before := live(t, d)
	acquired := 0
	s.Guards.Now = func() time.Time { acquired++; return time.Now() }
	allow := func() (bool, error) { return true, nil }
	if pushed, err := s.PushIf(ctx, layers[VPN], []string{"network"}, allow); err == nil || pushed {
		t.Fatal("pushed without the extra locks")
	}
	s.Apply = nil
	if pushed, err := s.PushIf(ctx, layers[VPN], nil, allow); err == nil || pushed {
		t.Fatal("pushed without an applier")
	}
	if a.n != 0 || acquired != 0 || !reflect.DeepEqual(before, live(t, d)) {
		t.Fatal("applied, took the guard or changed dhcp")
	}
	if _, err := os.Stat(s.RecordPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("record written")
	}
}

// Like Push, PushIf refuses foreign staged dhcp changes before the applier, which reverts
// on any stage error, can run.
func TestPushIfRefusesForeignStagedBeforeApplying(t *testing.T) {
	s, d, a := setup(t, listFixture)
	s.Apply = &lockingApplier{commitApplier: a}
	_ = d.Set(ctx, "dhcp", "lan", "leasetime", "1h") // someone else's staged edit
	pushed, err := s.PushIf(ctx, layers[VPN], []string{"network"}, func() (bool, error) { return true, nil })
	if pushed || !errors.Is(err, ErrForeignStaged) {
		t.Fatal(pushed, err)
	}
	if a.n != 0 || guarded(t, s) {
		t.Fatal("applied or kept guard")
	}
	if p, _ := d.Pending(ctx, "dhcp"); !p {
		t.Fatal("foreign staged change reverted")
	}
}

// allow runs under the locks; a refusal or its error writes nothing and releases the guard.
func TestPushIfNotAllowedWritesNothing(t *testing.T) {
	for name, allowErr := range map[string]error{"refused": nil, "error": errors.New("guard dir unreadable")} {
		t.Run(name, func(t *testing.T) {
			s, d, a := setup(t, listFixture)
			la := &lockingApplier{commitApplier: a}
			s.Apply = la
			before := live(t, d)
			calls := 0
			s.AfterApply = func() { calls++ }
			pushed, err := s.PushIf(ctx, layers[VPN], []string{"network"}, func() (bool, error) {
				if !la.applying || !guarded(t, s) {
					t.Error("allow ran outside the locked apply")
				}
				return false, allowErr
			})
			if pushed || !errors.Is(err, allowErr) {
				t.Fatalf("pushed %v, err %v", pushed, err)
			}
			if guarded(t, s) || calls != 0 || !reflect.DeepEqual(before, live(t, d)) {
				t.Fatal("guard kept, AfterApply called or dhcp changed")
			}
			if p, _ := d.Pending(ctx, "dhcp"); p {
				t.Fatal("staged changes left")
			}
			if _, err := os.Stat(s.RecordPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("record written")
			}
		})
	}
}

func TestPushIfAllowedAppliesUnderLocks(t *testing.T) {
	for _, fail := range []bool{false, true} {
		s, d, a := setup(t, listFixture)
		la := &lockingApplier{commitApplier: a}
		s.Apply = la
		a.fail = fail
		calls := 0
		s.AfterApply = func() { calls++ }
		pushed, err := s.PushIf(ctx, layers[VPN], []string{"network"}, func() (bool, error) { return true, nil })
		if pushed == fail || (err != nil) != fail || calls != 1 || !reflect.DeepEqual(la.lockOnly, []string{"network"}) {
			t.Fatalf("failure=%v: pushed %v, err %v, AfterApply %d, lockOnly %v", fail, pushed, err, calls, la.lockOnly)
		}
		if st, _ := s.Status(); !reflect.DeepEqual(st.Layers, []Name{VPN}) || st.Pending != fail {
			t.Fatalf("failure=%v: %+v", fail, st)
		}
		if got := live(t, d).Server.Values; fail == reflect.DeepEqual(got, []string{"10.2.0.1"}) {
			t.Fatalf("failure=%v: live %v", fail, got)
		}
	}
}
