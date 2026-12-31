import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../composables/useToastNotification', () => ({
  useToastNotification: () => ({
    success: vi.fn(),
    error: vi.fn(),
    warn: vi.fn(),
    info: vi.fn(),
  }),
}))

import ProfileManagerModal from './ProfileManagerModal.vue'
import { useProfilesStore } from '../stores/profiles'

describe('ProfileManagerModal @sync target (#142)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('triggers sync for the clicked profile rather than the selected profile', async () => {
    const profilesStore = useProfilesStore()
    profilesStore.profiles = [
      { id: 'prof_a', name: 'Alpha Sync', enabled: true, local_path: '/a', remote: 'rem_a', remote_path: '' } as any,
      { id: 'prof_b', name: 'Beta Sync', enabled: true, local_path: '/b', remote: 'rem_b', remote_path: '' } as any,
    ]
    profilesStore.selectedProfileId = 'prof_a'
    profilesStore.profileModalOpen = true
    profilesStore.profileModalMode = 'list'

    const triggerSyncSpy = vi.spyOn(profilesStore, 'triggerSync').mockResolvedValue({ status: 'ok' })

    const wrapper = mount(ProfileManagerModal, {
      props: { visible: true },
      global: {
        stubs: {
          Dialog: { template: '<div><slot /><slot name="header" /></div>' },
        },
      },
    })

    const betaSyncBtn = wrapper.find('button[title=\'Sync "Beta Sync"\']')
    expect(betaSyncBtn.exists()).toBe(true)

    await betaSyncBtn.trigger('click')
    expect(triggerSyncSpy).toHaveBeenCalledTimes(1)
    expect(triggerSyncSpy).toHaveBeenCalledWith({ profileId: 'prof_b' })
  })
})
