import type {
  CreateRemoteBridgeRequest,
  ProviderCatalogItem as GenProviderCatalogItem,
  ProviderCatalogResponse,
  ProviderOption as GenProviderOption,
} from './models.gen'

export type { CreateRemoteBridgeRequest, ProviderCatalogResponse }
/**
 * Canonical remote creation payload, aliased directly from the Go AST-generated
 * `CreateRemoteBridgeRequest` in `models.gen.ts` to prevent schema drift.
 */
export type CreateRemotePayload = CreateRemoteBridgeRequest

/**
 * Compatibility type extending Go AST-generated `ProviderOption` with raw
 * PascalCase rclone RC response aliases normalized by DynamicProviderForm.vue.
 */
export type ProviderOption = Partial<GenProviderOption> & {
  name?: string
  help?: string
  provider?: string
  type?: string
  default?: any
  value?: string
  required?: boolean
  is_password?: boolean
  advanced?: boolean
  hide?: number
  examples?: Array<{ value: string; help: string }>
}

/**
 * Narrowed wrapper over Go AST-generated `ProviderCatalogItem` preserving the
 * category string union and compatibility `ProviderOption[]` array.
 */
export type ProviderCatalogItem = Omit<GenProviderCatalogItem, 'category' | 'options'> & {
  category: 'popular' | 'cloud' | 'object' | 'protocol' | 'virtual' | 'other'
  options?: ProviderOption[]
}

export interface WizardConfigForm {
  remoteName: string
  authMode: 'browser' | 'custom' | 'token'
  customClientId: string
  customClientSecret: string
  oauthToken: string
  providerParams: Record<string, any>
  encryptRemote: boolean
  cryptPassword: string
  cryptPassword2: string
  cryptFilenameEncryption: 'standard' | 'obfuscate' | 'off'
  accelerateHasher: boolean
  hasherHashes: string[]
  createProfile: boolean
  localPath: string
  remoteSubpath: string
  schedule: string
}

export function isOAuthProvider(p: ProviderCatalogItem | null | undefined): boolean {
  if (!p) return false
  if (p.supports_oauth) return true
  const oauthTypes = ['drive', 'onedrive', 'dropbox', 'box', 'pcloud', 'hubic', 'yandex', 'mailru', 'google photos', 'zoho']
  const name = (p.name || '').toLowerCase()
  const prefix = (p.prefix || '').toLowerCase()
  return oauthTypes.includes(name) || oauthTypes.includes(prefix)
}

export function isVirtualProvider(p: ProviderCatalogItem | string | null | undefined): boolean {
  if (!p) return false
  const name = typeof p === 'string' ? p.toLowerCase() : (p.name || p.prefix || '').toLowerCase()
  return ['crypt', 'hasher', 'alias', 'chunker', 'compress', 'union', 'combine'].includes(name)
}

export function isBisyncIncompatible(p: ProviderCatalogItem | string | null | undefined): boolean {
  if (!p) return false
  const name = typeof p === 'string' ? p.toLowerCase() : (p.name || p.prefix || '').toLowerCase()
  return ['union', 'combine'].includes(name)
}

export function isBucketBasedProvider(p: ProviderCatalogItem | string | null | undefined): boolean {
  if (!p) return false
  const name = typeof p === 'string' ? p.toLowerCase() : (p.name || p.prefix || '').toLowerCase()
  return ['s3', 'b2', 'gcs', 'azureblob', 'swift'].includes(name)
}

export interface RemoteOverlayInfo {
  name: string
  type: string
}


