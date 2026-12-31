---
layout: default
title: Technical Reference
nav_order: 8
description: "Auto-generated technical reference for settings, API models, and MCP tools."
has_toc: true
---

# Technical & Settings Reference
{: .no_toc }

*Auto-generated directly from source code AST (`internal/models/`, `internal/profiles/`, `internal/mcp/`).*
{: .fs-3 .text-grey-dk-000 }

<div class="hero-badges">
  <span class="badge-online">● Source AST Synchronized</span>
  <span class="badge-indigo">Go 1.26</span>
  <span class="badge-indigo">Zero Drift CI Guaranteed</span>
</div>

---

## Table of Contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## How Configuration Works & Common Gotchas

Settings resolve in four layers — later layers override earlier ones:

```mermaid
flowchart LR
  G["bisync.env<br/>GlobalDefaults"] --> P["Profile.flags<br/>(nil = inherit)"] --> E["ExecutionOverrides<br/>(--dry-run / --resync / --force)"] --> R["ResolvedFlags<br/>(Executed Command)"]
```

### Minimal `bisync.env` Starter

```ini
# Required on Docker (entrypoint defaults to /data); leave commented on bare metal
# ALLOWED_LOCAL_ROOTS=/data

# Abort sync if pending deletions exceed this percentage (0–100)
GLOBAL_MAX_DELETE=10

# Require RCLONE_TEST canary files on both sides before mutating data
CANARY_VALIDATION=true

# Restrict MCP AI server to read-only inspection tools
MCP_READ_ONLY=false
```

### Common Gotchas

{: .warning }
> - **`ALLOWED_LOCAL_ROOTS` on bare metal vs Docker:** Leave it commented out on bare-metal workstations unless you want to restrict local paths to specific parent directories. In Docker, the container defaults to `/data` so local binds stay jailed inside the mounted volume.
> - **`max_delete` is a percentage, not a file count:** Setting `GLOBAL_MAX_DELETE=10` aborts a sync if more than **10%** of files would be deleted — not 10 files. On small folders (e.g., 5 files), deleting 1 file is 20% and triggers the safeguard.
> - **`ProfileFlags` uses `nil` for inheritance:** In JSON profiles, omitting a pointer field (or setting it to `null`) inherits `GlobalDefaults`. Setting an explicit value (`false`, `0`) overrides the global default.
> - **`review_mode` vs `max_delete`:** `max_delete` is a hard safety abort threshold; `review_mode` (`deletions`, `conflicts`, `all`) pauses the sync for interactive diff approval before mutations execute.
> - **`ResolvedFlags` is read-only:** It represents the effective runtime payload compiled right before executing `rclone bisync` — you configure `GlobalDefaults` and `ProfileFlags`, not `ResolvedFlags`.

---

## Global System Configuration

Global settings define defaults and engine behavior across all synchronization workloads.

### `GlobalDefaults`

> GlobalDefaults represents baseline operational settings applied across all profiles.

| Setting Key | Type | Description |
| :--- | :--- | :--- |
| `max_delete` | `int` | Safety deletion threshold percentage (0–100%). Aborts sync if pending deletions exceed this ratio. |
| `canary_validation` | `bool` | Verifies presence of RCLONE_TEST canary token files before proceeding. |
| `conflict_resolve` | `string` | Heuristic resolution mode: path1, path2, newer, older, larger, smaller. |
| `compare_mode` | `string` | Divergence detection: size,modtime, size,modtime,checksum, checksum, modtime. |
| `remove_empty_dirs` | `bool` | Cleans empty directories on target after file deletions. |
| `create_empty_dirs` | `bool` | Replicates empty directory trees between replicas. |
| `lock_explorer_remote` | `bool` | Restricts browser file explorer to profile root directory paths. |
| `custom_flags` | `string` | Raw CLI flags appended to Rclone bisync subprocess executions. |
| `default_local_path` | `string` | Suggested default base directory when creating local replica endpoints. |
| `default_remote_path` | `string` | Suggested default remote bucket or folder for new profiles. |

---

### `ConfigDaemonSettings`

> ConfigDaemonSettings represents daemon scheduling, timeout, and backoff settings.

| Setting Key | Type | Description |
| :--- | :--- | :--- |
| `job_poll_initial_sleep_sec` | `float64` | Initial interval (seconds) between async rclone RC job status polls. |
| `job_poll_max_sleep_sec` | `float64` | Maximum poll interval (seconds) after exponential backoff. |
| `job_poll_backoff_multiplier` | `float64` | Multiplier applied to poll sleep interval on each retry. |
| `job_timeout_seconds` | `int` | Hard timeout (seconds) before an in-flight sync job is aborted. |
| `lock_stale_timeout_seconds` | `int` | Age (seconds) after which an orphaned sync lock may be reclaimed. |
| `rate_limit_backoff_hours` | `float64` | Cooldown window (hours) after hitting provider HTTP 429 rate limits. |
| `rate_limit_retry_after_backoff` | `bool` | Honor Retry-After headers from cloud providers when backing off. |
| `check_stale_locks` | `bool` | Inspect and clear orphaned lock files prior to launching a sync. |
| `min_free_space_gb` | `float64` | Minimum free local disk space (GB) required before starting a sync. |
| `preflight_remote_probe` | `bool` | Probe remote reachability before executing dry-run or sync jobs. |

---

### `ConfigLoggingSettings`

> ConfigLoggingSettings represents log file size and backup retention.

| Setting Key | Type | Description |
| :--- | :--- | :--- |
| `max_log_size_mb` | `int` | Maximum log file size (MB) before rotation occurs. |
| `log_backup_count` | `int` | Number of rotated log archive files to retain on disk. |

---

### `ConfigCleanupSettings`

> ConfigCleanupSettings represents post-sync file cleanup globs.

| Setting Key | Type | Description |
| :--- | :--- | :--- |
| `files_to_cleanup` | `string` | Comma-separated glob patterns removed after a successful sync. |

---

### `ConfigTelemetrySettings`

> ConfigTelemetrySettings represents telemetry and metrics collection settings.

| Setting Key | Type | Description |
| :--- | :--- | :--- |
| `enable_metrics` | `bool` | Enable recording sync duration, transfer, and status metrics locally. |
| `metrics_max_entries` | `int` | Maximum metric records kept in the active telemetry file before rotation. |
| `metrics_max_backups` | `int` | Number of rotated metrics backup files retained on disk. |

---

### `ConfigFeatureSettings`

> ConfigFeatureSettings represents subsystem feature flags and debug toggles.

| Setting Key | Type | Description |
| :--- | :--- | :--- |
| `debug_mode` | `bool` | Enable verbose diagnostic logging (secrets remain redacted). |
| `mcp_read_only` | `bool` | Restrict the MCP server to read-only inspection tools only. |
| `stale_lock_detection` | `bool` | Enable automatic detection of stale lock files left by crashed runs. |
| `rate_limit_backoff` | `bool` | Pause scheduled runs automatically after HTTP 429 rate-limit errors. |
| `daemon_health_check` | `bool` | Run periodic health probes against the managed rclone RC daemon. |
| `metrics_collection` | `bool` | Collect runtime telemetry series for dashboard charts. |
| `smart_notifications` | `bool` | Throttle duplicate alerts using success/error repeat intervals. |
| `webhook_alerts` | `bool` | Dispatch alert payloads to configured webhook endpoints. |

---

### `ConfigNotificationSettings`

> ConfigNotificationSettings represents external alerting webhook endpoints and throttling.

| Setting Key | Type | Description |
| :--- | :--- | :--- |
| `app_name` | `string` | Display label included in outbound webhook notifications. |
| `success_interval_min` | `float64` | Minimum minutes between repeated success notifications. |
| `error_repeat_hours` | `float64` | Minimum hours before repeating the same failure alert. |
| `webhook_url` | `string` | Primary HTTP/HTTPS webhook endpoint for alert delivery. |
| `webhook_timeout_sec` | `int` | HTTP request timeout (seconds) for webhook delivery. |
| `webhook_mode` | `string` | Delivery mode (e.g. single endpoint or multi-URL fan-out). |
| `webhook_urls` | `string` | Comma- or newline-separated webhook URLs for multi-target delivery. |
| `webhook_tag` | `string` | Optional tag or channel label attached to webhook payloads. |
| `webhook_format` | `string` | Payload format preset (e.g. generic JSON, Discord, Slack, ntfy). |
| `webhook_headers` | `string` | Optional custom HTTP headers (key:value pairs, secrets redacted). |
| `webhook_template` | `string` | Optional Go text/template body override for custom webhooks. |
| `watchdog_ping_url` | `string` | Dead-man's-switch heartbeat URL pinged after healthy sync runs. |
| `watchdog_timeout_sec` | `int` | HTTP request timeout (seconds) for watchdog heartbeat pings. |

---


## Profile Workload Policies

Profile models govern path mappings, schedules, flag overrides, and failure thresholds.

### `SafetySettings`

> SafetySettings defines thresholds that trigger safeguards.

| Property Key | Type | Description |
| :--- | :--- | :--- |
| `delete_threshold_pct` | `float64` | Deletion percentage limit (e.g. 10.0 = 10%) that triggers review or abort. |
| `failure_threshold` | `int` | Consecutive failures (e.g. 3) before alerting or pausing scheduled runs. |
| `canary_validation` | `bool` | Require RCLONE_TEST canary files on both sides before mutating data. |
| `deep_verify_after_sync` | `bool` | Run parity / cryptcheck verification after each successful sync. |

---

### `ProfileFlags`

> ProfileFlags defines profile-level operational flag overrides.
Pointer fields represent explicit overrides; nil indicates inheritance from GlobalDefaults.

| Property Key | Type | Description |
| :--- | :--- | :--- |
| `conflict_resolve` | `*string` | Override conflict resolution: path1, path2, newer, older, larger, smaller. |
| `max_delete` | `*MaxDeleteValue` | Override global max deletion percentage (0–100%). |
| `canary_validation` | `*bool` | Override global RCLONE_TEST canary check setting. |
| `compare_mode` | `*string` | Override comparison mode: size,modtime, checksum, modtime, or combined. |
| `remove_empty_dirs` | `*bool` | Override whether empty directories are pruned after deletions. |
| `create_empty_dirs` | `*bool` | Override whether empty directory trees are replicated. |
| `filters_file_path` | `string` | Path to an rclone --filters-file applied to this profile. |
| `custom_flags` | `string` | Extra validated rclone bisync flags appended for this profile. |
| `provider_options` | `ProviderOptionsMap` | Backend-specific rclone flags scoped to this profile. |

---

### `ResolvedFlags`

> ResolvedFlags represents effective execution settings after evaluating overrides and globals.

| Property Key | Type | Description |
| :--- | :--- | :--- |
| `dry_run` | `bool` | Effective dry-run state (no mutations when true). |
| `resync` | `bool` | Effective --resync flag for baseline rebuilds. |
| `force` | `bool` | Effective --force flag (bypasses safety stops for one run). |
| `conflict_resolve` | `string` | Effective conflict resolution strategy. |
| `max_delete` | `MaxDeleteValue` | Effective deletion percentage cap. |
| `canary_validation` | `bool` | Effective canary validation requirement. |
| `compare_mode` | `string` | Effective divergence comparison mode. |
| `remove_empty_dirs` | `bool` | Effective empty directory pruning flag. |
| `create_empty_dirs` | `bool` | Effective empty directory creation flag. |
| `exclude_patterns` | `[]string` | Combined exclude glob patterns passed to rclone. |
| `filters_file_path` | `string` | Active rclone filters file path, if configured. |
| `custom_flags` | `string` | Effective extra CLI flags appended to bisync. |
| `provider_options` | `map[string]string` | Effective backend-specific rclone options. |

---

### `Profile`

> Profile represents a managed synchronization workload.

| Property Key | Type | Description |
| :--- | :--- | :--- |
| `id` | `string` | Stable unique profile identifier. |
| `name` | `string` | Human-readable display name shown in the dashboard. |
| `description` | `string` | Optional operator notes describing this sync pair. |
| `enabled` | `bool` | Whether scheduled execution is active for this profile. |
| `archived` | `bool` | Soft-archived profiles are hidden from active fleet views. |
| `remote` | `string` | Configured rclone remote name (e.g. gdrive) or local. |
| `remote_path` | `string` | Optional subdirectory or bucket path inside the remote. |
| `local_path` | `string` | Local filesystem root directory for this replica. |
| `schedule` | `string` | Sync interval preset (e.g. 15m, 1h, daily, manual). |
| `review_mode` | `ReviewMode` | Interactive review gate: disabled, deletions, conflicts, or all. |
| `notification_pref` | `NotificationPreference` | Alert preference: all, failures-only, review-required, disabled. |
| `safety` | `SafetySettings` | Per-profile canary, deletion, and failure thresholds. |
| `flags` | `ProfileFlags` | Optional overrides inheriting from GlobalDefaults when nil. |
| `exclude_patterns` | `[]string` | Glob patterns excluded from synchronization. |
| `tags` | `[]string` | Optional labels for filtering and grouping profiles. |
| `version` | `int` | Monotonic version counter incremented on each save for rollback. |
| `created_at` | `time.Time` | Timestamp when the profile was first created. |
| `updated_at` | `time.Time` | Timestamp of the most recent configuration update. |
| `state` | `OperationalState` | Read-only runtime status, next sync time, and failure count. |

---


## Model Context Protocol (MCP) AI Tools

Bisync Hub exposes **30 native operational tools** for AI agents (Claude, Cursor, Cline):

| Tool Identifier | Guard | Description |
| :--- | :---: | :--- |
| `bisync_copy_item` | Jail-Confined | Copy a file or directory between remote and local storage targets |
| `bisync_create_crypt_remote` | Mutating | Wrap an existing remote with client-side Crypt encryption overlay |
| `bisync_create_profile` | Mutating | Create a new bidirectional synchronization profile with path validation |
| `bisync_create_remote` | Mutating | Provision a new Rclone remote target with optional automated sync profile provisioning bridge |
| `bisync_dedupe_by_hash` | **Confirmation Ticket** | Execute Rclone deduplication on a remote or profile path |
| `bisync_delete_item` | **Confirmation Ticket** | Safely delete a file or directory with canary protection and confirmation safeguards |
| `bisync_delete_profile` | **Confirmation Ticket** | Permanently delete a sync profile with confirmation token protection |
| `bisync_delete_remote` | **Confirmation Ticket** | Delete an existing Rclone remote with blast-radius protection and profile-link safeguards |
| `bisync_explore_path` | Jail-Confined | Safely explore files and directories under a configured profile or local path with jail containment |
| `bisync_get_logs` | Read-Only | Retrieve recent bisync execution logs with tail limit, severity level, profile, and run ID filtering |
| `bisync_get_status` | Read-Only | Get compact system health summary (status, active syncs, daemon health, canary status) |
| `bisync_get_sync_history` | Read-Only | Query historical sync execution records and audit ledger |
| `bisync_hasher_command` | Mutating | Execute Hasher cache maintenance command (dump, fulldump, drop, import, stickyimport) |
| `bisync_inspect_conflict_session` | Read-Only | Retrieve pending conflict review session details, file differences, and candidate resolutions |
| `bisync_list_profiles` | Read-Only | List all configured bisync profiles with current status, schedules, and path mappings |
| `bisync_list_providers` | Read-Only | List supported Rclone cloud and object storage providers categorized by type |
| `bisync_list_remotes` | Read-Only | List configured Rclone remotes, their storage types, and connectivity status |
| `bisync_list_review_backups` | Read-Only | List local and remote .review_backups snapshot entries along with retention and conflict policy metadata |
| `bisync_mkdir` | Mutating | Create a directory under local or remote workspace path |
| `bisync_move_item` | Jail-Confined | Move or rename a file or directory between remote and local storage targets |
| `bisync_preview_file` | Read-Only | Inspect safe text or image preview metadata for a file under remote or local path |
| `bisync_purge_dir` | **Confirmation Ticket** | Recursively delete a directory and all contents with high blast-radius safeguards |
| `bisync_resolve_review` | **Confirmation Ticket** | Stage or apply conflict resolution decisions on a review session |
| `bisync_restore_review_backup` | **Confirmation Ticket** | Safely restore a single backed-up file from local or remote .review_backups (two-phase confirmation required) |
| `bisync_rollback_profile` | **Confirmation Ticket** | Roll back a sync profile to a previous version snapshot from configuration history |
| `bisync_simulate_filters` | Read-Only | Simulate Rclone filter and exclude rules against local directory or remote tree to preview matched items |
| `bisync_trigger_sync` | **Confirmation Ticket** | Trigger synchronization on a profile with blast-radius protection and dry-run safety |
| `bisync_update_profile` | Mutating | Update configuration settings on an existing sync profile |
| `bisync_validate_flags` | Read-Only | Validate CLI flags and preview compiled Rclone bisync parameters and engine config |
| `bisync_verify_integrity` | Read-Only | Initiate or inspect deep parity and cryptcheck verification between local and remote storage for a profile |

### Tool Parameter Specifications

#### `bisync_copy_item`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `src_remote` | `string` | **Yes** | Source remote name or 'local' |
| `src_path` | `string` | **Yes** | Source relative path |
| `dst_remote` | `string` | **Yes** | Destination remote name or 'local' |
| `dst_path` | `string` | **Yes** | Destination relative path |
| `is_dir` | `boolean` | No | True if copying a directory |
| `profile_id` | `string` | No | Optional profile ID to infer local jail root and excludes |

#### `bisync_create_crypt_remote`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `name` | `string` | **Yes** | Unique name for the encrypted remote (alphanumeric, dash, underscore) |
| `remote` | `string` | **Yes** | Base remote target to wrap (e.g. 'myremote:path') |
| `password` | `string` | **Yes** | Primary encryption password |
| `password2` | `string` | No | Optional secondary password / salt |
| `filename_encryption` | `string` | No | Filename encryption mode: 'standard', 'obfuscate', 'off' (default: 'standard') |
| `create_profile` | `boolean` | No | Whether to automatically create a linked sync profile |
| `local_path` | `string` | No | Local filesystem path if creating a linked profile |
| `schedule` | `string` | No | Sync schedule interval preset: 'manual', '15m', '30m', '1h', '4h', 'daily' (default: 'manual') |

#### `bisync_create_profile`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `name` | `string` | **Yes** | Human-readable profile name |
| `remote` | `string` | **Yes** | Configured remote target name (or 'local', e.g. 'drive', 'backup') |
| `local_path` | `string` | **Yes** | Local filesystem directory path |
| `remote_path` | `string` | No | Optional remote subdirectory path |
| `schedule` | `string` | No | Sync schedule interval preset: 'manual', '15m', '30m', '1h', '4h', 'daily' (default: 'manual') |
| `conflict_mode` | `string` | No | Conflict resolution mode: 'path1', 'path2', 'newer', 'older', 'larger', 'smaller' |
| `review_mode` | `string` | No | Review mode for operations: 'disabled', 'deletions', 'conflicts', 'all' (default: 'disabled') |
| `compare_mode` | `string` | No | Comparison mode: 'size,modtime', 'size,modtime,checksum', 'checksum', 'modtime' |
| `max_delete` | `number` | No | Max allowable deletion percentage before triggering safety abort |

#### `bisync_create_remote`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `name` | `string` | **Yes** | Unique name for the remote (alphanumeric, dash, underscore; colons stripped) |
| `type` | `string` | **Yes** | Provider backend type (e.g. s3, drive, b2, sftp) |
| `create_profile` | `boolean` | No | Whether to automatically create a linked sync profile |
| `local_path` | `string` | No | Local filesystem path if creating a linked profile |
| `remote_subpath` | `string` | No | Optional subdirectory path within the remote |
| `profile_name` | `string` | No | Optional display name for the linked profile |
| `schedule` | `string` | No | Sync schedule interval preset: 'manual', '15m', '30m', '1h', '4h', 'daily' (default: 'manual') |

#### `bisync_dedupe_by_hash`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `remote` | `string` | **Yes** | Target remote or local path |
| `path` | `string` | No | Subdirectory path within the remote |
| `mode` | `string` | No | Deduplication resolution strategy: 'list', 'oldest', or 'newest' |
| `by_hash` | `boolean` | No | Find duplicates by cryptographic hash instead of name/size only |
| `confirmation_token` | `string` | No | Confirmation token required when mode != 'list' |

#### `bisync_delete_item`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `remote` | `string` | **Yes** | Target remote name or 'local' |
| `path` | `string` | **Yes** | Relative path to delete |
| `is_dir` | `boolean` | No | True if deleting a directory |
| `profile_id` | `string` | No | Optional profile ID to infer local jail root |
| `confirmation_token` | `string` | No | Confirmation token required for deletion |

#### `bisync_delete_profile`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | **Yes** | Profile ID to permanently delete |
| `confirmation_token` | `string` | No | Confirmation token required for profile deletion |

#### `bisync_delete_remote`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `name` | `string` | **Yes** | Target remote name to delete |
| `force` | `boolean` | No | Force deletion even if active profiles reference this remote |
| `confirmation_token` | `string` | No | Confirmation token required for destructive remote deletion |

#### `bisync_explore_path`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `remote` | `string` | **Yes** | Storage target, e.g. 'local' or 'remote:' |
| `path` | `string` | No | Relative path within the remote to explore |
| `profile_id` | `string` | No | Profile ID to infer local jail root from |
| `limit` | `number` | No | Max items to return (default: 50, max: 200) |
| `offset` | `number` | No | Item offset for pagination |
| `filter` | `string` | No | Optional substring to filter item names/paths |

#### `bisync_get_logs`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `limit` | `number` | No | Number of recent log entries to retrieve (max 100) |
| `level` | `string` | No | Optional severity filter (e.g. ERROR, NOTICE, INFO, DEBUG) |
| `profile_id` | `string` | No | Optional profile ID filter to scope log output to a specific profile |
| `run_id` | `string` | No | Optional run ID filter to inspect logs for a specific sync execution |

#### `bisync_get_status`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `include_logs` | `boolean` | No | Include recent bisync and daemon logs |
| `include_config` | `boolean` | No | Include sanitized runtime configuration |
| `include_metrics` | `boolean` | No | Include execution metrics timeseries |

#### `bisync_get_sync_history`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | No | Optional profile ID to filter history |
| `limit` | `number` | No | Maximum number of records to return (default: 20, max: 100) |
| `include_hashes` | `boolean` | No | Include cryptographic prev_hash and hash fields |

#### `bisync_hasher_command`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `remote` | `string` | **Yes** | Hasher remote target name |
| `command` | `string` | **Yes** | Hasher backend command: dump, fulldump, drop, import, stickyimport |
| `args` | `string` | No | Optional positional arguments or space-separated string (e.g. hash types) |

#### `bisync_inspect_conflict_session`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `session_id` | `string` | No | Optional conflict session ID; returns active session if omitted |
| `unresolved_only` | `boolean` | No | Only return unresolved conflict and deletion candidates |

#### `bisync_list_profiles`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `include_archived` | `boolean` | No | Include archived profiles |

#### `bisync_list_providers`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `category` | `string` | No | Optional filter by category: cloud, object, protocol, virtual, other |
| `popular_only` | `boolean` | No | Filter to only popular providers (e.g., drive, onedrive, s3, b2, dropbox) |
| `force_refresh` | `boolean` | No | Bypass internal 5-minute cache and query rclone RC fresh |

#### `bisync_list_remotes`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `refresh` | `boolean` | No | Force fresh probe of remote status |

#### `bisync_list_review_backups`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | No | Optional profile ID to resolve local/remote paths and conflict policy |

#### `bisync_mkdir`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `remote` | `string` | **Yes** | Target remote name or 'local' |
| `path` | `string` | **Yes** | Directory path to create |
| `profile_id` | `string` | No | Optional profile ID to infer local jail root |

#### `bisync_move_item`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `src_remote` | `string` | **Yes** | Source remote name or 'local' |
| `src_path` | `string` | **Yes** | Source relative path |
| `dst_remote` | `string` | **Yes** | Destination remote name or 'local' |
| `dst_path` | `string` | **Yes** | Destination relative path |
| `is_dir` | `boolean` | No | True if moving a directory |
| `profile_id` | `string` | No | Optional profile ID to infer local jail root and excludes |

#### `bisync_preview_file`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `remote` | `string` | **Yes** | Target remote name or 'local' |
| `path` | `string` | **Yes** | Relative file path to preview |
| `profile_id` | `string` | No | Optional profile ID to infer local jail root |

#### `bisync_purge_dir`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `remote` | `string` | **Yes** | Target remote name or 'local' |
| `path` | `string` | **Yes** | Directory relative path to purge |
| `profile_id` | `string` | No | Optional profile ID to infer local jail root |
| `confirmation_token` | `string` | No | Confirmation token required for directory purge |

#### `bisync_resolve_review`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `session_id` | `string` | No | Conflict review session ID (defaults to active session) |
| `candidate_id` | `string` | No | Optional specific candidate file ID to stage decision for |
| `decision` | `string` | **Yes** | Resolution decision: 'keep-local', 'keep-remote', 'keep-both', 'accept-delete', 'restore-item', 'skip', or 'dismiss' |
| `execute` | `boolean` | No | Apply and execute staged decisions to disk (requires confirmation) |
| `confirmation_token` | `string` | No | Confirmation token required when execute=true |

#### `bisync_restore_review_backup`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `session_id` | `string` | **Yes** | Backup session ID containing the file |
| `side` | `string` | **Yes** | Backup side: 'local' or 'remote' |
| `rel_path` | `string` | **Yes** | Relative path of the file inside the backup session |
| `target_path` | `string` | No | Optional relative destination path (defaults to rel_path) |
| `touch_mod_time` | `boolean` | No | Touch local modification time to now after restore (recommended for conflict_resolve=newer) |
| `mirror_to_both_sides` | `boolean` | No | Mirror the restored file to both local and remote sides |
| `profile_id` | `string` | No | Optional profile ID to scope paths and audit record |
| `confirmation_token` | `string` | No | Confirmation token returned by previous invocation |

#### `bisync_rollback_profile`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | **Yes** | Profile ID to roll back |
| `version` | `number` | **Yes** | Target historical version number to restore |
| `confirmation_token` | `string` | No | Confirmation token required for profile rollback |

#### `bisync_simulate_filters`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | **Yes** | Target profile ID to test filters against |
| `subpath` | `string` | No | Optional subpath relative to profile root to limit scope |
| `remote_side` | `boolean` | No | Simulate against remote directory listing instead of local storage |

#### `bisync_trigger_sync`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | **Yes** | Target profile ID |
| `dry_run` | `boolean` | No | Perform a dry-run without writing changes |
| `resync` | `boolean` | No | Force full resync (rebuilds bisync cache; requires confirmation) |
| `force` | `boolean` | No | Bypass lock checks and override conflict safety (requires confirmation) |
| `confirmation_token` | `string` | No | Confirmation token returned by previous invocation for high blast-radius operations |

#### `bisync_update_profile`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | **Yes** | ID of the profile to update |
| `name` | `string` | No | Updated human-readable name |
| `remote` | `string` | No | Updated remote target name |
| `local_path` | `string` | No | Updated local directory path |
| `remote_path` | `string` | No | Updated remote subdirectory path |
| `schedule` | `string` | No | Updated sync schedule interval preset: 'manual', '15m', '30m', '1h', '4h', 'daily' |
| `conflict_mode` | `string` | No | Updated conflict resolution mode: 'path1', 'path2', 'newer', 'older', 'larger', 'smaller' |
| `review_mode` | `string` | No | Updated review mode: 'disabled', 'deletions', 'conflicts', 'all' |
| `compare_mode` | `string` | No | Updated comparison mode: 'size,modtime', 'size,modtime,checksum', 'checksum', 'modtime' |
| `max_delete` | `number` | No | Updated max delete percentage threshold |
| `enabled` | `boolean` | No | Enable or disable scheduled execution |

#### `bisync_validate_flags`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `flags` | `string` | No | CLI flags to compile and validate (space-separated string or array) |
| `profile_id` | `string` | No | Optional profile ID to compile and validate its effective configured flags |

#### `bisync_verify_integrity`

| Parameter | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `profile_id` | `string` | **Yes** | Target profile ID |
| `action` | `string` | No | Verification action: 'start' to launch check or 'status' to retrieve latest results |
| `download` | `boolean` | No | Download file data for hash calculation when remote lacks native hash support |
| `one_way` | `boolean` | No | Check only local-to-remote direction |
| `force` | `boolean` | No | Force verification even if safety checks or frequency thresholds apply |

