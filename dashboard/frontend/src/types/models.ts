/**
 * API Contract Models mirroring internal/models/ and internal/profiles/.
 * Canonical DTOs are re-exported from Go AST-generated `models.gen.ts`.
 */
import type {
  BrowseItem,
  BrowseResponse as GenBrowseResponse,
  TelemetryPayload as GenTelemetryPayload,
  GlobalConfigResponse,
  MCPStatus,
  TransferStats,
} from './models.gen'

export type {
  ActionResponse,
  ActiveTransfer,
  AuditEventsResponse,
  AuditLogRecord,
  AuthHealthSummary,
  AuthStatusResponse,
  BandwidthLimitRequest,
  BandwidthLimitResponse,
  BatchReviewActionRequest,
  BatchReviewActionResponse,
  BrowseItem,
  ConfigCleanupSettings,
  ConfigDaemonSettings,
  ConfigFeatureSettings,
  ConfigLoggingSettings,
  ConfigNotificationSettings,
  ConfigTelemetrySettings,
  ConflictCandidate,
  ConflictRecommendation,
  CoreStatsResponse,
  DaemonLogsResponse,
  DeletionCandidate,
  DiagnosticCheck,
  DiagnosticsResponse,
  DiagnosticSystemInfo,
  FilterRuleEntry,
  FilterSimulationRequest,
  FilterSimulationResponse,
  GlobalConfigResponse,
  GlobalDefaults,
  IntegrityCheckRequest,
  IntegrityCheckResult,
  MCPStatus,
  OAuthAuditEvent,
  OperationalState,
  PaginatedLogsResponse,
  Profile,
  ProfileFlags,
  ProfileVersion,
  ReconnectResponse,
  RemoteAuthInfo,
  RemotesResponse,
  ResolutionAction,
  ResyncGateResponse,
  ReviewSession,
  RuleResult,
  SafetySettings,
  SelfCheckItem,
  SelfCheckReport,
  SelfCheckSummary,
  SelfCheckSystemInfo,
  SimulatedFileEntry,
  TransferStats,
  UpdateConfigRequest,
  ValidateResponse,
} from './models.gen'

export type RemoteAuthStatus =
  | 'connected'
  | 'migration_required'
  | 'authorization_required'
  | 'configuration_required'
  | 'error'

export type ConflictResolutionMode =
  | 'newer'
  | 'older'
  | 'larger'
  | 'smaller'
  | 'path1'
  | 'path2'

export type CompareMode =
  | 'size,modtime'
  | 'size,modtime,checksum'
  | 'checksum'
  | 'modtime'

export type NotificationPreference =
  | 'all'
  | 'failures-only'
  | 'review-required'
  | 'disabled'

export type AuditActor =
  | 'USER'
  | 'DAEMON'
  | 'MCP'
  | 'SYSTEM'

export type ReviewSessionStatus =
  | 'CREATED'
  | 'REVIEWING'
  | 'APPLYING'
  | 'READY'
  | 'RUNNING_BISYNC'
  | 'COMPLETE'
  | 'FAILED'
  | 'ROLLBACK'
  | 'DISMISSED'

export type ActionDecision =
  | 'keep-local'
  | 'keep-remote'
  | 'keep-both'
  | 'accept-delete'
  | 'restore-item'
  | 'skip'

export interface ProfileSafety {
  delete_threshold_pct?: number
  failure_threshold?: number
  canary_validation?: boolean
  max_delete_percent?: number
  canary_protection?: boolean
  deep_verify_after_sync?: boolean
  integrity_audit_schedule?: string
}

export interface RemoteEntry {
  name: string
  fs: string
  type: string
  type_label?: string
  is_active_target?: boolean
  about?: {
    total?: number
    used?: number
    free?: number
    trashed?: number
    other?: number
    [key: string]: any
  }
  can_public_link?: boolean
  underlying_remote?: string
  underlying_path?: string
  crypt_overlay?: string
  hasher_overlay?: string
  overlays?: Array<{ name: string; type: string }>
  [key: string]: any
}

export type BrowseResponse = Omit<GenBrowseResponse, 'items'> & {
  items: BrowseItem[]
}

/**
 * Narrowed wrapper over Go AST-generated TelemetryPayload until Go replaces
 * interface{} / map[string]interface{} fields with concrete structs.
 */
export type TelemetryPayload = Omit<
  GenTelemetryPayload,
  'daemon_health' | 'metrics' | 'config' | 'transfer_stats' | 'mcp_status'
> & {
  daemon_health: {
    status?: string
    response_time_ms?: number
    last_check?: number
    error?: string
  } | null
  metrics: Array<{
    timestamp: number
    datetime: string
    run_id: string
    job_id?: number
    origin?: string
    success: boolean
    duration_seconds: number
    files_synced?: number
    error_type?: string
  }>
  config: Partial<GlobalConfigResponse> | Record<string, any>
  transfer_stats: TransferStats | null
  mcp_status?: MCPStatus
}

export interface AuditRecord {
  seq_id: number
  timestamp: string
  profile_id: string
  profile_name?: string
  action: string
  actor: AuditActor
  details?: Record<string, any>
  prev_hash: string
  hash: string
}

export interface AuditVerification {
  valid: boolean
  total_records: number
  checked_at: string | null
  head_hash: string
  error?: string | null
  checking?: boolean
}

export interface AuditRecordsResponse {
  status: string
  records: AuditRecord[]
  total: number
  page: number
  limit: number
  error?: string
}

export interface AuditResetResponse {
  status: string
  message?: string
  backup?: string
  error?: string
  confirmation_required?: boolean
  ticket_id?: string
  token?: string
}

export interface ConfigEncryptionResponse {
  is_encrypted: boolean
  has_daemon_passphrase: boolean
  warning?: string
  config_file?: string
  error?: string
}

export interface PendingDeletionsData {
  has_deletions: boolean
  total_count: number
  source: string
  target_action: string
  condition?: string
  error_type?: string
  message?: string
  files: string[]
  timestamp?: number
  profile_id?: string
  zero_delta?: boolean
  ticket_id?: string
  confirmation_token?: string
  expires_at?: string
}

export interface PendingDeletionCandidate {
  path: string
  selected?: boolean
}
