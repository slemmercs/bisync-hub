import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import ModalIntegrityVerify from './ModalIntegrityVerify.vue'
import { useProfilesStore } from '../stores/profiles'

const mockToast = {
  success: vi.fn(),
  error: vi.fn(),
  warn: vi.fn(),
  info: vi.fn(),
}

vi.mock('../composables/useToastNotification', () => ({
  useToastNotification: () => mockToast,
}))

describe('ModalIntegrityVerify.vue', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.useFakeTimers()
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('ignores stale triggerIntegrityCheck response after switching profiles', async () => {
    const profilesStore = useProfilesStore()
    profilesStore.profiles = [
      { id: 'prof-a', name: 'A', remote: 'drive', local_path: '/tmp/a', enabled: true, safety: { integrity_audit_schedule: 'disabled' } } as any,
      { id: 'prof-b', name: 'B', remote: 'drive', local_path: '/tmp/b', enabled: true, safety: { integrity_audit_schedule: 'daily' } } as any,
    ]

    let resolveTrigger!: (val: any) => void
    profilesStore.fetchIntegrityStatus = vi.fn().mockRejectedValue(new Error('not found'))
    profilesStore.triggerIntegrityCheck = vi.fn().mockImplementation(
      () => new Promise((resolve) => { resolveTrigger = resolve })
    )

    const wrapper = mount(ModalIntegrityVerify, {
      global: {
        stubs: {
          Dialog: {
            props: ['visible'],
            template: '<div v-if="visible"><slot /></div>',
          },
        },
      },
    })

    profilesStore.openIntegrityModal('prof-a')
    await flushPromises()

    const runBtn = wrapper.findAll('button').find((b) => b.text().includes('Run Integrity Check'))
    expect(runBtn).toBeDefined()
    await runBtn!.trigger('click')

    // Switch to prof-b while prof-a trigger is still in flight
    profilesStore.integrityTargetProfileId = 'prof-b'
    await nextTick()
    await flushPromises()

    resolveTrigger({ status: 'running', profile_id: 'prof-a', job_id: 101 })
    await flushPromises()

    expect(mockToast.success).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain('101')
  })

  it('shows toast error when polled integrity check finishes with failed status', async () => {
    const profilesStore = useProfilesStore()
    profilesStore.profiles = [
      { id: 'prof-a', name: 'A', remote: 'drive', local_path: '/tmp/a', enabled: true, safety: { integrity_audit_schedule: 'disabled' } } as any,
    ]

    profilesStore.fetchIntegrityStatus = vi
      .fn()
      .mockResolvedValueOnce({ status: 'running', profile_id: 'prof-a', job_id: 55 })
      .mockResolvedValueOnce({ status: 'failed', profile_id: 'prof-a', job_id: 55, error: 'verification job timed out' })

    mount(ModalIntegrityVerify, {
      global: {
        stubs: {
          Dialog: {
            props: ['visible'],
            template: '<div v-if="visible"><slot /></div>',
          },
        },
      },
    })

    profilesStore.openIntegrityModal('prof-a')
    await flushPromises()

    vi.advanceTimersByTime(1600)
    await flushPromises()

    expect(mockToast.error).toHaveBeenCalledWith('verification job timed out')
  })
})
