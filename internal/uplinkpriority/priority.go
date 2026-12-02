// Package uplinkpriority manages the user-configured priority order of the three
// candidate uplinks (wan, wwan, usbtether). The order is persisted in UCI
// (travo.main.uplink_priority) and mapped to fixed OpenWrt interface metrics
// (10, 20, 30) on existing network sections. When mwan3 failover is enabled,
// priority changes also sync mwan3 member metrics in the same transaction.
package uplinkpriority

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/raydak-labs/travo/internal/device"
)

const (
	Config  = "travo"
	Section = "main"
	Option  = "uplink_priority"
)

var defaultOrder = []string{"wan", "wwan", "usbtether"}

var rankMetrics = []string{"10", "20", "30"}

var (
	ErrInvalid     = errors.New("uplink priority must list wan, wwan, and usbtether exactly once")
	ErrUnavailable = errors.New("uplink priority is unavailable")
	ErrNotProven   = errors.New("uplink priority change did not verify after apply")
)

func DefaultOrder() []string {
	return slices.Clone(defaultOrder)
}

func Validate(order []string) error {
	if len(order) != len(defaultOrder) {
		return ErrInvalid
	}
	seen := make(map[string]bool, len(defaultOrder))
	for _, u := range order {
		if !slices.Contains(defaultOrder, u) || seen[u] {
			return ErrInvalid
		}
		seen[u] = true
	}
	return nil
}

// ReadOrder returns DefaultOrder when travo.main.uplink_priority is absent or invalid.
func ReadOrder(travo []device.Section) []string {
	i := slices.IndexFunc(travo, func(s device.Section) bool { return s.Name == Section })
	if i < 0 {
		return DefaultOrder()
	}
	sec := travo[i]
	order := sec.Lists[Option]
	if len(order) == 0 {
		if raw := sec.Options[Option]; raw != "" {
			order = strings.Fields(raw)
		}
	}
	if Validate(order) != nil {
		return DefaultOrder()
	}
	return slices.Clone(order)
}

func MetricMap(order []string) map[string]string {
	if Validate(order) != nil {
		order = defaultOrder
	}
	out := make(map[string]string, len(order))
	for i, u := range order {
		out[u] = rankMetrics[i]
	}
	return out
}

func MetricFor(travo []device.Section, uplink string) string {
	return MetricMap(ReadOrder(travo))[uplink]
}

// LookupMetric returns the default metric when the travo UCI config does not exist yet.
func LookupMetric(ctx context.Context, uci device.UCI, uplink string) (string, error) {
	if uci == nil {
		return MetricMap(nil)[uplink], nil
	}
	travo, err := uci.Show(ctx, Config)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return MetricMap(nil)[uplink], nil
		}
		return "", err
	}
	return MetricFor(travo, uplink), nil
}

func ReorderFailover(active, priority []string) []string {
	out := make([]string, 0, len(active))
	for _, u := range priority {
		if slices.Contains(active, u) {
			out = append(out, u)
		}
	}
	return out
}

type Write struct {
	Op      string
	Config  string
	Section string
	Option  string
	Value   string
}

// Plan stages only set-if-different writes and never creates absent network interfaces.
func Plan(travo, network []device.Section, order []string) ([]Write, error) {
	if err := Validate(order); err != nil {
		return nil, err
	}
	var writes []Write
	mainIdx := slices.IndexFunc(travo, func(s device.Section) bool { return s.Name == Section })
	if mainIdx < 0 {
		writes = append(writes, Write{Op: "type", Config: Config, Section: Section, Value: Config})
		for _, u := range order {
			writes = append(writes, Write{Op: "list", Config: Config, Section: Section, Option: Option, Value: u})
		}
	} else {
		sec := travo[mainIdx]
		_, hasScalar := sec.Options[Option]
		if hasScalar || !slices.Equal(sec.Lists[Option], order) {
			if hasScalar || len(sec.Lists[Option]) > 0 {
				writes = append(writes, Write{Op: "delete", Config: Config, Section: Section, Option: Option})
			}
			for _, u := range order {
				writes = append(writes, Write{Op: "list", Config: Config, Section: Section, Option: Option, Value: u})
			}
		}
	}
	metrics := MetricMap(order)
	for _, u := range order {
		idx := slices.IndexFunc(network, func(s device.Section) bool {
			return s.Type == "interface" && s.Name == u
		})
		if idx < 0 {
			continue
		}
		want := metrics[u]
		if network[idx].Options["metric"] != want {
			writes = append(writes, Write{Op: "set", Config: "network", Section: u, Option: "metric", Value: want})
		}
	}
	return writes, nil
}

func Stage(ctx context.Context, uci device.UCI, writes []Write) error {
	for _, w := range writes {
		var err error
		switch w.Op {
		case "type":
			err = uci.SetType(ctx, w.Config, w.Section, w.Value)
		case "set":
			err = uci.Set(ctx, w.Config, w.Section, w.Option, w.Value)
		case "delete":
			err = uci.DeleteOption(ctx, w.Config, w.Section, w.Option)
			if errors.Is(err, device.ErrNotFound) {
				err = nil
			}
		case "list":
			err = uci.AddToList(ctx, w.Config, w.Section, w.Option, w.Value)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
