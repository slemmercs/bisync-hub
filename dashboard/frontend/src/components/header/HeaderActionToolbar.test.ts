import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../../composables/useToastNotification', () => ({
  useToastNotification: () => ({
    success: vi.fn(),
    error: vi.fn(),
    warn: vi.fn(),
    info: vi.fn(),
  }),
}))

import HeaderActionToolbar from './HeaderActionToolbar.vue'
import { useProfilesStore } from '../../stores/profiles'
import { useTelemetryStore } from '../../stores/telemetry'
import { useReviewStore } from '../../stores/review'
import { useBandwidthStore } from '../../stores/bandwidth'
import { useFSMStore } from '../../stores/fsm'

describe('HeaderActionToolbar safety review CTA', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    const bandwidthStore = useBandwidthStore()
    vi.spyOn(bandwidthStore, 'startPolling').mockImplementation(() => {})
    vi.spyOn(bandwidthStore, 'stopPolling').mockImplementation(() => {})
  })

  it('routes a single cross-profile review alert directly to review_profile_id', async () => {
    const profilesStore = useProfilesStore()
    const telemetryStore = useTelemetryStore()
    const reviewStore = useReviewStore()
    const fsmStore = useFSMStore()

    profilesStore.profiles = [
      { id: 'prof_backup', name: 'Automated Backup Archive', enabled: true } as any,
      { id: 'prof_sandbox', name: 'Sandbox Primary Sync', enabled: true } as any,
    ]
    profilesStore.selectedProfileId = 'prof_backup'
    fsmStore.setActiveProfile('prof_backup')

    telemetryStore.telemetry = {
      has_review: true,
      review_pending: true,
      review_profile_id: 'prof_sandbox',
    } as any

    const openSpy = vi.spyOn(reviewStore, 'openModal').mockImplementation(() => {})

    const wrapper = mount(HeaderActionToolbar, {
      props: { activeTab: 'explorer' },
      global: { stubs: { BandwidthPopover: true } },
    })

    const alertBtn = wrapper.findAll('button').find((b) => b.text().includes('Sandbox Primary Sync'))
    expect(alertBtn).toBeDefined()
    expect(alertBtn!.text()).toContain('Review Required')

    await alertBtn!.trigger('click')
    expect(openSpy).toHaveBeenCalledTimes(1)
    expect(openSpy).toHaveBeenCalledWith('prof_sandbox', 'conflicts')
  })

  it('shows a multi-profile dropdown when multiple safety barriers are active', async () => {
    const profilesStore = useProfilesStore()
    const telemetryStore = useTelemetryStore()
    const reviewStore = useReviewStore()
    const fsmStore = useFSMStore()

    profilesStore.profiles = [
      { id: 'prof_backup', name: 'Automated Backup Archive', enabled: true } as any,
      { id: 'prof_sandbox', name: 'Sandbox Primary Sync', enabled: true } as any,
    ]
    profilesStore.selectedProfileId = 'prof_backup'
    fsmStore.setActiveProfile('prof_backup')

    telemetryStore.telemetry = {
      has_review: true,
      review_pending: true,
      review_profile_id: 'prof_sandbox',
    } as any
    telemetryStore.pendingDeletions = {
      has_deletions: true,
      total_count: 12,
      source: 'Bisync',
      target_action: 'Review',
      profile_id: 'prof_backup',
      files: ['a.txt'],
    }

    const openSpy = vi.spyOn(reviewStore, 'openModal').mockImplementation(() => {})

    const wrapper = mount(HeaderActionToolbar, {
      props: { activeTab: 'explorer' },
      global: { stubs: { BandwidthPopover: true } },
    })

    const triggerBtn = wrapper.findAll('button').find((b) => b.text().includes('Safety Reviews (2)'))
    expect(triggerBtn).toBeDefined()
    expect(triggerBtn!.attributes('aria-haspopup')).toBe('menu')
    expect(triggerBtn!.attributes('aria-expanded')).toBe('false')

    // First click opens dropdown rather than immediately opening the modal
    await triggerBtn!.trigger('click')
    expect(openSpy).not.toHaveBeenCalled()
    expect(triggerBtn!.attributes('aria-expanded')).toBe('true')
    expect(wrapper.text()).toContain('Pending Safety Reviews')

    const deletionsItem = wrapper.findAll('button').find((b) => b.text().includes('Mass Deletions'))
    expect(deletionsItem).toBeDefined()
    await deletionsItem!.trigger('click')

    expect(openSpy).toHaveBeenCalledWith('prof_backup', 'deletions')
  })

  it('does not mislabel a conflict review as resync when a different profile holds RESYNC_BASELINE', async () => {
    const profilesStore = useProfilesStore()
    const telemetryStore = useTelemetryStore()
    const reviewStore = useReviewStore()
    const fsmStore = useFSMStore()

    profilesStore.profiles = [
      { id: 'prof_a', name: 'Alpha Sync', enabled: true } as any,
      { id: 'prof_b', name: 'Beta Sync', enabled: true } as any,
    ]
    profilesStore.selectedProfileId = 'prof_a'
    fsmStore.setActiveProfile('prof_a')

    telemetryStore.telemetry = {
      has_review: true,
      review_pending: true,
      review_profile_id: 'prof_a',
    } as any
    telemetryStore.pendingDeletions = {
      has_deletions: true,
      condition: 'RESYNC_BASELINE',
      total_count: 3,
      source: 'Bisync',
      target_action: 'Resync',
      profile_id: 'prof_b',
      files: ['x.txt'],
    } as any

    const openSpy = vi.spyOn(reviewStore, 'openModal').mockImplementation(() => {})

    const wrapper = mount(HeaderActionToolbar, {
      props: { activeTab: 'explorer' },
      global: { stubs: { BandwidthPopover: true } },
    })

    const triggerBtn = wrapper.findAll('button').find((b) => b.text().includes('Safety Reviews (2)'))
    expect(triggerBtn).toBeDefined()
    await triggerBtn!.trigger('click')

    const conflictItem = wrapper.findAll('button').find((b) => b.text().includes('Alpha Sync'))
    expect(conflictItem).toBeDefined()
    expect(conflictItem!.text()).toContain('Conflict Review')
    await conflictItem!.trigger('click')
    expect(openSpy).toHaveBeenCalledWith('prof_a', 'conflicts')
  })

  it('disables the sync button when no active profile is loaded and names the active profile when loaded', async () => {
    const profilesStore = useProfilesStore()
    const fsmStore = useFSMStore()

    profilesStore.profiles = []
    profilesStore.selectedProfileId = ''

    const wrapper = mount(HeaderActionToolbar, {
      props: { activeTab: 'fleet' },
      global: { stubs: { BandwidthPopover: true } },
    })

    const disabledSyncBtn = wrapper.findAll('button').find((b) => b.text().includes('Sync: No Profile'))
    expect(disabledSyncBtn).toBeDefined()
    expect(disabledSyncBtn!.attributes('disabled')).toBeDefined()
    expect(disabledSyncBtn!.attributes('title')).toBe('Select a profile to trigger sync')

    profilesStore.profiles = [{ id: 'prof_photos', name: 'Photos Archive', enabled: true } as any]
    profilesStore.selectedProfileId = 'prof_photos'
    fsmStore.setActiveProfile('prof_photos')
    await wrapper.vm.$nextTick()

    const activeSyncBtn = wrapper.findAll('button').find((b) => b.text().includes('Sync: Photos Archive'))
    expect(activeSyncBtn).toBeDefined()
    expect(activeSyncBtn!.attributes('disabled')).toBeUndefined()
    expect(activeSyncBtn!.attributes('title')).toBe('Sync "Photos Archive"')
  })
})
