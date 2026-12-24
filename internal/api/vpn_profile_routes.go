package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/raydak-labs/travo/internal/vpnprofiles"
)

const vpnImportOperation = "postVPNProfile"

type vpnImportInput struct {
	Body struct {
		Name   string `json:"name"`
		Config string `json:"config"`
	}
}
type vpnProfileID struct {
	ID string `path:"id" pattern:"^[0-9a-f]{32}$"`
}
type vpnListOutput struct{ Body vpnprofiles.List }
type vpnImportOutput struct{ Body vpnprofiles.Summary }

func (s *server) registerVPNProfiles(a huma.API) {
	const path = "/api/v1/vpn/profiles"
	register(s, false, op("getVPNProfiles", http.MethodGet, path, "List saved WireGuard profiles", "vpn", 503), a, s.listVPNProfiles)
	importOp := op(vpnImportOperation, http.MethodPost, path, "Import a WireGuard profile", "vpn", 400, 409, 413, 503)
	importOp.DefaultStatus = http.StatusCreated
	importOp.MaxBodyBytes = 512 << 10
	register(s, false, importOp, a, s.importVPNProfile)
	register(s, false, op("selectVPNProfile", http.MethodPost, path+"/{id}/select", "Select a WireGuard profile", "vpn", 400, 404, 503), a, s.selectVPNProfile)
	register(s, false, op("deleteVPNProfile", http.MethodDelete, path+"/{id}", "Delete a WireGuard profile", "vpn", 400, 404, 409, 503), a, s.deleteVPNProfile)
}
func vpnError(err error) error {
	switch {
	case errors.Is(err, vpnprofiles.ErrInvalid):
		return fail(400, "invalid_profile", "Invalid WireGuard profile")
	case errors.Is(err, vpnprofiles.ErrNotFound):
		return fail(404, "profile_not_found", "WireGuard profile not found")
	case errors.Is(err, vpnprofiles.ErrLimit):
		return fail(409, "profile_limit", "WireGuard profile limit reached")
	default:
		return fail(503, "profiles_unavailable", "WireGuard profiles are unavailable")
	}
}
func (s *server) listVPNProfiles(context.Context, *struct{}) (*vpnListOutput, error) {
	if s.VPNProfiles == nil {
		return nil, vpnError(vpnprofiles.ErrUnavailable)
	}
	list, err := s.VPNProfiles.List()
	if err != nil {
		return nil, vpnError(err)
	}
	return &vpnListOutput{Body: list}, nil
}
func (s *server) importVPNProfile(_ context.Context, in *vpnImportInput) (*vpnImportOutput, error) {
	if s.VPNProfiles == nil {
		return nil, vpnError(vpnprofiles.ErrUnavailable)
	}
	summary, err := s.VPNProfiles.Import(in.Body.Name, in.Body.Config)
	if err != nil {
		return nil, vpnError(err)
	}
	return &vpnImportOutput{Body: summary}, nil
}
func (s *server) selectVPNProfile(_ context.Context, in *vpnProfileID) (*vpnListOutput, error) {
	if s.VPNProfiles == nil {
		return nil, vpnError(vpnprofiles.ErrUnavailable)
	}
	list, err := s.VPNProfiles.Select(in.ID)
	if err != nil {
		return nil, vpnError(err)
	}
	return &vpnListOutput{Body: list}, nil
}

// deleteVPNProfile clears the tunnel's copy of the keys first: when that is refused or fails,
// the profile stays and the user can try again.
func (s *server) deleteVPNProfile(ctx context.Context, in *vpnProfileID) (*vpnListOutput, error) {
	if s.VPNProfiles == nil {
		return nil, vpnError(vpnprofiles.ErrUnavailable)
	}
	if s.VPNTunnel != nil {
		if err := s.VPNTunnel.Forget(ctx, in.ID); err != nil {
			if ce := commonTxnError(err); ce != nil {
				return nil, ce
			}
			slog.Warn("vpn profile keys not removed from wg0", "err", err)
			return nil, fail(503, "vpn_tunnel_unavailable", "The profile's keys could not be removed from the tunnel, so the profile was kept")
		}
	}
	list, err := s.VPNProfiles.Delete(in.ID)
	if err != nil {
		return nil, vpnError(err)
	}
	if s.VPNTunnel != nil {
		// The tunnel may have been switched off since the first look, which left the keys in place.
		if err := s.VPNTunnel.Forget(ctx, in.ID); err != nil {
			slog.Warn("vpn profile deleted while the tunnel changed; its keys may still be on wg0", "err", err)
		}
	}
	return &vpnListOutput{Body: list}, nil
}
