package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/failover"
	"github.com/raydak-labs/travo/internal/txn"
)

type failoverFake struct {
	st         failover.Status
	err        error
	tx         txn.Status
	enableErr  error
	disableErr error
	uplinks    []string
	disabled   int
}

func (f *failoverFake) Status(context.Context) (failover.Status, error) { return f.st, f.err }
func (f *failoverFake) Enable(_ context.Context, u []string) (txn.Status, error) {
	f.uplinks = u
	return f.tx, f.enableErr
}
func (f *failoverFake) Disable(context.Context) error { f.disabled++; return f.disableErr }

func TestFailoverRoutes(t *testing.T) {
	fake := &failoverFake{st: failover.Status{Settings: failover.Settings{Uplinks: []string{"wan", "wwan"}}, States: []failover.UplinkState{}, Warnings: []failover.Warning{}}}
	e := newEnvWithDashboard(t, nil, nil, nil, func(d *Deps) { d.Failover = fake })
	cookie, csrf := e.login()
	got := e.do(req{path: "/api/v1/failover", cookie: cookie})
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"uplinks":["wan","wwan"]`) {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	post := func(body string) *httptest.ResponseRecorder {
		return e.do(req{method: "POST", path: "/api/v1/failover", body: body, cookie: cookie, csrf: csrf})
	}
	for _, bad := range []string{`{"uplinks":["wan"]}`, `{"uplinks":["wan","lan"]}`, `{"uplinks":["wan","wwan"],"x":1}`} {
		if got := post(bad); got.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, got.Code, got.Body)
		}
	}
	fake.tx = txn.Status{ID: "0123456789abcdef", Started: time.Unix(0, 0).UTC(), Summary: "Enable failover", WindowSeconds: 60, State: txn.Pending}
	if got := post(`{"uplinks":["wwan","wan"]}`); got.Code != http.StatusAccepted || !slices.Equal(fake.uplinks, []string{"wwan", "wan"}) {
		t.Fatalf("%d %s %v", got.Code, got.Body, fake.uplinks)
	}
	// A rollback names the failed probe check (#277).
	fake.tx.State = txn.RolledBack
	fake.enableErr = fmt.Errorf("%w: %w", txn.ErrProbeFailed, &failover.ProbeError{Check: failover.CheckHook, Err: errors.New(`mwan3 mangle hook "-A OUTPUT -j mwan3_hook" missing`)})
	if got := post(`{"uplinks":["wan","usbtether"]}`); got.Code != http.StatusAccepted ||
		!strings.Contains(got.Body.String(), `"reason":"hook","detail":"mwan3 mangle hook`) {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	// The restored settings are not the whole story when Tailscale stayed down (#418).
	fake.enableErr = errors.Join(fake.enableErr, failover.ErrTailscaleDown)
	if got := post(`{"uplinks":["wan","usbtether"]}`); !strings.Contains(got.Body.String(), "tailscaled did not start again") {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	fake.tx = txn.Status{}
	for err, code := range map[error]string{
		failover.ErrOffline:            "failover_offline",
		failover.ErrConflict:           "failover_conflict",
		failover.ErrTailscale:          "failover_tailscale_conflict",
		failover.ErrExitNode:           "failover_exit_node_conflict",
		failover.ErrNoSpace:            "failover_no_space",
		failover.ErrMangleIncompatible: "failover_mangle_incompatible",
		failover.ErrSameSubnet:         "failover_same_subnet",
		failover.ErrSameMetric:         "failover_same_metric",
		failover.ErrInvalid:            "validation",
		txn.ErrActive:                  "transaction_pending",
		txn.ErrNoChanges:               "failover_no_change",
		errors.New("apk"):              "failover_failed",
	} {
		fake.enableErr = err
		if got := post(`{"uplinks":["wan","wwan"]}`); errCode(t, got) != code {
			t.Fatalf("%v: %d %s", err, got.Code, got.Body)
		}
	}
	del := func() *httptest.ResponseRecorder {
		return e.do(req{method: "DELETE", path: "/api/v1/failover", cookie: cookie, csrf: csrf})
	}
	if got := del(); got.Code != http.StatusOK || fake.disabled != 1 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	fake.disableErr = failover.ErrBusy
	if got := del(); errCode(t, got) != "failover_busy" {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	fake.err = errors.New("uci")
	if got := e.do(req{path: "/api/v1/failover", cookie: cookie}); errCode(t, got) != "failover_unavailable" {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
}
