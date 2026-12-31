package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/core/pathguard"
	"github.com/slemmercs/bisync-hub/internal/models"
)

const maxRemoteTargetDepth = 8

func remotePathPolicy(cfg *config.Config) (protectedDirs, allowedRoots []string) {
	if cfg == nil {
		return pathguard.ProtectedDirsFromConfig("", "", "", ""), nil
	}
	return pathguard.ProtectedDirsFromConfig(
		cfg.RcloneConfigFile,
		cfg.AuditDBPath,
		cfg.ProfilesFile,
		cfg.SecretsFile,
	), cfg.AllowedLocalRoots
}

// validateRemoteTargetPathPolicy rejects inline backend connection strings (e.g. ":local:/..."),
// enforces ProtectedDirs and ALLOWED_LOCAL_ROOTS on local filesystem paths, and follows
// chained virtual/alias remote definitions via GetRemoteConfig with cycle protection.
func validateRemoteTargetPathPolicy(ctx context.Context, cfg *config.Config, c *client.RcloneClient, target string) error {
	protectedDirs, allowedRoots := remotePathPolicy(cfg)
	visited := make(map[string]bool)
	return validateRemoteTargetRecursive(ctx, c, target, protectedDirs, allowedRoots, visited, 0)
}

func validateRemoteTargetRecursive(
	ctx context.Context,
	c *client.RcloneClient,
	target string,
	protectedDirs, allowedRoots []string,
	visited map[string]bool,
	depth int,
) error {
	raw := strings.TrimSpace(target)
	if raw == "" {
		return nil
	}
	if depth > maxRemoteTargetDepth {
		return fmt.Errorf("remote target chain exceeds maximum depth (%d)", maxRemoteTargetDepth)
	}
	if strings.HasPrefix(raw, ":") {
		return fmt.Errorf("inline backend connection string %q is forbidden", raw)
	}
	if strings.EqualFold(raw, "local") || strings.EqualFold(raw, "local:") {
		return fmt.Errorf("targeting local backend %q via virtual or alias remote is forbidden", raw)
	}
	if strings.HasPrefix(strings.ToLower(raw), "local:") {
		localPath := strings.TrimSpace(raw[len("local:"):])
		if localPath == "" {
			return fmt.Errorf("targeting local backend %q via virtual or alias remote is forbidden", raw)
		}
		return pathguard.ValidateLocalPathPolicy(localPath, protectedDirs, allowedRoots)
	}
	if pathguard.IsLocalFs(raw) {
		return pathguard.ValidateLocalPathPolicy(raw, protectedDirs, allowedRoots)
	}

	if c == nil {
		return nil
	}

	colonIdx := strings.IndexByte(raw, ':')
	if colonIdx <= 0 {
		return nil
	}
	remoteName := strings.TrimSpace(raw[:colonIdx])
	if remoteName == "" || visited[strings.ToLower(remoteName)] {
		return nil
	}
	visited[strings.ToLower(remoteName)] = true

	rcfg := c.GetRemoteConfig(ctx, remoteName)
	if rcfg == nil {
		return nil
	}
	rtype, _ := rcfg["type"].(string)
	rtype = strings.ToLower(strings.TrimSpace(rtype))

	switch rtype {
	case "local":
		return fmt.Errorf("target remote %q uses disallowed local backend type", remoteName)
	case "alias", "crypt", "hasher", "compress", "chunker", "cache":
		if nested, ok := rcfg["remote"].(string); ok && strings.TrimSpace(nested) != "" {
			return validateRemoteTargetRecursive(ctx, c, nested, protectedDirs, allowedRoots, visited, depth+1)
		}
	case "union", "combine":
		if upstreams, ok := rcfg["upstreams"].(string); ok {
			for _, u := range strings.Fields(upstreams) {
				if err := validateRemoteTargetRecursive(ctx, c, u, protectedDirs, allowedRoots, visited, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateVirtualCreateParameters(ctx context.Context, cfg *config.Config, c *client.RcloneClient, cleanTypeLower string, params map[string]interface{}) error {
	if cleanTypeLower == "local" {
		return fmt.Errorf("creating remotes of type %q is disabled; use built-in local storage", cleanTypeLower)
	}
	if CategorizeProvider(cleanTypeLower) != models.CategoryVirtual {
		return nil
	}
	if params == nil {
		return nil
	}
	if rawTarget, ok := params["remote"].(string); ok && strings.TrimSpace(rawTarget) != "" {
		if err := validateRemoteTargetPathPolicy(ctx, cfg, c, rawTarget); err != nil {
			return fmt.Errorf("invalid %s target: %w", cleanTypeLower, err)
		}
	}
	if rawUpstreams, ok := params["upstreams"].(string); ok && strings.TrimSpace(rawUpstreams) != "" {
		for _, u := range strings.Fields(rawUpstreams) {
			if err := validateRemoteTargetPathPolicy(ctx, cfg, c, u); err != nil {
				return fmt.Errorf("invalid %s upstream: %w", cleanTypeLower, err)
			}
		}
	}
	return nil
}
