package wifi

import (
	"context"
	"log/slog"
	"net/netip"
	"slices"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/lockout"
	"github.com/raydak-labs/travo/internal/txn"
)

// wiredProofBudget bounds one read of the caller's link; past it the user is asked.
const wiredProofBudget = 5 * time.Second

type Confirmer interface {
	Confirm(id string) (txn.Status, error)
}

// WiredJoin holds what a Join needs to confirm itself for a wired caller (ADR 0050).
// With any field missing no caller counts as wired and every Join waits for the user.
type WiredJoin struct {
	Ports device.BridgePortReader
	Links device.NetLinkReader
	// RouteSource is the address the kernel would answer the caller from.
	RouteSource func(netip.Addr) (netip.Addr, error)
	Txns        Confirmer
}

func (w WiredJoin) complete() bool {
	return w.Ports != nil && w.Links != nil && w.RouteSource != nil && w.Txns != nil
}

// callerWired is true only on positive proof that ip reaches the router through an Ethernet
// port of a LAN bridge. Being on no AP's station list is not enough: a device behind a WDS
// station or a mesh link is on none either.
func (s *Service) callerWired(ctx context.Context, ip netip.Addr) bool {
	if !s.join.Wired.complete() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, wiredProofBudget)
	defer cancel()
	ip = ip.Unmap()
	wireless, err := s.join.UCI.Show(ctx, "wireless")
	if err != nil {
		return false
	}
	if classifyCaller(ctx, s.join.Ubus, s.join.Neighbours, apNetworks(wireless), ip).Method != lockout.Ethernet {
		return false
	}
	raw, err := s.join.Neighbours.Neighbours(ctx)
	if err != nil {
		return false
	}
	neighbours, err := facts.ParseNeighJSON(raw)
	if err != nil {
		return false
	}
	i := slices.IndexFunc(neighbours, func(n facts.Neighbour) bool { return n.IP == ip })
	return i >= 0 && s.onEthernetPort(ctx, neighbours[i]) && s.answeredFrom(ctx, neighbours[i])
}

// onEthernetPort: every bridge port the caller's MAC was learned on is an Ethernet netdev.
func (s *Service) onEthernetPort(ctx context.Context, n facts.Neighbour) bool {
	learned, err := s.join.Wired.Ports.BridgePorts(ctx, n.Dev)
	if err != nil {
		return false
	}
	links, err := s.join.Wired.Links.NetLinks(ctx)
	if err != nil {
		return false
	}
	ports := learned[n.MAC]
	return len(ports) > 0 && !slices.ContainsFunc(ports, func(port string) bool {
		return !slices.ContainsFunc(links, func(l device.NetLink) bool {
			return l.Name == port && facts.ClassifyMedium(l) == facts.MediumEthernet
		})
	})
}

// answeredFrom: the kernel still answers the caller from the bridge's own address, so no
// route the joined network brought takes the replies.
func (s *Service) answeredFrom(ctx context.Context, n facts.Neighbour) bool {
	source, err := s.join.Wired.RouteSource(n.IP)
	if err != nil {
		return false
	}
	raw, err := s.join.Ubus.Call(ctx, "network.interface", "dump", nil)
	if err != nil {
		return false
	}
	ifaces, err := facts.ParseInterfaceDump(raw)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(ifaces, func(i facts.Interface) bool {
		return i.L3Device == n.Dev && slices.ContainsFunc(i.IPv4, func(p netip.Prefix) bool { return p.Addr() == source })
	})
}

// keep confirms a Join whose probe passed. An error without a state proves neither outcome,
// so the last known one is returned. It does not promise a rollback: Confirm may have created
// the claim file before it failed, and the watchdog restores nothing once that file exists.
func (s *Service) keep(st txn.Status) txn.Status {
	done, err := s.join.Wired.Txns.Confirm(st.ID)
	if err != nil {
		slog.Warn("wifi join not kept automatically", "transaction", st.ID, "err", err)
		if done.ID == "" {
			return st
		}
		return done
	}
	slog.Info("wifi join kept for a wired caller", "transaction", st.ID)
	return done
}
