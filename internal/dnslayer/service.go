package dnslayer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	"github.com/raydak-labs/travo/internal/atomicfile"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/guard"
)

const guardName = "dns-layer-in-progress"

// Applier stages under the config locks, commits and reloads (txn.Manager.Apply).
// Nothing here commits directly; staging inside the lock closes the foreign-writer race.
type Applier interface {
	Apply(ctx context.Context, configs []string, stage func(ctx context.Context) error) error
}

// LockingApplier also holds lockOnly configs' locks during the apply without writing them
// (txn.Manager.ApplyWithLocks).
type LockingApplier interface {
	Applier
	ApplyWithLocks(ctx context.Context, configs, lockOnly []string, stage func(ctx context.Context) error) error
}

// errAborted: PushIf's allow refused under the locks; nothing was written.
var errAborted = errors.New("push not allowed")

// Service is the only writer of the DNS options the stack owns.
type Service struct {
	Device     device.Device
	Guards     guard.Dir
	RecordPath string
	Apply      Applier
	// AfterApply invalidates connectivity observations, including after a partial apply.
	AfterApply func()
	mu         sync.Mutex
}

// Load reads the record. Absent = no layers. Corrupt = error (fail closed, never "empty").
func (s *Service) Load() (*Record, error) {
	var r Record
	err := atomicfile.ReadJSON(s.RecordPath, &r)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := Check(r); err != nil {
		return nil, err
	}
	return &r, nil
}

// ErrForeignStaged means dhcp has uncommitted changes from someone else; staging on top
// would commit or revert them. The transaction module's single staging area prevents this.
var ErrForeignStaged = errors.New("dhcp has foreign staged changes")

// Push activates a layer. The record (intent) is saved before staging, so after a crash
// or failed apply the guard stays and Resume re-applies the same record.
func (s *Service) Push(ctx context.Context, l Layer) error {
	return s.mutate(ctx, func(rec *Record, cur State) (*Record, error) {
		out, err := Push(rec, cur, l)
		return &out, err
	})
}

// PushIf is Push that also holds the locks of lockOnly and pushes only if allow, called
// under all of them, still agrees. The `vpn` layer locks network, so a WireGuard transaction
// either is seen by allow or stages only after this push reloaded (ADR 0010). pushed is
// false with a nil error when allow refused; nothing was written then.
func (s *Service) PushIf(ctx context.Context, l Layer, lockOnly []string, allow func() (bool, error)) (pushed bool, err error) {
	if s.Apply == nil {
		return false, errors.New("dns layers: no applier")
	}
	apply := s.Apply.Apply
	if len(lockOnly) > 0 {
		la, ok := s.Apply.(LockingApplier)
		if !ok {
			return false, errors.New("dns layers: applier cannot hold extra locks")
		}
		apply = func(ctx context.Context, configs []string, stage func(context.Context) error) error {
			return la.ApplyWithLocks(ctx, configs, lockOnly, stage)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Guards.Acquire(guardName); err != nil {
		return false, fmt.Errorf("dns layers: %w", err)
	}
	rec, err := s.Load()
	if err != nil {
		return false, fmt.Errorf("dns layers: %w (guard kept)", err)
	}
	// Checked before the applier, which reverts dhcp on any stage error; the check in
	// stage repeats it under the lock.
	if pending, err := s.Device.Pending(ctx, "dhcp"); err != nil || pending {
		if pending {
			err = ErrForeignStaged
		}
		return false, errors.Join(fmt.Errorf("dns layers: %w", err), s.Guards.Release(guardName))
	}
	recordWritten := false
	err = apply(ctx, []string{"dhcp"}, func(lctx context.Context) error {
		var err error
		recordWritten, err = s.stagePush(lctx, rec, l, allow)
		return err
	})
	if !recordWritten {
		rerr := s.Guards.Release(guardName)
		switch {
		case errors.Is(err, errAborted):
			return false, rerr
		case err == nil:
			return false, errors.Join(errors.New("dns layers: applier did not run stage"), rerr)
		}
		return false, errors.Join(fmt.Errorf("dns layers: %w", err), rerr)
	}
	if s.AfterApply != nil {
		s.AfterApply()
	}
	if err != nil {
		return false, fmt.Errorf("dns layers: apply: %w (guard kept)", err)
	}
	return true, s.Guards.Release(guardName)
}

// stagePush is PushIf's stage, run under the locks: it saves the record, then stages the
// effective state. recordWritten tells PushIf whether the guard must be kept on failure.
func (s *Service) stagePush(lctx context.Context, rec *Record, l Layer, allow func() (bool, error)) (recordWritten bool, err error) {
	if allow != nil {
		if ok, err := allow(); err != nil {
			return false, err
		} else if !ok {
			return false, errAborted
		}
	}
	if pending, err := s.Device.Pending(lctx, "dhcp"); err != nil {
		return false, err
	} else if pending {
		return false, ErrForeignStaged
	}
	sec, cur, err := ReadState(lctx, s.Device)
	if err != nil {
		return false, err
	}
	next, err := Push(rec, cur, l)
	if err != nil {
		return false, err
	}
	if err := atomicfile.WriteJSON(s.RecordPath, &next, 0o600); err != nil {
		return false, fmt.Errorf("save record: %w", err)
	}
	return true, Stage(lctx, s.Device, sec, cur, Effective(next))
}

// Pop deactivates a layer. The last pop restores base, and only after that
// succeeds is the record deleted.
func (s *Service) Pop(ctx context.Context, name Name) error {
	return s.mutate(ctx, func(rec *Record, _ State) (*Record, error) { return Pop(rec, name) })
}

// Status is the read-only view. Pending means a guarded change did not finish:
// the record is intent, not proof the device has it.
type Status struct {
	Layers  []Name `json:"layers"`
	Pending bool   `json:"pending"`
	// Corrupt is set when the record cannot be read; Pending still reflects the guard.
	Corrupt string `json:"corrupt,omitempty"`
}

// Status never mutates. A corrupt record is reported in the value, not as an error,
// so the UI can still show "pending" when it matters most.
func (s *Service) Status() (Status, error) {
	st := Status{Layers: []Name{}}
	g, err := s.Guards.Stale()
	if err != nil {
		return st, err
	}
	for _, x := range g {
		st.Pending = st.Pending || x.Name == guardName
	}
	rec, err := s.Load()
	if err != nil {
		st.Corrupt = err.Error()
		return st, nil
	}
	if rec != nil {
		for _, l := range rec.Layers {
			st.Layers = append(st.Layers, l.Name)
		}
	}
	return st, nil
}

// Applied reports whether the record lists name and live dnsmasq forwards the way the record
// says (`server` and `noresolv`). A restore or a hand edit can change dhcp behind the record.
// It never mutates; it takes the lock so a change in flight is not mistaken for drift, and
// fails with ErrForeignStaged when a difference may be a staged edit that is not live.
func (s *Service) Applied(ctx context.Context, name Name) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.Load()
	if err != nil {
		return false, fmt.Errorf("dns layers: %w", err)
	}
	if !Active(rec, name) {
		return false, nil
	}
	_, cur, err := ReadState(ctx, s.Device)
	if err != nil {
		return false, fmt.Errorf("dns layers: %w", err)
	}
	want := Effective(*rec)
	if equalOpt(cur, want, "server") && equalOpt(cur, want, "noresolv") {
		return true, nil
	}
	if pending, err := s.Device.Pending(ctx, "dhcp"); err != nil {
		return false, fmt.Errorf("dns layers: %w", err)
	} else if pending {
		return false, fmt.Errorf("dns layers: %w", ErrForeignStaged)
	}
	return false, nil
}

// Resume is the explicit retry path after a failure kept the guard: it finishes the
// interrupted operation (re-apply layers, or restore base if a last pop was in flight)
// and releases the guard on success. It refuses on a corrupt record.
func (s *Service) Resume(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	active, err := s.guardActive()
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	rec, err := s.Load()
	if err != nil {
		return fmt.Errorf("dns layers: resume: %w (guard kept)", err)
	}
	if rec == nil {
		// record already deleted: the last restore applied, only the release was lost
		return s.Guards.Release(guardName)
	}
	// Staged dhcp changes may be someone else's: never commit or revert them. A crash
	// mid-Stage also lands here; `uci revert dhcp` or a reboot (staging is in /tmp) clears it.
	if pending, err := s.Device.Pending(ctx, "dhcp"); err != nil {
		return fmt.Errorf("dns layers: resume: %w (guard kept)", err)
	} else if pending {
		return fmt.Errorf("dns layers: resume: %w (guard kept)", ErrForeignStaged)
	}
	if rec.Restoring {
		return s.applyAndFinish(ctx, rec.Base, true)
	}
	return s.applyAndFinish(ctx, Effective(*rec), false)
}

func (s *Service) guardActive() (bool, error) {
	g, err := s.Guards.Stale()
	if err != nil {
		return false, err
	}
	for _, x := range g {
		if x.Name == guardName {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) mutate(ctx context.Context, f func(*Record, State) (*Record, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Guards.Acquire(guardName); err != nil {
		return fmt.Errorf("dns layers: %w", err)
	}
	rec, err := s.Load()
	if err != nil {
		return fmt.Errorf("dns layers: %w (guard kept)", err)
	}
	// Nothing has been written yet: transient read errors release the guard.
	release := func(err error) error {
		if rerr := s.Guards.Release(guardName); rerr != nil {
			return errors.Join(err, rerr)
		}
		return err
	}
	if pending, err := s.Device.Pending(ctx, "dhcp"); err != nil {
		return release(fmt.Errorf("dns layers: %w", err))
	} else if pending {
		return release(fmt.Errorf("dns layers: %w", ErrForeignStaged))
	}
	_, cur, err := ReadState(ctx, s.Device)
	if err != nil {
		return release(fmt.Errorf("dns layers: %w", err))
	}
	next, err := f(rec, cur)
	if err != nil {
		return release(err)
	}
	switch {
	case next != nil:
		if err := atomicfile.WriteJSON(s.RecordPath, next, 0o600); err != nil {
			return release(fmt.Errorf("dns layers: save record: %w", err))
		}
		return s.applyAndFinish(ctx, Effective(*next), false)
	case rec != nil:
		marked := *rec
		marked.Layers, marked.Restoring = nil, true
		if err := atomicfile.WriteJSON(s.RecordPath, marked, 0o600); err != nil {
			return release(fmt.Errorf("dns layers: save record: %w", err))
		}
		return s.applyAndFinish(ctx, rec.Base, true)
	default:
		return release(nil) // nothing active, nothing to do
	}
}

// applyAndFinish stages target and applies through the Applier (which reverts staging on
// failure), then deletes the record (if restoring base) and releases the guard.
// Any failure keeps the guard.
func (s *Service) applyAndFinish(ctx context.Context, target State, restoreBase bool) error {
	err := s.Apply.Apply(ctx, []string{"dhcp"}, func(lctx context.Context) error {
		sec, cur, err := ReadState(lctx, s.Device)
		if err != nil {
			return err
		}
		return Stage(lctx, s.Device, sec, cur, target)
	})
	if s.AfterApply != nil {
		s.AfterApply()
	}
	if err != nil {
		return fmt.Errorf("dns layers: apply: %w (guard kept)", err)
	}
	if restoreBase {
		if err := os.Remove(s.RecordPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("dns layers: delete record: %w (guard kept)", err)
		}
	}
	return s.Guards.Release(guardName)
}

// ReadState finds the dnsmasq section (it may be anonymous, see device-facts) and reads the owned options.
func ReadState(ctx context.Context, d device.Device) (string, State, error) {
	secs, err := d.Show(ctx, "dhcp")
	if err != nil {
		return "", State{}, err
	}
	var found []device.Section
	for _, s := range secs {
		if s.Type == "dnsmasq" {
			found = append(found, s)
		}
	}
	if len(found) != 1 {
		return "", State{}, fmt.Errorf("want exactly one dnsmasq section, found %d", len(found))
	}
	s := found[0]
	st := State{}
	if v, ok := s.Lists["server"]; ok {
		st.Server = List{Set: true, Values: slices.Clone(v)}
	} else if v, ok := s.Options["server"]; ok {
		st.Server = List{Set: true, Values: []string{v}, Scalar: true}
	}
	if v, ok := s.Options["noresolv"]; ok {
		st.NoResolv = Opt{Set: true, Value: v}
	}
	if v, ok := s.Options["rebind_protection"]; ok {
		st.RebindProtection = Opt{Set: true, Value: v}
	}
	for _, n := range s.Order {
		if slices.Contains(owned, n) {
			st.Order = append(st.Order, n)
		}
	}
	return s.Name, st, nil
}

// Stage writes want into the section without committing, touching only what planStage
// says. Absent options are deleted.
func Stage(ctx context.Context, d device.Device, sec string, cur, want State) error {
	for _, op := range planStage(cur, want) {
		var err error
		switch {
		case op.kind == opDelete:
			err = d.DeleteOption(ctx, "dhcp", sec, op.name)
		case op.name == "server":
			err = writeServer(ctx, d, sec, want.Server)
		case op.name == "noresolv":
			err = d.Set(ctx, "dhcp", sec, op.name, want.NoResolv.Value)
		default:
			err = d.Set(ctx, "dhcp", sec, op.name, want.RebindProtection.Value)
		}
		if err != nil && !errors.Is(err, device.ErrNotFound) {
			return err
		}
	}
	return nil
}

func writeServer(ctx context.Context, d device.Device, sec string, l List) error {
	if l.Scalar && len(l.Values) == 1 {
		return d.Set(ctx, "dhcp", sec, "server", l.Values[0])
	}
	for _, v := range l.Values {
		if err := d.AddToList(ctx, "dhcp", sec, "server", v); err != nil {
			return err
		}
	}
	return nil
}
