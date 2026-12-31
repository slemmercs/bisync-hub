import { computed, getCurrentScope, onScopeDispose, ref, type Ref } from 'vue'
import type { Profile } from '../types/models'
import type { ProviderOptionSchema } from '../data/provider-options-schema'
import { splitExcludePatterns } from '../utils/globUtils'

export interface AutoExcludeEntry {
  pattern: string
  reason: string
}

export function isOneDriveProfile(
  profile: Partial<Profile>,
  remoteType?: string
): boolean {
  if (remoteType && remoteType.toLowerCase() === 'onedrive') {
    return true
  }
  if ((profile.remote || '').toLowerCase().includes('onedrive')) {
    return true
  }
  const provOpts = profile.flags?.provider_options || {}
  for (const key of Object.keys(provOpts)) {
    if (key.toLowerCase().startsWith('onedrive_')) {
      return true
    }
  }
  return false
}

export function getAutoExcludePatterns(
  profile: Partial<Profile>,
  remoteType?: string,
  userExcludes?: string[]
): AutoExcludeEntry[] {
  const existing = new Set(
    (userExcludes ?? profile.exclude_patterns ?? [])
      .map((p) => p.trim())
      .filter(Boolean)
  )
  const entries: AutoExcludeEntry[] = []

  if (!existing.has('.review_backups/**') && !existing.has('/.review_backups/**')) {
    entries.push({ pattern: '.review_backups/**', reason: 'built-in' })
  }
  if (
    isOneDriveProfile(profile, remoteType) &&
    !existing.has('Personal Vault/**') &&
    !existing.has('/Personal Vault/**')
  ) {
    entries.push({ pattern: 'Personal Vault/**', reason: 'OneDrive' })
  }

  return entries
}

function formatExcludeFlag(pattern: string): string {
  return /\s/.test(pattern) ? `--exclude "${pattern}"` : `--exclude ${pattern}`
}

export function synthesizeProfileCliPreview(
  profile: Partial<Profile>,
  activeProviderOptions: ProviderOptionSchema[],
  options?: { remoteType?: string; excludePatterns?: string[] }
): string {
  const local = profile.local_path || '~/Sync'
  const cleanRem = (profile.remote || '').replace(/:+$/, '').trim()
  const remote = cleanRem ? `${cleanRem}:${profile.remote_path || ''}` : 'remote:'
  const isOneWayCopy = profile.engine_mode === 'one_way_copy'
  const flags = ['rclone', isOneWayCopy ? 'copy' : 'bisync', local, remote]
  if (!isOneWayCopy) {
    if (profile.safety?.canary_validation) {
      flags.push('--check-access', '--check-filename', 'RCLONE_TEST')
    }
    if (profile.flags?.compare_mode) flags.push(`--compare ${profile.flags.compare_mode}`)
    if (profile.flags?.conflict_resolve) flags.push(`--conflict-resolve ${profile.flags.conflict_resolve}`)
    if (profile.safety?.delete_threshold_pct !== undefined) {
      flags.push(`--max-delete ${profile.safety.delete_threshold_pct}%`)
    }
  }
  const userExcludes = (options?.excludePatterns ?? profile.exclude_patterns ?? [])
    .map((p) => p.trim())
    .filter(Boolean)
  for (const auto of getAutoExcludePatterns(profile, options?.remoteType, userExcludes)) {
    flags.push(formatExcludeFlag(auto.pattern))
  }
  for (const pattern of userExcludes) {
    flags.push(formatExcludeFlag(pattern))
  }
  const provOpts = profile.flags?.provider_options || {}
  for (const opt of activeProviderOptions) {
    const val = provOpts[opt.key]
    if (opt.type === 'bool' && (val === true || val === 'true')) flags.push(opt.flag)
    else if (opt.type !== 'bool' && val) flags.push(`${opt.flag}=${val}`)
  }
  if (profile.flags?.custom_flags) flags.push(profile.flags.custom_flags)
  return flags.join(' ')
}

export function useProfileCliPreview(
  profile: Ref<Partial<Profile>>,
  activeProviderOptions: Ref<ProviderOptionSchema[]>,
  remoteType?: Ref<string>,
  excludeInput?: Ref<string>
) {
  const cliCopied = ref(false)
  const cliExpanded = ref(false)

  const synthesizedCliPreview = computed(() =>
    synthesizeProfileCliPreview(profile.value, activeProviderOptions.value, {
      remoteType: remoteType?.value,
      excludePatterns: excludeInput ? splitExcludePatterns(excludeInput.value) : undefined,
    })
  )

  let copyTimer: ReturnType<typeof setTimeout> | null = null

  if (getCurrentScope()) {
    onScopeDispose(() => {
      if (copyTimer !== null) {
        clearTimeout(copyTimer)
        copyTimer = null
      }
    })
  }

  async function copyCli() {
    try {
      await navigator.clipboard.writeText(synthesizedCliPreview.value)
      cliCopied.value = true
      if (copyTimer !== null) {
        clearTimeout(copyTimer)
      }
      copyTimer = setTimeout(() => {
        cliCopied.value = false
        copyTimer = null
      }, 2000)
    } catch {
      cliCopied.value = false
    }
  }

  return {
    cliCopied,
    cliExpanded,
    synthesizedCliPreview,
    copyCli,
  }
}
