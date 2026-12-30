package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/profiles"
	"github.com/slemmercs/rclone-bisync/internal/selfcheck"
)

type selfCheckCLIOptions struct {
	EnvFile    string
	JSON       bool
	BundlePath string
	Offline    bool
	Timeout    time.Duration
}

func runSelfCheck(opts selfCheckCLIOptions) {
	code := runSelfCheckExec(opts, os.Stdout, os.Stderr, selfcheck.Run)
	if code != 0 {
		os.Exit(code)
	}
}

func runSelfCheckExec(
	opts selfCheckCLIOptions,
	stdout io.Writer,
	stderr io.Writer,
	runner func(context.Context, selfcheck.Options) models.SelfCheckReport,
) int {
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}

	cfg, err := config.LoadConfig(opts.EnvFile)
	if err != nil {
		fmt.Fprintf(stderr, "Failed to load configuration: %v\n", err)
		return 1
	}

	var profs []*profiles.Profile
	if cfg.ProfilesFile != "" {
		if _, statErr := os.Stat(cfg.ProfilesFile); statErr == nil {
			if store, err := profiles.NewStore(cfg.ProfilesFile, cfg.ProfilesHistoryFile); err == nil {
				profs = store.List(false)
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), opts.Timeout)
	defer cancel()

	report := runner(ctx, selfcheck.Options{
		Config:   cfg,
		Profiles: profs,
		Version:  Version,
		Offline:  opts.Offline,
	})

	if opts.BundlePath != "" {
		bundleBytes, err := selfcheck.BuildDiagnosticBundle(selfcheck.BundleOptions{
			Report:   report,
			Config:   cfg,
			Profiles: profs,
		})
		if err != nil {
			fmt.Fprintf(stderr, "Failed to build diagnostic bundle: %v\n", err)
			return 1
		}
		if err := selfcheck.WriteBundleAtomic(opts.BundlePath, bundleBytes); err != nil {
			fmt.Fprintf(stderr, "Failed to write diagnostic bundle %s: %v\n", opts.BundlePath, err)
			return 1
		}
	}

	if opts.JSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "Failed to encode JSON report: %v\n", err)
			return 1
		}
	} else {
		printSelfCheckReport(stdout, report, opts.BundlePath)
	}

	if report.Status == models.SelfCheckStatusFail {
		return 1
	}
	return 0
}

func printSelfCheckReport(w io.Writer, report models.SelfCheckReport, bundlePath string) {
	fmt.Fprintf(w, "Bisync Hub Self-Check: %s (pass=%d warn=%d fail=%d)\n",
		report.Status, report.Summary.Pass, report.Summary.Warn, report.Summary.Fail)
	for _, item := range report.Checks {
		prefix := "[PASS]"
		switch item.Status {
		case models.SelfCheckStatusWarn:
			prefix = "[WARN]"
		case models.SelfCheckStatusFail:
			prefix = "[FAIL]"
		}
		fmt.Fprintf(w, "  %s %-28s %s\n", prefix, item.Name, item.Message)
		if item.Hint != "" && item.Status != models.SelfCheckStatusPass {
			fmt.Fprintf(w, "         -> %s\n", item.Hint)
		}
	}
	if bundlePath != "" {
		fmt.Fprintf(w, "\nDiagnostic bundle written to: %s\n", bundlePath)
	}
}
