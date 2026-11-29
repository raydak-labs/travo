package api

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"path/filepath"
	"testing"

	"github.com/raydak-labs/travo/internal/apitokens"
	"github.com/raydak-labs/travo/internal/lockout"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/wifi"
)

const disconnectPath = "/api/v1/wifi/uplink/disconnect"

type disconnectFunc func(context.Context, wifi.DisconnectRequest) (txn.Status, error)

func (f disconnectFunc) Disconnect(ctx context.Context, req wifi.DisconnectRequest) (txn.Status, error) {
	return f(ctx, req)
}

func TestWiFiDisconnectRoute(t *testing.T) {
	var calls int
	var got wifi.DisconnectRequest
	var status txn.Status
	var replyErr error
	disconnect := disconnectFunc(func(_ context.Context, r wifi.DisconnectRequest) (txn.Status, error) {
		calls++
		got = r
		return status, replyErr
	})
	e := newEnvWithDashboard(t, nil, nil, nil, func(d *Deps) { d.WiFiDisconnect = disconnect })
	request := req{method: http.MethodPost, path: disconnectPath}
	if rec := e.do(request); rec.Code != 401 {
		t.Fatal(rec.Code)
	}
	cookie, csrf := e.login()
	request.cookie = cookie
	if rec := e.do(request); rec.Code != 403 {
		t.Fatal(rec.Code)
	}
	request.csrf = csrf
	for _, body := range []string{`{"acknowledge_lockout":true,"bogus":1}`, `{`, `{"acknowledge_lockout":"yes"}`} {
		request.body = body
		if rec := e.do(request); rec.Code != 400 {
			t.Fatal(body, rec.Code, rec.Body)
		}
	}
	if calls != 0 {
		t.Fatal(calls)
	}
	for body, acknowledge := range map[string]bool{"": false, `{}`: false, `{"acknowledge_lockout":true}`: true} {
		request.body, got = body, wifi.DisconnectRequest{}
		status, replyErr = txn.Status{State: txn.Pending}, nil
		rec := e.do(request)
		if rec.Code != 202 || bodyField(t, rec, "state") != string(txn.Pending) {
			t.Fatal(body, rec.Code, rec.Body)
		}
		if got.Acknowledge != acknowledge || got.Caller != netip.MustParseAddr("192.168.1.50") {
			t.Fatalf("%q delivered %+v", body, got)
		}
	}
	request.body = ""
	for _, tc := range []struct {
		err   error
		state txn.State
		http  int
		code  string
	}{
		{txn.ErrProbeFailed, txn.RolledBack, 202, ""},
		{txn.ErrProbeFailed, txn.Restoring, 202, ""},
		{txn.ErrProbeFailed, txn.RollbackFailed, 202, ""},
		{wifi.ErrNoUplink, "", 409, "wifi_no_uplink"},
		{lockout.ErrLockoutRisk, "", 409, "wifi_lockout_risk"},
		{wifi.ErrTransactionPending, "", 409, "transaction_pending"},
		{txn.ErrNoChanges, "", 409, "wifi_no_change"},
		{wifi.ErrUnavailable, "", 503, "wifi_unavailable"},
		{errors.New("other"), "", 503, "wifi_unavailable"},
	} {
		status = txn.Status{State: tc.state}
		if tc.state != "" {
			status.Meta.ID = "1234567890abcdef"
		}
		replyErr = tc.err
		rec := e.do(request)
		if rec.Code != tc.http {
			t.Fatal(tc.err, rec.Code, rec.Body)
		}
		if tc.code != "" && errCode(t, rec) != tc.code {
			t.Fatal(tc.err, rec.Body)
		}
		if tc.state != "" && bodyField(t, rec, "state") != string(tc.state) {
			t.Fatal(tc.err, rec.Body)
		}
	}
}

func TestWiFiDisconnectUnavailable(t *testing.T) {
	e := newEnvWithDashboard(t, nil, nil, nil)
	cookie, csrf := e.login()
	rec := e.do(req{method: http.MethodPost, path: disconnectPath, cookie: cookie, csrf: csrf})
	if rec.Code != 503 || errCode(t, rec) != "device_unavailable" {
		t.Fatal(rec.Code, rec.Body)
	}
}

func TestWiFiDisconnectTokenScope(t *testing.T) {
	var calls int
	disconnect := disconnectFunc(func(context.Context, wifi.DisconnectRequest) (txn.Status, error) {
		calls++
		return txn.Status{State: txn.Pending}, nil
	})
	store := apitokens.New(filepath.Join(t.TempDir(), "api-tokens.json"))
	e := newEnvWithDashboard(t, nil, nil, nil, func(d *Deps) { d.Tokens = store; d.WiFiDisconnect = disconnect })
	_, read := e.mint("read")
	rec := e.do(req{method: http.MethodPost, path: disconnectPath, auth: "Bearer " + read})
	if rec.Code != 403 || errCode(t, rec) != "insufficient_scope" || calls != 0 {
		t.Fatal(rec.Code, rec.Body, calls)
	}
	_, admin := e.mint("admin")
	if rec := e.do(req{method: http.MethodPost, path: disconnectPath, auth: "Bearer " + admin}); rec.Code != 202 || calls != 1 {
		t.Fatal(rec.Code, rec.Body, calls)
	}
}
