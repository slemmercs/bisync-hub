package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/profiles"
	"github.com/slemmercs/rclone-bisync/internal/selfcheck"
)

func (s *Server) selfCheckOptions(cfg *config.Config, offline bool) selfcheck.Options {
	var profs []*profiles.Profile
	if s.ProfileService != nil {
		profs = s.ProfileService.List(false)
	}
	opts := selfcheck.Options{
		Config:   cfg,
		Profiles: profs,
		Version:  s.Version,
		Offline:  offline,
	}
	if s.Container != nil && s.Container.Client != nil {
		opts.ProbeClient = s.Container.Client
	}
	if s.TelemetryService != nil {
		opts.DaemonPing = func(ctx context.Context) error {
			health := s.TelemetryService.GetDaemonHealth(ctx)
			statusStr, _ := health["status"].(string)
			if statusStr != "healthy" {
				errMsg, _ := health["error"].(string)
				if errMsg == "" {
					errMsg = "daemon status: " + statusStr
				}
				return fmt.Errorf("%s", errMsg)
			}
			return nil
		}
	}
	return opts
}

func (s *Server) runSelfCheckReport(ctx context.Context, offline bool) models.SelfCheckReport {
	cfg := s.currentConfig()
	return selfcheck.Run(ctx, s.selfCheckOptions(cfg, offline))
}

// handleSelfCheck serves GET /api/selfcheck, running read-only doctor checks and returning SelfCheckReport JSON.
func (s *Server) handleSelfCheck(w http.ResponseWriter, r *http.Request) {
	offline := r.URL.Query().Get("offline") == "true"
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	report := s.runSelfCheckReport(ctx, offline)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, report)
}

// handleSelfCheckExport serves POST /api/selfcheck/export, returning a redacted diagnostic zip bundle.
func (s *Server) handleSelfCheckExport(w http.ResponseWriter, r *http.Request) {
	if !s.selfCheckBusy.CompareAndSwap(false, true) {
		writeJSONError(w, http.StatusTooManyRequests, "diagnostic bundle export already in progress")
		return
	}
	defer s.selfCheckBusy.Store(false)

	offline := r.URL.Query().Get("offline") == "true"
	cfg := s.currentConfig()
	if cfg == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "server configuration unavailable")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	opts := s.selfCheckOptions(cfg, offline)
	report := selfcheck.Run(ctx, opts)

	bundleBytes, err := selfcheck.BuildDiagnosticBundle(selfcheck.BundleOptions{
		Report:   report,
		Config:   cfg,
		Profiles: opts.Profiles,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to build diagnostic bundle")
		return
	}

	filename := fmt.Sprintf("bisync-hub-diagnostics-%s.zip", time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(bundleBytes)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(bundleBytes)
}
