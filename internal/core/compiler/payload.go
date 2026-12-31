package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CompileBisyncPayload translates CLI arguments into /sync/bisync parameters.
// If any unrecognized or disallowed flags are encountered, it fails closed with an error.
func CompileBisyncPayload(
	argsList []string,
	localPath string,
	remotePath string,
	resyncAttempt bool,
	forceAttempt bool,
	dryRunAttempt bool,
) (map[string]interface{}, error) {
	compiled, err := CompileFlagsToParams(argsList)
	if err != nil {
		return nil, err
	}

	// Fail closed on unrecognized flags
	if len(compiled.UnrecognizedFlags) > 0 {
		return nil, fmt.Errorf("unrecognized flag(s) rejected: %s", strings.Join(compiled.UnrecognizedFlags, ", "))
	}

	bisyncParams := compiled.Params
	if bisyncParams == nil {
		bisyncParams = make(map[string]interface{})
	}
	bisyncParams["path1"] = remotePath
	bisyncParams["path2"] = localPath
	if resyncAttempt {
		bisyncParams["resync"] = true
	} else if _, ok := bisyncParams["resync"]; !ok {
		bisyncParams["resync"] = false
	}
	if forceAttempt {
		bisyncParams["force"] = true
	} else if _, ok := bisyncParams["force"]; !ok {
		bisyncParams["force"] = false
	}
	if dryRunAttempt {
		bisyncParams["dryRun"] = true
	} else if _, ok := bisyncParams["dryRun"]; !ok {
		bisyncParams["dryRun"] = false
	}

	// Attach backend connection string options to path1
	if len(compiled.BackendOptions) > 0 {
		currRemote := bisyncParams["path1"].(string)
		if colonIdx := strings.Index(currRemote, ":"); colonIdx != -1 {
			baseRemote := currRemote[:colonIdx]
			subPath := currRemote[colonIdx+1:]
			optsStr := strings.Join(compiled.BackendOptions, ",")
			bisyncParams["path1"] = fmt.Sprintf("%s,%s:%s", baseRemote, optsStr, subPath)
		}
	}

	// Strict Canary Guard
	if checkAccess, ok := bisyncParams["checkAccess"].(bool); ok && checkAccess {
		testFile := filepath.Join(localPath, "RCLONE_TEST")
		fi, err := os.Stat(testFile)
		if err != nil {
			return nil, fmt.Errorf("safety guard triggered: --check-access is enabled, but '%s' was not found - aborting sync to prevent unintended deletions or sync of an unmounted filesystem", testFile)
		}
		if !fi.Mode().IsRegular() {
			return nil, fmt.Errorf("safety guard triggered: canary file '%s' must be a regular file, got mode %s", testFile, fi.Mode())
		}
	}

	// Ensure filtersFile is an absolute path if explicitly provided and free of path traversal
	if ff, ok := bisyncParams["filtersFile"].(string); ok && ff != "" {
		for _, seg := range strings.Split(filepath.ToSlash(ff), "/") {
			if seg == ".." {
				return nil, fmt.Errorf("invalid filters-file %q: path traversal forbidden", ff)
			}
		}
		if abs, err := filepath.Abs(ff); err == nil {
			bisyncParams["filtersFile"] = abs
		}
	}

	if len(compiled.Filter) > 0 {
		bisyncParams["_filter"] = compiled.Filter
	}

	if len(compiled.Config) > 0 {
		bisyncParams["_config"] = compiled.Config
	}

	return bisyncParams, nil
}

// CompileCopyPayload translates CLI arguments into /sync/copy RC parameters.
// It fails closed on unrecognized or disallowed flags, attaches backend options
// to dstFs, maps dryRun to _config.DryRun, and never passes bisync-only parameters.
func CompileCopyPayload(
	argsList []string,
	srcFs string,
	dstFs string,
	dryRunAttempt bool,
) (map[string]interface{}, error) {
	compiled, err := CompileFlagsToParams(argsList)
	if err != nil {
		return nil, err
	}

	if len(compiled.UnrecognizedFlags) > 0 {
		return nil, fmt.Errorf("unrecognized flag(s) rejected: %s", strings.Join(compiled.UnrecognizedFlags, ", "))
	}

	copyParams := map[string]interface{}{
		"srcFs": srcFs,
		"dstFs": dstFs,
	}

	if len(compiled.BackendOptions) > 0 {
		for _, opt := range compiled.BackendOptions {
			if strings.ContainsAny(opt, ":\r\n,") {
				return nil, fmt.Errorf("invalid backend option %q: forbidden separator or control character", opt)
			}
		}
		if colonIdx := strings.Index(dstFs, ":"); colonIdx != -1 {
			baseRemote := dstFs[:colonIdx]
			subPath := dstFs[colonIdx+1:]
			optsStr := strings.Join(compiled.BackendOptions, ",")
			copyParams["dstFs"] = fmt.Sprintf("%s,%s:%s", baseRemote, optsStr, subPath)
		}
	}

	if createEmpty, ok := compiled.Params["createEmptySrcDirs"].(bool); ok && createEmpty {
		copyParams["createEmptySrcDirs"] = true
	}

	filterMap := make(map[string]interface{}, len(compiled.Filter))
	for k, v := range compiled.Filter {
		filterMap[k] = v
	}
	if ff, ok := compiled.Params["filtersFile"].(string); ok && ff != "" {
		for _, seg := range strings.Split(filepath.ToSlash(ff), "/") {
			if seg == ".." {
				return nil, fmt.Errorf("invalid filters-file %q: path traversal forbidden", ff)
			}
		}
		absFF := ff
		if abs, err := filepath.Abs(ff); err == nil {
			absFF = abs
		}
		if resolved, err := filepath.EvalSymlinks(absFF); err == nil {
			for _, seg := range strings.Split(filepath.ToSlash(resolved), "/") {
				if seg == ".." {
					return nil, fmt.Errorf("invalid filters-file %q: symlink target traversal forbidden", ff)
				}
			}
			absFF = resolved
		}
		filterMap["FilterFrom"] = []string{absFF}
	}
	if len(filterMap) > 0 {
		copyParams["_filter"] = filterMap
	}

	configMap := make(map[string]interface{}, len(compiled.Config))
	for k, v := range compiled.Config {
		configMap[k] = v
	}
	if dryRunAttempt {
		configMap["DryRun"] = true
	} else if dr, ok := compiled.Params["dryRun"].(bool); ok && dr {
		configMap["DryRun"] = true
	}
	if len(configMap) > 0 {
		copyParams["_config"] = configMap
	}

	return copyParams, nil
}
