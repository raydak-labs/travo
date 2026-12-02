package uplinkpriority

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/failover"
	"github.com/raydak-labs/travo/internal/txn"
)

const (
	// ProbeWait bounds the post-apply route verification.
	ProbeWait = 20 * time.Second
	// ProbeSettle lets netifd settle after reload_config before checking the kernel route.
	ProbeSettle = 2 * time.Second
	probeTick   = time.Second
)

// Transactions is the slice of txn.Manager a priority change needs.
type Transactions interface {
	Begin(ctx context.Context, summary string, configs []string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error)
}

// FailoverSync is the optional slice of failover.Service used to keep mwan3 in sync
// when failover is enabled.
type FailoverSync interface {
	LoadSettings() (failover.Settings, error)
	StagePlan(ctx context.Context, current []device.Section, plan failover.Plan) error
	ProvePlan(ctx context.Context, plan *failover.Plan) error
	SaveOrder(uplinks []string) error
}

// Priority is the API response/request payload shape.
type Priority struct {
	Order []string `json:"order" minItems:"3" maxItems:"3" enum:"wan,wwan,usbtether" nullable:"false" doc:"Uplinks in priority order (wan, wwan, usbtether)"`
}

// Service reads and applies uplink priority changes through guarded transactions.
type Service struct {
	UCI      device.UCI
	Routes   device.DefaultRouteReader
	Txns     Transactions
	Failover FailoverSync
	// Zero values use ProbeWait, ProbeSettle and a 1 s tick.
	ProbeWait, ProbeSettle, Tick time.Duration
}

// Get returns the persisted uplink priority order, or DefaultOrder() when unset.
func (s *Service) Get(ctx context.Context) (Priority, error) {
	if s.UCI == nil {
		return Priority{}, ErrUnavailable
	}
	travo, err := s.readTravo(ctx)
	if err != nil {
		return Priority{}, err
	}
	return Priority{Order: ReadOrder(travo)}, nil
}

// Set persists a new uplink priority order, updates existing network.<if>.metric options,
// and syncs mwan3 member metrics when failover is enabled, all in one guarded transaction.
func (s *Service) Set(ctx context.Context, order []string) (txn.Status, error) {
	if s.UCI == nil || s.Txns == nil {
		return txn.Status{}, ErrUnavailable
	}
	if err := Validate(order); err != nil {
		return txn.Status{}, err
	}
	travo, err := s.readTravo(ctx)
	if err != nil {
		return txn.Status{}, err
	}
	if slices.Equal(ReadOrder(travo), order) {
		return txn.Status{}, txn.ErrNoChanges
	}

	configs := []string{Config, "network"}
	var syncFO bool
	var foUplinks []string
	if s.Failover != nil {
		foSet, err := s.Failover.LoadSettings()
		if err != nil {
			return txn.Status{}, errors.Join(ErrUnavailable, err)
		}
		if foSet.Enabled && len(foSet.Uplinks) >= 2 {
			reordered := ReorderFailover(foSet.Uplinks, order)
			if !slices.Equal(foSet.Uplinks, reordered) {
				syncFO = true
				foUplinks = reordered
				configs = append(configs, failover.Config)
				mwan, err := s.UCI.Show(ctx, failover.Config)
				if err != nil {
					return txn.Status{}, errors.Join(ErrUnavailable, err)
				}
				if _, err := failover.PlanApply(mwan, failover.Settings{Enabled: true, Uplinks: foUplinks}); err != nil {
					return txn.Status{}, err
				}
			}
		}
	}

	var hadRoute bool
	var foPlan failover.Plan
	summary := "Set uplink priority: " + strings.Join(order, ", ")
	st, err := s.Txns.Begin(ctx, summary, configs, func(c context.Context) error {
		travo, err := s.readTravo(c)
		if err != nil {
			return err
		}
		if slices.Equal(ReadOrder(travo), order) {
			return txn.ErrNoChanges
		}
		network, err := s.UCI.Show(c, "network")
		if err != nil {
			return errors.Join(ErrUnavailable, err)
		}
		writes, err := Plan(travo, network, order)
		if err != nil {
			return err
		}
		if s.Routes != nil {
			if _, found, rerr := s.Routes.DefaultIPv4Route(c); rerr == nil {
				hadRoute = found
			}
		}
		if err := Stage(c, s.UCI, writes); err != nil {
			return err
		}
		if syncFO {
			mwan, err := s.UCI.Show(c, failover.Config)
			if err != nil {
				return errors.Join(ErrUnavailable, err)
			}
			foPlan, err = failover.PlanApply(mwan, failover.Settings{Enabled: true, Uplinks: foUplinks})
			if err != nil {
				return err
			}
			return s.Failover.StagePlan(c, mwan, foPlan)
		}
		return nil
	}, func(c context.Context) error {
		if err := s.verifyUCI(c, order); err != nil {
			return err
		}
		if hadRoute && s.Routes != nil {
			if err := s.proveRoute(c); err != nil {
				return err
			}
		}
		if syncFO {
			return s.Failover.ProvePlan(c, &foPlan)
		}
		return nil
	})
	if err == nil && st.State == txn.Pending && syncFO {
		if serr := s.Failover.SaveOrder(foUplinks); serr != nil {
			return st, serr
		}
	}
	return st, err
}

func (s *Service) readTravo(ctx context.Context) ([]device.Section, error) {
	secs, err := s.UCI.Show(ctx, Config)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return nil, nil
		}
		return nil, errors.Join(ErrUnavailable, err)
	}
	return secs, nil
}

func (s *Service) verifyUCI(ctx context.Context, order []string) error {
	travo, err := s.readTravo(ctx)
	if err != nil {
		return errors.Join(ErrNotProven, err)
	}
	if !slices.Equal(ReadOrder(travo), order) {
		return fmt.Errorf("%w: travo.%s.%s did not persist", ErrNotProven, Section, Option)
	}
	network, err := s.UCI.Show(ctx, "network")
	if err != nil {
		return errors.Join(ErrNotProven, err)
	}
	metrics := MetricMap(order)
	for _, u := range order {
		idx := slices.IndexFunc(network, func(sec device.Section) bool {
			return sec.Type == "interface" && sec.Name == u
		})
		if idx >= 0 && network[idx].Options["metric"] != metrics[u] {
			return fmt.Errorf("%w: network.%s.metric is %q, want %q", ErrNotProven, u, network[idx].Options["metric"], metrics[u])
		}
	}
	return nil
}

func (s *Service) proveRoute(ctx context.Context) error {
	wait, settle, tick := s.ProbeWait, s.ProbeSettle, s.Tick
	if wait <= 0 {
		wait = ProbeWait
	}
	if settle <= 0 {
		settle = ProbeSettle
	}
	if tick <= 0 {
		tick = probeTick
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	timer := time.NewTimer(settle)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.Join(ErrNotProven, ctx.Err())
		case <-timer.C:
		}
		if _, found, err := s.Routes.DefaultIPv4Route(ctx); err == nil && found {
			return nil
		}
		timer.Reset(tick)
	}
}
