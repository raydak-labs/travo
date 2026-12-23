package failover

import (
	"context"
	"errors"
	"slices"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
)

// UplinkState is one candidate: netifd's view, and mwan3track's while failover runs.
type UplinkState struct {
	Name string `json:"name" enum:"wan,wwan,usbtether"`
	Up   bool   `json:"up" doc:"Has an address; says nothing about the internet behind it"`
	// Online is null without a verdict: failover is off, does not use the uplink, or mwan3 could not be read.
	Online *bool `json:"online" nullable:"true" doc:"Whether mwan3's pings through this uplink are answered; null when it is not tracked"`
}

// Status is a read-only view; GET never mutates.
type Status struct {
	Settings
	Installed bool `json:"installed"`
	Running   bool `json:"running" doc:"mwan3 is running"`
	// Active: the committed mwan3 config carries Travo's stamped rules.
	Active   bool          `json:"active"`
	Blocked  bool          `json:"blocked" doc:"An install or service change kept its guard; enabling again retries it"`
	States   []UplinkState `json:"states" nullable:"false"`
	Warnings []Warning     `json:"warnings" nullable:"false"`
}

// Status reads settings, package, service, config and netifd.
func (s *Service) Status(ctx context.Context) (Status, error) {
	if !s.ready() {
		return Status{}, ErrUnavailable
	}
	set, err := s.LoadSettings(ctx)
	if err != nil {
		return Status{}, errors.Join(ErrUnavailable, err)
	}
	st := Status{Settings: set, States: []UplinkState{}, Warnings: []Warning{}}
	if st.Blocked, err = s.blocked(); err != nil {
		return Status{}, errors.Join(ErrUnavailable, err)
	}
	for _, name := range Candidates {
		st.States = append(st.States, UplinkState{Name: name, Up: s.interfaceUp(ctx, name)})
	}
	if _, err := s.Packages.Version(ctx, Package); errors.Is(err, pkgmgr.ErrNotInstalled) {
		return st, nil
	} else if err != nil {
		return Status{}, errors.Join(ErrUnavailable, err)
	}
	st.Installed = true
	if st.Running, err = s.Services.ServiceRunning(ctx, Package); err != nil {
		return Status{}, errors.Join(ErrUnavailable, err)
	}
	current, err := s.UCI.Show(ctx, Config)
	if err != nil && !errors.Is(err, device.ErrNotFound) {
		return Status{}, errors.Join(ErrUnavailable, err)
	}
	st.Active = Active(current)
	if st.Running && st.Active {
		s.addOnline(ctx, st.States)
	}
	if set.Validate() == nil && len(set.Uplinks) >= 2 {
		if p, err := PlanApply(current, Settings{Enabled: true, Uplinks: set.Uplinks}); err == nil {
			st.Warnings = append(st.Warnings, p.Warnings...)
		}
	}
	return st, nil
}

// Active: the config carries Travo's stamped v4 rule and policy.
func Active(current []device.Section) bool {
	has := func(name string) bool {
		i := slices.IndexFunc(current, func(c device.Section) bool { return c.Name == name })
		return i >= 0 && Stamped(current[i])
	}
	return has(RuleV4) && has(Policy)
}

func (s *Service) interfaceUp(ctx context.Context, name string) bool {
	raw, err := s.Ubus.Call(ctx, "network.interface."+name, "status", nil)
	if err != nil {
		return false
	}
	st, err := facts.ParseInterfaceStatus(raw)
	return err == nil && st.Up
}

// addOnline fills in mwan3track's verdicts. They are extra: a failed read leaves them unknown.
func (s *Service) addOnline(ctx context.Context, states []UplinkState) {
	out, err := s.Runtime.MWAN3Interfaces(ctx)
	if err != nil {
		return
	}
	tracked := ParseInterfaces(out)
	for i := range states {
		states[i].Online = tracked[states[i].Name].online()
	}
}

func (s *Service) blocked() (bool, error) { return s.guardHeld(InstallGuard, ServiceGuard) }

func (s *Service) guardHeld(names ...string) (bool, error) {
	held, err := s.Guards.Stale()
	return slices.ContainsFunc(held, func(g guard.Info) bool { return slices.Contains(names, g.Name) }), err
}
