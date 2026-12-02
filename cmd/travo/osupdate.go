package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/raydak-labs/travo/internal/api"
	"github.com/raydak-labs/travo/internal/app"
	"github.com/raydak-labs/travo/internal/auth"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/lifecycle"
	"github.com/raydak-labs/travo/internal/osupdate"
	"github.com/raydak-labs/travo/internal/updateapply"
	"github.com/raydak-labs/travo/internal/updatecheck"
	"github.com/raydak-labs/travo/internal/updatestage"
	"github.com/raydak-labs/travo/internal/version"
	"github.com/raydak-labs/travo/packaging"
)

type updateServices struct {
	check api.UpdateChecker
	stage api.UpdateStager
	apply api.UpdateApplier
	close func()
}

func startUpdates(ctx context.Context, deps app.Deps, workers *lifecycle.Group, clock auth.SystemClock, useMock bool, releaseSource string) updateServices {
	if useMock {
		releaseSource = "off"
	}
	updates := updatecheck.New(ctx, releaseSource, version.Version, filepath.Join(deps.Paths.State, "update-check.json"), clock.Now, http.DefaultTransport)
	out := updateServices{check: updates, close: func() {}}
	var stageLease updateapply.Stage
	if verifier, ok := deps.Device.(device.ReleaseVerifier); ok && runtime.GOOS == "linux" && runtime.GOARCH == "arm64" && os.Geteuid() == 0 && releaseSource != "off" {
		stage, err := updatestage.Open(ctx, updatestage.Root, releaseSource, packaging.UpdatePublicKey, updatestage.ReleaseClient(), verifier, updates.EligibleVersion, clock.Now)
		if err != nil {
			slog.Warn("release staging unavailable", "err", err)
		} else {
			out.stage = stage
			stageLease = stage
			out.close = func() {
				if err := stage.Close(); err != nil {
					slog.Warn("release staging cleanup", "err", err)
				}
			}
			workers.Go("release-stage-expiry", lifecycle.Every(time.Minute, func(context.Context) { stage.Sweep() }))
		}
	}
	if router, ok := deps.Device.(updateapply.Router); ok && !useMock && runtime.GOOS == "linux" && runtime.GOARCH == "arm64" && os.Geteuid() == 0 {
		svc := updateapply.New(deps.Guards, router, stageLease, version.Version)
		out.apply = svc
		if _, err := svc.Recover(); err != nil && !errors.Is(err, updateapply.ErrBusy) {
			slog.Warn("update recovery", "err", err)
		}
	}
	return out
}

// newOpenWrtUpdates wires the report-only OpenWrt check; mock mode answers the captured index.
func newOpenWrtUpdates(deps app.Deps) api.OpenWrtUpdates {
	pkgs, ok := deps.Packages.(osupdate.Packages)
	if !ok {
		return nil
	}
	s := &osupdate.Service{Ubus: deps.Device, Routes: deps.Device, Packages: pkgs, Now: time.Now,
		Fetch: osupdate.HTTPFetch(&http.Client{Timeout: 15 * time.Second})}
	if deps.Mock {
		s.Fetch = func(context.Context, string) ([]byte, error) { return mock.VersionsIndex, nil }
	}
	return s
}
