import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import PrimeVue from 'primevue/config'
import ModalRemoteWizard from './ModalRemoteWizard.vue'
import { useRemotesStore } from '../stores/remotes'
import { useProfilesStore } from '../stores/profiles'
import type { ProviderCatalogItem } from '../types'

const driveProvider: ProviderCatalogItem = {
  name: 'drive',
  prefix: 'drive',
  description: 'Google Drive',
  category: 'popular',
  popular: true,
  supports_oauth: true,
}

const onedriveProvider: ProviderCatalogItem = {
  name: 'onedrive',
  prefix: 'onedrive',
  description: 'Microsoft OneDrive',
  category: 'popular',
  popular: true,
  supports_oauth: true,
}

describe('ModalRemoteWizard.vue', () => {
  let pinia: ReturnType<typeof createPinia>

  beforeEach(() => {
    pinia = createPinia()
    setActivePinia(pinia)
    vi.clearAllMocks()
  })

  function mountWizard() {
    const remotesStore = useRemotesStore()
    remotesStore.providers = [driveProvider, onedriveProvider]
    remotesStore.wizardOpen = true

    const wrapper = mount(ModalRemoteWizard, {
      global: {
        plugins: [PrimeVue, pinia],
        stubs: {
          Dialog: {
            props: ['visible'],
            template: `<div v-if="visible"><slot name="header" /><slot /></div>`,
          },
          WizardStepProviderSelect: {
            props: ['providers'],
            template: `
              <div>
                <button
                  v-for="p in providers"
                  :key="p.name"
                  type="button"
                  :data-provider="p.name"
                  @click="$emit('select', p)"
                >{{ p.name }}</button>
              </div>
            `,
          },
          WizardStepConfigure: {
            props: ['provider', 'form'],
            template: `
              <div>
                <span data-testid="provider">{{ provider?.name }}</span>
                <input data-testid="remote-name" v-model="form.remoteName" />
                <button type="button" data-testid="change-provider" @click="$emit('change-provider')">Change</button>
              </div>
            `,
          },
          WizardStepReview: {
            props: ['provider', 'form', 'errorMsg'],
            template: `<div data-testid="review">{{ form.remoteName }}</div>`,
          },
        },
      },
    })

    return { wrapper, remotesStore }
  }

  it('updates default remoteName when switching providers', async () => {
    const { wrapper } = mountWizard()

    await wrapper.find('[data-provider="drive"]').trigger('click')
    expect((wrapper.find('[data-testid="remote-name"]').element as HTMLInputElement).value).toBe('drive_remote')

    await wrapper.find('[data-testid="change-provider"]').trigger('click')
    await wrapper.find('[data-provider="onedrive"]').trigger('click')
    expect(wrapper.find('[data-testid="provider"]').text()).toBe('onedrive')
    expect((wrapper.find('[data-testid="remote-name"]').element as HTMLInputElement).value).toBe('onedrive_remote')
  })

  it('preserves a custom remoteName when switching providers', async () => {
    const { wrapper } = mountWizard()

    await wrapper.find('[data-provider="drive"]').trigger('click')
    await wrapper.find('[data-testid="remote-name"]').setValue('my_work_cloud')

    await wrapper.find('[data-testid="change-provider"]').trigger('click')
    await wrapper.find('[data-provider="onedrive"]').trigger('click')
    expect((wrapper.find('[data-testid="remote-name"]').element as HTMLInputElement).value).toBe('my_work_cloud')
  })

  it('does not include unknown encrypted_overlay field in createRemote payload', async () => {
    const { wrapper, remotesStore } = mountWizard()
    const profilesStore = useProfilesStore()
    const createRemoteSpy = vi.spyOn(remotesStore, 'createRemote').mockResolvedValue({} as any)
    vi.spyOn(remotesStore, 'fetchRemotes').mockResolvedValue(undefined)
    vi.spyOn(remotesStore, 'reconnectRemote').mockResolvedValue(undefined)
    vi.spyOn(profilesStore, 'fetchProfiles').mockResolvedValue(undefined)

    await wrapper.find('[data-provider="onedrive"]').trigger('click')
    const nextBtn = wrapper.findAll('button').find(b => b.text().includes('Next Step'))
    await nextBtn!.trigger('click')

    const deployBtn = wrapper.findAll('button').find(b => b.text().includes('Deploy Remote'))
    await deployBtn!.trigger('click')

    expect(createRemoteSpy).toHaveBeenCalledTimes(1)
    const sentPayload = createRemoteSpy.mock.calls[0][0] as Record<string, any>
    expect(sentPayload.encrypt_remote).toBe(false)
    expect('encrypted_overlay' in sentPayload).toBe(false)
  })

  it('does not call fetchRemotes(true) when createRemote returns config_step_required', async () => {
    const { wrapper, remotesStore } = mountWizard()
    vi.spyOn(remotesStore, 'createRemote').mockResolvedValue({
      status: 'config_step_required',
      config_state: 'choose_type_done',
      next_step: 'Select drive type',
    } as any)
    const fetchRemotesSpy = vi.spyOn(remotesStore, 'fetchRemotes').mockResolvedValue(undefined)

    await wrapper.find('[data-provider="onedrive"]').trigger('click')
    const nextBtn = wrapper.findAll('button').find(b => b.text().includes('Next Step'))
    await nextBtn!.trigger('click')

    const deployBtn = wrapper.findAll('button').find(b => b.text().includes('Deploy Remote'))
    await deployBtn!.trigger('click')

    expect(fetchRemotesSpy).not.toHaveBeenCalled()
    expect(remotesStore.wizardOpen).toBe(true)
  })
})
