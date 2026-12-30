import { describe, it, expect } from 'vitest'
import { ref } from 'vue'
import {
  getAutoExcludePatterns,
  isOneDriveProfile,
  synthesizeProfileCliPreview,
  useProfileCliPreview,
} from './useProfileCliPreview'
import type { Profile } from '../types/models'

describe('useProfileCliPreview auto-excludes and CLI synthesis', () => {
  it('detects OneDrive profiles by remoteType, remote name, or provider option key', () => {
    expect(isOneDriveProfile({ remote: 'mycloud' }, 'onedrive')).toBe(true)
    expect(isOneDriveProfile({ remote: 'onedrive_personal' }, 'generic')).toBe(true)
    expect(
      isOneDriveProfile(
        { remote: 'mycloud', flags: { provider_options: { onedrive_delta: 'true' } } },
        'generic'
      )
    ).toBe(true)
    expect(isOneDriveProfile({ remote: 'gdrive' }, 'drive')).toBe(false)
  })

  it('returns built-in and OneDrive auto-excludes and deduplicates user-provided patterns', () => {
    const base: Partial<Profile> = { remote: 'od_remote' }
    expect(getAutoExcludePatterns(base, 'onedrive', [])).toEqual([
      { pattern: '.review_backups/**', reason: 'built-in' },
      { pattern: 'Personal Vault/**', reason: 'OneDrive' },
    ])

    expect(
      getAutoExcludePatterns(base, 'onedrive', ['/.review_backups/**', 'Personal Vault/**'])
    ).toEqual([])

    expect(getAutoExcludePatterns({ remote: 'gdrive' }, 'drive', [])).toEqual([
      { pattern: '.review_backups/**', reason: 'built-in' },
    ])
  })

  it('synthesizes canary flags, quoted auto-excludes, and user excludes in CLI preview', () => {
    const profile: Partial<Profile> = {
      local_path: '/data/onedrive_remote',
      remote: 'onedrive_remote',
      flags: {
        compare_mode: 'size,modtime',
        conflict_resolve: 'newer',
      },
      safety: {
        canary_validation: true,
        delete_threshold_pct: 50,
        failure_threshold: 3,
      },
    }

    const cli = synthesizeProfileCliPreview(profile, [], {
      remoteType: 'onedrive',
      excludePatterns: ['*.tmp', 'cache dir/**'],
    })

    expect(cli).toContain('--check-access --check-filename RCLONE_TEST')
    expect(cli).toContain('--compare size,modtime')
    expect(cli).toContain('--conflict-resolve newer')
    expect(cli).toContain('--max-delete 50%')
    expect(cli).toContain('--exclude .review_backups/**')
    expect(cli).toContain('--exclude "Personal Vault/**"')
    expect(cli).toContain('--exclude *.tmp')
    expect(cli).toContain('--exclude "cache dir/**"')
  })

  it('reactively updates preview when excludeInput or remoteType changes', () => {
    const profile = ref<Partial<Profile>>({
      local_path: '/data/sync',
      remote: 'cloud',
    })
    const activeProviderOptions = ref([])
    const remoteType = ref('drive')
    const excludeInput = ref('*.log')

    const { synthesizedCliPreview } = useProfileCliPreview(
      profile,
      activeProviderOptions,
      remoteType,
      excludeInput
    )

    expect(synthesizedCliPreview.value).toContain('--exclude .review_backups/**')
    expect(synthesizedCliPreview.value).not.toContain('Personal Vault')
    expect(synthesizedCliPreview.value).toContain('--exclude *.log')

    remoteType.value = 'onedrive'
    expect(synthesizedCliPreview.value).toContain('--exclude "Personal Vault/**"')

    excludeInput.value = 'Personal Vault/**, *.bak'
    expect(synthesizedCliPreview.value.match(/Personal Vault/g)?.length).toBe(1)
    expect(synthesizedCliPreview.value).toContain('--exclude *.bak')
  })
})
