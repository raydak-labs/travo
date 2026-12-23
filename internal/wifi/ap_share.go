package wifi

import (
	"context"
	"errors"
	"slices"

	"github.com/raydak-labs/travo/internal/device"
)

// ErrNoSharedKey: the access point has no one password to pass on (WPA Enterprise, OWE, WEP).
var ErrNoSharedKey = errors.New("access point has no shared key")

// APShare is what a device needs to join one access point (ADR 0053). It carries the key:
// only the session-only share route may return it.
type APShare struct {
	SSID   string `json:"ssid"`
	Key    string `json:"key" doc:"WPA key; empty for an open network"`
	Hidden bool   `json:"hidden" doc:"The network does not broadcast its name"`
}

// ShareAP reads the join data of one configured access point, the guest network included.
func (s *Service) ShareAP(ctx context.Context, section string) (APShare, error) {
	if s.join == nil {
		return APShare{}, ErrUnavailable
	}
	wireless, err := s.join.UCI.Show(ctx, "wireless")
	if err != nil {
		return APShare{}, ErrUnavailable
	}
	at := slices.IndexFunc(wireless, func(it device.Section) bool { return it.Name == section && isAP(it) })
	if at < 0 {
		return APShare{}, ErrAPNotFound
	}
	options := wireless[at].Options
	share := APShare{SSID: options["ssid"], Hidden: options["hidden"] == "1"}
	switch configuredSecurity(options["encryption"]) {
	case "open":
		return share, nil
	case "other":
		return APShare{}, ErrNoSharedKey
	}
	if share.Key = options["key"]; share.Key == "" {
		return APShare{}, ErrNoSharedKey
	}
	return share, nil
}
