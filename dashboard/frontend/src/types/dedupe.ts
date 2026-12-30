import type {
  DedupeStageAction,
  DedupeBatchApplyRequest,
  DedupeBatchApplyResponse,
  DedupeRequest,
  DedupeResponse,
} from './models.gen'

export type {
  DedupeStageAction,
  DedupeBatchApplyRequest,
  DedupeBatchApplyResponse,
  DedupeRequest,
  DedupeResponse,
}

export type DedupeMode = 'list' | 'oldest' | 'newest' | 'rename' | 'largest' | 'smallest'

export interface DedupeCandidate {
  id: string
  name: string
  path: string
  size?: number
  modTime?: string
  hash?: string
  stagedAction?: 'keep' | 'delete' | 'rename'
  newPath?: string
  isLocal?: boolean
}

export interface DuplicateGroup {
  hashOrName: string
  title: string
  files: DedupeCandidate[]
  resolved?: boolean
}

export interface StagedActionEntry extends DedupeStageAction {
  key: string
}

export interface DedupeScanCache {
  remote: string
  path: string
  mode: DedupeMode
  byHash: boolean
  dedupeBoth: boolean
  hasher_accelerated?: boolean
  rawOutput: string
  parsed: any
  runId: string | null
  timestamp: number
}

export interface DedupeBatchProgress {
  total: number
  completed: number
  percent: number
  currentAction: string
  status: 'idle' | 'running' | 'complete' | 'error'
}

export interface DedupeBatchAction {
  action: 'delete' | 'rename' | 'keep'
  path: string
  new_path?: string
}

export interface DedupeBatchRequest {
  remote: string
  actions: DedupeBatchAction[]
  trigger_resync?: boolean
}

// Re-export remote wizard and provider catalog types from remotes module
export { isOAuthProvider } from './remotes'
export type {
  ProviderOption,
  ProviderCatalogItem,
  ProviderCatalogResponse,
  CreateRemotePayload,
  WizardConfigForm,
} from './remotes'

