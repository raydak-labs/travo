package portfwd

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/raydak-labs/travo/internal/clients"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/txn"
)

// ErrUnavailable: the firewall config cannot be read.
var ErrUnavailable = errors.New("port forwards are unavailable")

// ErrTransactionPending: another guarded transaction waits for its confirm.
var ErrTransactionPending = errors.New("a transaction is already pending")

// Transactions is the slice of txn.Manager the service uses. The firewall is a connectivity
// config: every change is a guarded transaction the user confirms.
type Transactions interface {
	Begin(ctx context.Context, summary string, configs []string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error)
}

// Service reads and changes port forwards.
type Service struct {
	UCI  device.UCI
	Txns Transactions
}

// Forwards lists every redirect section. GET never mutates.
func (s *Service) Forwards(ctx context.Context) ([]Forward, error) {
	fw, err := s.UCI.Show(ctx, "firewall")
	if err != nil {
		return nil, ErrUnavailable
	}
	return List(fw), nil
}

// Add validates in against the committed lan prefix and stages a travo_fwd_<n> section in a
// firewall transaction the user confirms.
func (s *Service) Add(ctx context.Context, in ForwardRequest) (txn.Status, error) {
	v, err := s.validate(ctx, in)
	if err != nil {
		return txn.Status{}, err
	}
	summary := "Forward " + strings.Join(v.Protos, "/") + " " + v.External.String() + " to " + v.Target.String()
	return s.begin(ctx, summary, func(ctx context.Context, fw []device.Section) error {
		// Again under the lock: a lan change kept since then may have moved the router's address.
		v, err := s.validate(ctx, in)
		if err != nil {
			return err
		}
		return Stage(ctx, s.UCI, fw, v)
	})
}

// Update gives Travo's section id new values in a firewall transaction the user confirms. A
// forward that is off stays off.
func (s *Service) Update(ctx context.Context, id string, in ForwardRequest) (txn.Status, error) {
	if _, err := s.validate(ctx, in); err != nil {
		return txn.Status{}, err
	}
	return s.begin(ctx, "Change port forward "+id, func(ctx context.Context, fw []device.Section) error {
		v, err := s.validate(ctx, in)
		if err != nil {
			return err
		}
		return StageUpdate(ctx, s.UCI, fw, id, v)
	})
}

// SetEnabled switches Travo's section id on or off and changes nothing else, in a firewall
// transaction the user confirms. Off always works; on checks the stored values like a new forward.
func (s *Service) SetEnabled(ctx context.Context, id string, on bool) (txn.Status, error) {
	summary := "Turn off port forward " + id
	if on {
		summary = "Turn on port forward " + id
	}
	return s.begin(ctx, summary, func(ctx context.Context, fw []device.Section) error {
		at, err := findOwned(fw, id)
		if err != nil {
			return err
		}
		if !on {
			return s.UCI.Set(ctx, "firewall", id, "enabled", "0")
		}
		v, err := s.validate(ctx, requestOf(fw[at]))
		if err != nil {
			return err
		}
		if !zonesPresent(fw) {
			return ErrNoZone
		}
		if Conflict(without(fw, at), v) {
			return ErrPortInUse
		}
		return s.UCI.Set(ctx, "firewall", id, "enabled", "1")
	})
}

// requestOf reads a stored section as a request. The name is left out: it does not decide
// whether the forward may be on.
func requestOf(s device.Section) ForwardRequest {
	return ForwardRequest{Proto: protoLabel(protocols(s)), ExternalPort: s.Options["src_dport"],
		TargetIP: s.Options["dest_ip"], TargetPort: s.Options["dest_port"]}
}

func without(fw []device.Section, at int) []device.Section {
	return slices.Delete(slices.Clone(fw), at, at+1)
}

func (s *Service) validate(ctx context.Context, in ForwardRequest) (Valid, error) {
	lan, err := clients.CommittedLAN(ctx, s.UCI)
	if err != nil {
		return Valid{}, err
	}
	return Validate(in, lan)
}

// Remove deletes Travo's section id in a firewall transaction the user confirms.
func (s *Service) Remove(ctx context.Context, id string) (txn.Status, error) {
	return s.begin(ctx, "Remove port forward "+id, func(ctx context.Context, fw []device.Section) error {
		return StageRemove(ctx, s.UCI, fw, id)
	})
}

// begin re-reads the firewall under the transaction lock before stage.
func (s *Service) begin(ctx context.Context, summary string, stage func(context.Context, []device.Section) error) (txn.Status, error) {
	if s.Txns == nil {
		return txn.Status{}, ErrUnavailable
	}
	st, err := s.Txns.Begin(ctx, summary, []string{"firewall"}, func(ctx context.Context) error {
		fw, err := s.UCI.Show(ctx, "firewall")
		if err != nil {
			return ErrUnavailable
		}
		return stage(ctx, fw)
	}, nil)
	if errors.Is(err, txn.ErrActive) {
		return st, ErrTransactionPending
	}
	return st, err
}

// Stage writes v as the lowest free travo_fwd_<n>.
func Stage(ctx context.Context, uci device.UCI, fw []device.Section, v Valid) error {
	if !zonesPresent(fw) {
		return ErrNoZone
	}
	if Conflict(fw, v) {
		return ErrPortInUse
	}
	if countOwned(fw) >= MaxOwned {
		return ErrFull
	}
	id := freeSection(fw)
	if err := uci.SetType(ctx, "firewall", id, "redirect"); err != nil {
		return err
	}
	if err := write(ctx, uci, id, v); err != nil {
		return err
	}
	return uci.Set(ctx, "firewall", id, "enabled", "1")
}

// StageUpdate rewrites the options Travo sets on its section id; any other option stays,
// `enabled` included. A forward that is on must not overlap another enabled one.
func StageUpdate(ctx context.Context, uci device.UCI, fw []device.Section, id string, v Valid) error {
	at, err := findOwned(fw, id)
	if err != nil {
		return err
	}
	if !zonesPresent(fw) {
		return ErrNoZone
	}
	if enabled(fw[at].Options["enabled"]) && Conflict(without(fw, at), v) {
		return ErrPortInUse
	}
	if _, set := fw[at].Options["dest_port"]; set && v.TargetPort == "" {
		if err := uci.DeleteOption(ctx, "firewall", id, "dest_port"); err != nil {
			return err
		}
	}
	return write(ctx, uci, id, v)
}

func write(ctx context.Context, uci device.UCI, id string, v Valid) error {
	opts := [][2]string{
		{"name", v.Name}, {"target", "DNAT"}, {"src", WANZone}, {"dest", LANZone},
		{"proto", strings.Join(v.Protos, " ")}, {"src_dport", v.External.String()},
		{"dest_ip", v.Target.String()},
	}
	if v.TargetPort != "" {
		opts = append(opts, [2]string{"dest_port", v.TargetPort})
	}
	for _, o := range opts {
		if err := uci.Set(ctx, "firewall", id, o[0], o[1]); err != nil {
			return err
		}
	}
	return nil
}

// StageRemove deletes Travo's section id; a foreign redirect is refused.
func StageRemove(ctx context.Context, uci device.UCI, fw []device.Section, id string) error {
	if _, err := findOwned(fw, id); err != nil {
		return err
	}
	return uci.DeleteSection(ctx, "firewall", id)
}

// findOwned is the index of Travo's section id; a foreign redirect is refused.
func findOwned(fw []device.Section, id string) (int, error) {
	at := slices.IndexFunc(fw, func(s device.Section) bool { return s.Name == id })
	if at < 0 {
		return 0, ErrNotFound
	}
	if !owned(fw[at]) {
		return 0, ErrForeign
	}
	return at, nil
}

func countOwned(fw []device.Section) int {
	n := 0
	for _, s := range fw {
		if owned(s) {
			n++
		}
	}
	return n
}

// freeSection is the lowest travo_fwd_<n> no section uses (of any type).
func freeSection(fw []device.Section) string {
	for n := 1; ; n++ {
		id := Prefix + strconv.Itoa(n)
		if !slices.ContainsFunc(fw, func(s device.Section) bool { return s.Name == id }) {
			return id
		}
	}
}
