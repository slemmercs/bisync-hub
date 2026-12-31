package profiles

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/slemmercs/bisync-hub/internal/core/pathguard"
	"github.com/slemmercs/bisync-hub/internal/remoteauth"
)

// ErrDestinationCollision is returned when a one_way_copy profile targets the same
// destination as another active (non-archived) profile.
var ErrDestinationCollision = errors.New("destination collision with existing active profile")

// NormalizeDestinationKey returns a canonical key for a profile's remote target.
func NormalizeDestinationKey(p *Profile) string {
	if p == nil {
		return ""
	}
	remote := strings.ToLower(strings.TrimRight(strings.TrimSpace(p.Remote), ":"))
	path := strings.TrimSpace(p.RemotePath)
	if remote == "local" {
		if path != "" {
			if normalized, err := pathguard.NormalizePath(path); err == nil {
				path = normalized
			} else {
				path = filepath.Clean(path)
			}
		}
		return "local:" + path
	}
	path = strings.Trim(strings.ReplaceAll(path, "\\", "/"), "/")
	return remote + ":" + path
}

// splitDestinationKey splits a canonical key ("remote:path") into remote and slash-normalized path.
func splitDestinationKey(key string) (remote, path string) {
	idx := strings.IndexByte(key, ':')
	if idx == -1 {
		return key, ""
	}
	remote = key[:idx]
	path = key[idx+1:]
	if remote == "local" {
		p := filepath.ToSlash(path)
		if p == "/" {
			return remote, "/"
		}
		return remote, strings.TrimRight(p, "/")
	}
	return remote, strings.Trim(path, "/")
}

// isSubpathWithin returns (relativeSubpath, true) if child is strictly inside parent
// using clean '/' segment boundaries. An empty parent means the remote root.
func isSubpathWithin(parent, child string) (string, bool) {
	if parent == child {
		return "", false
	}
	if parent == "" {
		return child, child != ""
	}
	if parent == "/" {
		return strings.TrimPrefix(child, "/"), child != ""
	}
	prefix := parent + "/"
	if strings.HasPrefix(child, prefix) {
		return strings.TrimPrefix(child, prefix), true
	}
	return "", false
}

// isSubpathExcludedByPatterns reports whether the given relative folder subtree is
// excluded by at least one exclude pattern (root-anchored unless prefixed with "**/").
// Bare wildcards ("*", "**") are rejected so they cannot bypass collision checks.
func isSubpathExcludedByPatterns(rel string, patterns []string) bool {
	rel = strings.Trim(strings.ReplaceAll(rel, "\\", "/"), "/")
	if rel == "" {
		return false
	}
	segments := strings.Split(rel, "/")
	for _, raw := range patterns {
		pat := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
		if pat == "" {
			continue
		}
		unanchored := strings.HasPrefix(pat, "**/")
		pat = strings.TrimPrefix(strings.TrimPrefix(pat, "**/"), "/")
		patNoStar := strings.TrimSuffix(strings.TrimSuffix(pat, "/**"), "/")
		if patNoStar == "" || strings.Trim(patNoStar, "*?/") == "" {
			continue
		}
		maxStart := 0
		if unanchored {
			maxStart = len(segments) - 1
		}
		for start := 0; start <= maxStart; start++ {
			for end := start + 1; end <= len(segments); end++ {
				sub := strings.Join(segments[start:end], "/")
				if sub == patNoStar {
					return true
				}
				if matched, err := filepath.Match(patNoStar, sub); err == nil && matched {
					return true
				}
			}
		}
	}
	return false
}

// CheckDestinationCollision ensures no active profile overlaps another active profile's
// destination target on the same remote unless the nested subpath is excluded by the
// parent profile's ExcludePatterns.
func CheckDestinationCollision(candidate *Profile, existing []*Profile) error {
	if candidate == nil || candidate.Archived {
		return nil
	}
	candKey := NormalizeDestinationKey(candidate)
	if candKey == "" || candKey == ":" {
		return nil
	}
	candRemote, candPath := splitDestinationKey(candKey)
	for _, other := range existing {
		if other == nil || other.Archived || other.ID == candidate.ID {
			continue
		}
		otherKey := NormalizeDestinationKey(other)
		otherRemote, otherPath := splitDestinationKey(otherKey)
		if candRemote != otherRemote {
			continue
		}
		// For local remotes, an empty remote_path means "unset" rather than filesystem root "/".
		if candRemote == "local" && (candPath == "" || otherPath == "") {
			continue
		}
		if candPath == otherPath {
			if candidate.EffectiveEngineMode() == EngineModeOneWayCopy || other.EffectiveEngineMode() == EngineModeOneWayCopy {
				return fmt.Errorf("%w: target %q is already used by profile %q (%s)", ErrDestinationCollision, candKey, other.ID, other.EffectiveEngineMode())
			}
			continue
		}
		if rel, nested := isSubpathWithin(otherPath, candPath); nested {
			if !isSubpathExcludedByPatterns(rel, other.ExcludePatterns) {
				return fmt.Errorf("%w: target %q is inside profile %q (%s); exclude %q in profile %q to allow it",
					ErrDestinationCollision, candKey, other.ID, otherKey, rel+"/**", other.ID)
			}
			continue
		}
		if rel, nested := isSubpathWithin(candPath, otherPath); nested {
			if !isSubpathExcludedByPatterns(rel, candidate.ExcludePatterns) {
				return fmt.Errorf("%w: target %q encompasses profile %q (%s); exclude %q in this profile to allow it",
					ErrDestinationCollision, candKey, other.ID, otherKey, rel+"/**")
			}
		}
	}
	return nil
}

// IncompatibleRemoteTypes defines backend remote types that cannot be used as bisync targets (ADR-017).
var IncompatibleRemoteTypes = map[string]string{
	"union":   "composite union remotes do not support reliable bidirectional state tracking",
	"combine": "composite combine remotes do not support reliable bidirectional state tracking",
}

// RemoteConfigGetter is an optional extension for RemoteChecker to inspect remote backend types.
type RemoteConfigGetter interface {
	GetRemoteConfig(ctx context.Context, name string) map[string]interface{}
}

// ValidateRemote checks if a remote exists and ensures its backend type is compatible with bisync.
func ValidateRemote(ctx context.Context, checker RemoteChecker, remote string) error {
	cleanRemote := strings.TrimRight(strings.TrimSpace(remote), ":")
	if strings.EqualFold(cleanRemote, "local") || cleanRemote == "" {
		return nil
	}

	if err := remoteauth.ValidateRemoteName(cleanRemote); err != nil {
		return fmt.Errorf("invalid remote name: %w", err)
	}

	if checker == nil {
		return nil
	}

	remotes, err := checker.ListRemotes(ctx)
	if err != nil {
		return nil
	}
	if len(remotes) == 0 {
		return nil
	}

	matched := false
	for _, r := range remotes {
		if strings.TrimSuffix(strings.TrimSpace(r), ":") == cleanRemote {
			matched = true
			break
		}
	}
	if !matched {
		return fmt.Errorf("remote '%s' is not configured in Rclone", remote)
	}

	// If the checker supports GetRemoteConfig, check for incompatible remote types (ADR-017)
	if getter, ok := checker.(RemoteConfigGetter); ok {
		cfg := getter.GetRemoteConfig(ctx, cleanRemote)
		if cfg != nil {
			if rtype, ok := cfg["type"].(string); ok {
				rtype = strings.ToLower(strings.TrimSpace(rtype))
				if reason, forbidden := IncompatibleRemoteTypes[rtype]; forbidden {
					return fmt.Errorf("remote %q uses unsupported backend %q: %s", cleanRemote, rtype, reason)
				}
			}
		}
	}

	return nil
}

// resolveAndEnsureLocalPath validates and provisions local paths within safe boundary roots.
func resolveAndEnsureLocalPath(localPath string) (string, error) {
	cleanPath := strings.TrimSpace(localPath)
	if cleanPath == "" {
		return "", nil
	}
	for _, part := range strings.Split(filepath.ToSlash(cleanPath), "/") {
		if part == ".." {
			return "", errors.New("relative path traversal '..' is forbidden")
		}
	}

	homeDir, _ := os.UserHomeDir()
	if cleanPath != "~" && !strings.HasPrefix(cleanPath, "~/") && !filepath.IsAbs(cleanPath) {
		return "", fmt.Errorf("local path %q must be an absolute path (starting with '/') or start with '~/'", cleanPath)
	}
	if homeDir != "" {
		if cleanPath == "~" {
			cleanPath = homeDir
		} else if strings.HasPrefix(cleanPath, "~/") {
			cleanPath = filepath.Join(homeDir, strings.TrimPrefix(cleanPath, "~/"))
		}
	}

	absPath, err := filepath.Abs(cleanPath)
	if err != nil {
		return "", fmt.Errorf("invalid local path %q: %w", cleanPath, err)
	}
	cleanPath = filepath.Clean(absPath)

	// Collect safe roots for auto-provisioning.
	// When ALLOWED_LOCAL_ROOTS is explicitly configured (e.g., Docker defaulting to /data),
	// enforce it exclusively to maintain parity with Explorer/Canary/Transfer path policies.
	var safeRoots []string
	rawAllowedRoots := strings.TrimSpace(os.Getenv("ALLOWED_LOCAL_ROOTS"))
	if rawAllowedRoots != "" {
		for _, entry := range strings.Split(rawAllowedRoots, ",") {
			r := strings.TrimSpace(entry)
			if r == "" {
				continue
			}
			absR, err := filepath.Abs(r)
			if err != nil {
				continue
			}
			cleanR := filepath.Clean(absR)
			// #nosec G703 -- operator-configured ALLOWED_LOCAL_ROOTS env var, normalized with filepath.Abs and filepath.Clean
			if fi, err := os.Stat(cleanR); err == nil && fi.IsDir() {
				safeRoots = append(safeRoots, cleanR)
				if realR, err := filepath.EvalSymlinks(cleanR); err == nil && realR != cleanR {
					safeRoots = append(safeRoots, realR)
				}
			}
		}
	} else {
		if homeDir != "" {
			h := filepath.Clean(homeDir)
			safeRoots = append(safeRoots, h)
			if realH, err := filepath.EvalSymlinks(h); err == nil && realH != h {
				safeRoots = append(safeRoots, realH)
			}
		}
		if tmp := os.TempDir(); tmp != "" {
			t := filepath.Clean(tmp)
			safeRoots = append(safeRoots, t)
			if realT, err := filepath.EvalSymlinks(t); err == nil && realT != t {
				safeRoots = append(safeRoots, realT)
			}
		}
		for _, mnt := range []string{"/mnt", "/media", "/Volumes"} {
			if fi, err := os.Stat(mnt); err == nil && fi.IsDir() {
				safeRoots = append(safeRoots, mnt)
				if realM, err := filepath.EvalSymlinks(mnt); err == nil && realM != mnt {
					safeRoots = append(safeRoots, realM)
				}
			}
		}
	}

	var matchedRoot string
	for _, root := range safeRoots {
		rootPrefix := root + string(filepath.Separator)
		if cleanPath == root || strings.HasPrefix(cleanPath, rootPrefix) {
			matchedRoot = root
			break
		}
	}
	if matchedRoot == "" {
		if rawAllowedRoots != "" {
			return "", fmt.Errorf("local path %q must reside within ALLOWED_LOCAL_ROOTS (%s)", cleanPath, rawAllowedRoots)
		}
		return "", fmt.Errorf("local path %q must reside within your home directory, /tmp, /mnt, /media, or ALLOWED_LOCAL_ROOTS", cleanPath)
	}

	rootPrefix := matchedRoot + string(filepath.Separator)
	rel, err := filepath.Rel(matchedRoot, cleanPath)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path traversal forbidden: %q", cleanPath)
	}
	safePath := filepath.Join(matchedRoot, rel)
	if safePath != matchedRoot && !strings.HasPrefix(safePath, rootPrefix) {
		return "", fmt.Errorf("path traversal forbidden: %q", cleanPath)
	}

	// Verify existing path ancestor doesn't escape safe roots via symlink
	checkPath := safePath
	for {
		realAncestor, err := filepath.EvalSymlinks(checkPath)
		if err == nil {
			ancestorSafe := false
			for _, root := range safeRoots {
				rPref := root + string(filepath.Separator)
				if realAncestor == root || strings.HasPrefix(realAncestor, rPref) {
					ancestorSafe = true
					break
				}
			}
			if !ancestorSafe {
				return "", fmt.Errorf("path %q traverses symlink %q pointing outside safe roots", cleanPath, checkPath)
			}
			break
		}
		parent := filepath.Dir(checkPath)
		if parent == checkPath || parent == "." || parent == "/" {
			break
		}
		checkPath = parent
	}

	safeRoot, err := os.OpenRoot(matchedRoot)
	if err != nil {
		return "", fmt.Errorf("failed to open safe root %q: %w", matchedRoot, err)
	}
	defer safeRoot.Close()

	normRel := filepath.ToSlash(rel)
	if normRel != "." && normRel != "" && normRel != "/" {
		if err := safeRoot.MkdirAll(normRel, 0750); err != nil {
			return "", fmt.Errorf("failed to create local path %q: %w", safePath, err)
		}
	}

	realFinal, err := filepath.EvalSymlinks(safePath)
	if err != nil {
		return "", fmt.Errorf("failed to verify created local path %q: %w", safePath, err)
	}
	finalSafe := false
	for _, root := range safeRoots {
		rPref := root + string(filepath.Separator)
		if realFinal == root || strings.HasPrefix(realFinal, rPref) {
			finalSafe = true
			break
		}
	}
	if !finalSafe {
		return "", fmt.Errorf("path traversal forbidden: resolved path %q is outside safe roots", realFinal)
	}

	return safePath, nil
}
