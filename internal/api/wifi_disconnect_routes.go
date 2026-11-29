package api

import (
	"context"
	"errors"
	"net/http"
	"net/netip"

	"github.com/danielgtaylor/huma/v2"

	"github.com/raydak-labs/travo/internal/lockout"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/wifi"
)

type disconnectWiFiInput struct {
	Body *struct {
		AcknowledgeLockout bool `json:"acknowledge_lockout,omitempty" doc:"Disconnect even if the caller arrives via the uplink or an access point shares its radio"`
	} `required:"false"`
}

func (s *server) registerWiFiDisconnect(a huma.API) {
	o := op("disconnectWiFiUplink", http.MethodPost, "/api/v1/wifi/uplink/disconnect",
		"Disconnect the WiFi uplink and restore displaced access points (guarded transaction)", "wifi", 400, 409, 503)
	o.DefaultStatus = http.StatusAccepted
	o.MaxBodyBytes = 1024
	register(s, false, o, a, s.disconnectWiFi)
}

func (s *server) disconnectWiFi(ctx context.Context, in *disconnectWiFiInput) (*txnOutput, error) {
	if s.WiFiDisconnect == nil {
		return nil, wifiDeviceUnavailable()
	}
	req := wifi.DisconnectRequest{}
	req.Caller, _ = netip.ParseAddr(infoOf(ctx).ip)
	if in.Body != nil {
		req.Acknowledge = in.Body.AcknowledgeLockout
	}
	return disconnectResult(s.WiFiDisconnect.Disconnect(ctx, req))
}

// disconnectResult maps a disconnect outcome. A returned rolled-back transaction is
// authoritative and answers 202 even with an error.
func disconnectResult(st txn.Status, err error) (*txnOutput, error) {
	if err == nil || (st.ID != "" && (st.State == txn.RolledBack || st.State == txn.Restoring || st.State == txn.RollbackFailed)) {
		return txnResponse(st), nil
	}
	switch {
	case errors.Is(err, wifi.ErrNoUplink):
		return nil, fail(http.StatusConflict, "wifi_no_uplink", "No uplink is configured")
	case errors.Is(err, lockout.ErrLockoutRisk):
		return nil, fail(http.StatusConflict, "wifi_lockout_risk", "Change would disconnect the caller")
	case errors.Is(err, wifi.ErrTransactionPending):
		return nil, fail(http.StatusConflict, "transaction_pending", "A transaction is already pending")
	case errors.Is(err, txn.ErrNoChanges):
		return nil, fail(http.StatusConflict, "wifi_no_change", "WiFi configuration is unchanged")
	default:
		return nil, wifiFailure(err)
	}
}
