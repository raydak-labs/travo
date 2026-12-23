package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/wifiprofiles"
)

type txnBody struct {
	ID            string    `json:"id"`
	State         string    `json:"state" enum:"pending,confirmed,rolled_back,restoring,rollback_failed"`
	Summary       string    `json:"summary"`
	Configs       []string  `json:"configs"`
	Started       time.Time `json:"started"`
	WindowSeconds int       `json:"window_seconds" doc:"Confirm window, counted from when the change was armed"`
	// Reason and Detail: why the apply probe rolled the change back, where the feature names it.
	Reason string `json:"reason,omitempty" enum:"config,service,tracking,hook,first_rule,policy_mark,route_rules,tailscale,outbound" doc:"Apply-probe check that failed (rolled_back only)"`
	Detail string `json:"detail,omitempty" doc:"The failed check's own message (rolled_back only)"`
	// SavedUplink is set on the one answer that reports a WiFi join as kept.
	SavedUplink wifiprofiles.SaveResult `json:"saved_uplink,omitempty" enum:"saved,limit,failed" doc:"What happened to the credentials of a kept WiFi join (confirmed only): saved, saved list full, or not stored"`
}

type txnOutput struct{ Body txnBody }

type txnInput struct {
	ID string `path:"id" pattern:"^[0-9a-f]{16}$" doc:"Transaction id"`
}

func (s *server) registerTxn(a huma.API) {
	register(s, false, op("getTransaction", http.MethodGet, "/api/v1/transactions/{id}", "Transaction status", "transactions", 404), a, s.txnCall(s.Txns.Get))
	register(s, false, op("confirmTransaction", http.MethodPost, "/api/v1/transactions/{id}/confirm", "Keep the applied change", "transactions", 404, 409), a, s.txnCall(s.Txns.Confirm))
	register(s, false, op("rollbackTransaction", http.MethodPost, "/api/v1/transactions/{id}/rollback", "Undo the applied change now", "transactions", 404, 409), a, s.txnCall(s.Txns.Rollback))
}

func (s *server) txnCall(f func(string) (txn.Status, error)) func(context.Context, *txnInput) (*txnOutput, error) {
	return func(_ context.Context, in *txnInput) (*txnOutput, error) {
		st, err := f(in.ID)
		var saved wifiprofiles.SaveResult
		if s.WiFiProfiles != nil {
			saved = s.WiFiProfiles.Settled(st)
		}
		switch {
		case errors.Is(err, txn.ErrNotFound):
			return nil, fail(http.StatusNotFound, "not_found", "no such transaction")
		case errors.Is(err, txn.ErrClosed):
			return nil, fail(http.StatusConflict, "closed", "transaction already finished")
		case err != nil && (st.State == txn.RollbackFailed || st.State == txn.Restoring):
			return nil, fail(http.StatusConflict, string(st.State), "rollback has not completed; the guard stays until it does")
		case err != nil:
			return nil, fail(http.StatusServiceUnavailable, "txn_unavailable", "transaction state unavailable")
		}
		out := txnResponse(st)
		out.Body.SavedUplink = saved
		return out, nil
	}
}

func txnResponse(st txn.Status) *txnOutput {
	cfgs := st.Configs
	if cfgs == nil {
		cfgs = []string{}
	}
	return &txnOutput{txnBody{ID: st.ID, State: string(st.State), Summary: st.Summary,
		Configs: cfgs, Started: st.Started, WindowSeconds: st.WindowSeconds}}
}

// txnOutcome answers 202 when st carries an authoritative transaction state, even alongside an error.
func txnOutcome(st txn.Status) (*txnOutput, bool) {
	if st.ID == "" {
		return nil, false
	}
	switch st.State {
	case txn.Pending, txn.RolledBack, txn.Restoring, txn.RollbackFailed:
		return txnResponse(st), true
	}
	return nil, false
}

func txnActiveError(err error) error {
	if errors.Is(err, txn.ErrActive) {
		return fail(http.StatusConflict, "transaction_pending", "A transaction is already pending")
	}
	return nil
}

func commonTxnError(err error) error {
	if ce := txnActiveError(err); ce != nil {
		return ce
	}
	if errors.Is(err, txn.ErrForeignStaged) {
		return fail(http.StatusConflict, "uci_busy", "another change is staged; try again")
	}
	return nil
}
