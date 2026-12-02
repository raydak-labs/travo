package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/raydak-labs/travo/internal/failover"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/uplinkpriority"
)

// UplinkPriority reads and updates the uplink priority order (internal/uplinkpriority).
type UplinkPriority interface {
	Get(context.Context) (uplinkpriority.Priority, error)
	Set(context.Context, []string) (txn.Status, error)
}

type uplinkPriorityOutput struct {
	Body uplinkpriority.Priority
}

type uplinkPriorityInput struct {
	Body uplinkpriority.Priority
}

func (s *server) registerUplinkPriority(a huma.API) {
	register(s, false, op("getUplinkPriority", http.MethodGet, "/api/v1/uplinks/priority", "Configured uplink priority order", "uplinks", 503), a, s.getUplinkPriority)
	put := op("setUplinkPriority", http.MethodPut, "/api/v1/uplinks/priority", "Set uplink priority order (guarded transaction)", "uplinks", 400, 409, 503)
	put.DefaultStatus = http.StatusAccepted
	put.MaxBodyBytes = 1024
	register(s, false, put, a, s.setUplinkPriority)
}

func (s *server) getUplinkPriority(ctx context.Context, _ *struct{}) (*uplinkPriorityOutput, error) {
	if s.UplinkPriority == nil {
		return nil, uplinkPriorityUnavailable()
	}
	p, err := s.UplinkPriority.Get(ctx)
	if err != nil {
		return nil, uplinkPriorityUnavailable()
	}
	return &uplinkPriorityOutput{Body: p}, nil
}

func (s *server) setUplinkPriority(ctx context.Context, in *uplinkPriorityInput) (*txnOutput, error) {
	if s.UplinkPriority == nil {
		return nil, uplinkPriorityUnavailable()
	}
	if err := uplinkpriority.Validate(in.Body.Order); err != nil {
		return nil, fail(http.StatusBadRequest, "validation", err.Error())
	}
	st, err := s.UplinkPriority.Set(ctx, in.Body.Order)
	if st.ID != "" {
		switch st.State {
		case txn.Pending, txn.RolledBack, txn.Restoring, txn.RollbackFailed:
			out := txnResponse(st)
			var pe *failover.ProbeError
			if st.State == txn.RolledBack && errors.As(err, &pe) {
				out.Body.Reason, out.Body.Detail = string(pe.Check), pe.Err.Error()
			}
			return out, nil
		}
	}
	switch {
	case errors.Is(err, uplinkpriority.ErrInvalid):
		return nil, fail(http.StatusBadRequest, "validation", uplinkpriority.ErrInvalid.Error())
	case errors.Is(err, txn.ErrNoChanges):
		return nil, fail(http.StatusConflict, "uplink_priority_no_change", "Uplink priority already uses this order")
	case errors.Is(err, txn.ErrActive):
		return nil, fail(http.StatusConflict, "transaction_pending", "A transaction is already pending")
	case errors.Is(err, failover.ErrConflict):
		return nil, fail(http.StatusConflict, "failover_conflict", failover.ErrConflict.Error())
	default:
		return nil, fail(http.StatusServiceUnavailable, "uplink_priority_failed", "Uplink priority could not be updated")
	}
}

func uplinkPriorityUnavailable() error {
	return fail(http.StatusServiceUnavailable, "uplink_priority_unavailable", uplinkpriority.ErrUnavailable.Error())
}
