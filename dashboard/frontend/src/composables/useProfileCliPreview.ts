import { computed, ref, type Ref } from 'vue'
import type { Profile } from '../types/models'
import type { ProviderOptionSchema } from '../data/provider-options-schema'

export function synthesizeProfileCliPreview(
  profile: Partial<Profile>,
  activeProviderOptions: ProviderOptionSchema[]
): string {
  const local = profile.local_path || '~/Sync'
  const cleanRem = (profile.remote || '').replace(/:+$/, '').trim()
  const remote = cleanRem ? `${cleanRem}:${profile.remote_path || ''}` : 'remote:'
  const flags = ['rclone', 'bisync', local, remote]
  if (profile.flags?.compare_mode) flags.push(`--compare ${profile.flags.compare_mode}`)
  if (profile.flags?.conflict_resolve) flags.push(`--conflict-resolve ${profile.flags.conflict_resolve}`)
  if (profile.safety?.delete_threshold_pct !== undefined) {
    flags.push(`--max-delete ${profile.safety.delete_threshold_pct}%`)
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
  activeProviderOptions: Ref<ProviderOptionSchema[]>
) {
  const cliCopied = ref(false)
  const cliExpanded = ref(false)

  const synthesizedCliPreview = computed(() =>
    synthesizeProfileCliPreview(profile.value, activeProviderOptions.value)
  )

  function copyCli() {
    navigator.clipboard.writeText(synthesizedCliPreview.value)
    cliCopied.value = true
    setTimeout(() => {
      cliCopied.value = false
    }, 2000)
  }

  return {
    cliCopied,
    cliExpanded,
    synthesizedCliPreview,
    copyCli,
  }
}
