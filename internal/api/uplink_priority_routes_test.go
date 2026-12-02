package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/failover"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/uplinkpriority"
)

type uplinkPriorityFake struct {
	prio   uplinkpriority.Priority
	getErr error
	tx     txn.Status
	setErr error
	got    []string
}

func (f *uplinkPriorityFake) Get(context.Context) (uplinkpriority.Priority, error) {
	return f.prio, f.getErr
}

func (f *uplinkPriorityFake) Set(_ context.Context, order []string) (txn.Status, error) {
	f.got = order
	return f.tx, f.setErr
}

func TestUplinkPriorityRoutes(t *testing.T) {
	fake := &uplinkPriorityFake{prio: uplinkpriority.Priority{Order: []string{"wan", "wwan", "usbtether"}}}
	e := newEnvWithDashboard(t, nil, nil, nil, func(d *Deps) { d.UplinkPriority = fake })
	cookie, csrf := e.login()

	got := e.do(req{path: "/api/v1/uplinks/priority", cookie: cookie})
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"order":["wan","wwan","usbtether"]`) {
		t.Fatalf("GET: %d %s", got.Code, got.Body)
	}

	put := func(body string) *httptest.ResponseRecorder {
		return e.do(req{method: http.MethodPut, path: "/api/v1/uplinks/priority", body: body, cookie: cookie, csrf: csrf})
	}
	for _, bad := range []string{
		`{"order":["wan","wwan"]}`,
		`{"order":["wan","wwan","lan"]}`,
		`{"order":["wan","wwan","usbtether"],"extra":1}`,
		`{"order":null}`,
	} {
		if rec := put(bad); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, rec.Code, rec.Body)
		}
	}
	if rec := put(`{"order":["wan","wan","wwan"]}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "validation" {
		t.Fatalf("duplicate: %d %s", rec.Code, rec.Body)
	}

	fake.tx = txn.Status{ID: "0123456789abcdef", Started: time.Unix(0, 0).UTC(), Summary: "Set uplink priority", WindowSeconds: 60, State: txn.Pending}
	if rec := put(`{"order":["wwan","wan","usbtether"]}`); rec.Code != http.StatusAccepted || !slices.Equal(fake.got, []string{"wwan", "wan", "usbtether"}) {
		t.Fatalf("PUT accepted: %d %s %v", rec.Code, rec.Body, fake.got)
	}

	fake.tx = txn.Status{}
	for err, code := range map[error]string{
		uplinkpriority.ErrInvalid: "validation",
		txn.ErrNoChanges:          "uplink_priority_no_change",
		txn.ErrActive:             "transaction_pending",
		failover.ErrConflict:      "failover_conflict",
		errors.New("uci"):         "uplink_priority_failed",
	} {
		fake.setErr = err
		if rec := put(`{"order":["wwan","wan","usbtether"]}`); errCode(t, rec) != code {
			t.Fatalf("%v: %d %s", err, rec.Code, rec.Body)
		}
	}

	fake.getErr = errors.New("uci")
	if rec := e.do(req{path: "/api/v1/uplinks/priority", cookie: cookie}); errCode(t, rec) != "uplink_priority_unavailable" {
		t.Fatalf("GET err: %d %s", rec.Code, rec.Body)
	}
}
