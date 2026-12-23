package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/raydak-labs/travo/internal/wifi"
)

type shareAPInput struct {
	Section string `path:"section" doc:"UCI wifi-iface section of the access point"`
}

type shareAPOutput struct{ Body wifi.APShare }

// registerWiFiShare is session-only: the answer holds a WiFi password (invariants §3, ADR 0053).
func (s *server) registerWiFiShare(a huma.API) {
	registerSessionOnly(s, op("getWiFiAccessPointShare", http.MethodGet, "/api/v1/wifi/aps/{section}/share", "Name and key of one access point, to join another device", "wifi", 404, 409, 503), a, s.shareWiFiAP)
}

func (s *server) shareWiFiAP(ctx context.Context, in *shareAPInput) (*shareAPOutput, error) {
	if s.WiFiAPs == nil {
		return nil, wifiDeviceUnavailable()
	}
	share, err := s.WiFiAPs.ShareAP(ctx, in.Section)
	switch {
	case err == nil:
		return &shareAPOutput{Body: share}, nil
	case errors.Is(err, wifi.ErrAPNotFound):
		return nil, fail(http.StatusNotFound, "wifi_ap_not_found", "Access point not found")
	case errors.Is(err, wifi.ErrNoSharedKey):
		return nil, fail(http.StatusConflict, "wifi_no_shared_key", "The access point has no shared key")
	default:
		return nil, wifiFailure(err)
	}
}
