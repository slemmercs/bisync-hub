import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ModalRemoteReconnect from './ModalRemoteReconnect.vue'
import { useRemotesStore } from '../stores/remotes'

// Mock PrimeVue Dialog
vi.mock('primevue/dialog', () => ({
  default: {
    name: 'Dialog',
    props: ['visible'],
    emits: ['update:visible'],
    template: `
      <div v-if="visible" class="p-dialog-mock" data-testid="dialog">
        <slot name="header"></slot>
        <slot></slot>
      </div>
    `,
  },
}))

describe('ModalRemoteReconnect.vue (FINDING-FE-23)', () => {
  let pinia: ReturnType<typeof createPinia>

  beforeEach(() => {
    pinia = createPinia()
    setActivePinia(pinia)
  })

  it('cancelling authorization calls cancelReconnect and immediately closes modal', async () => {
    const remotesStore = useRemotesStore()
    remotesStore.reconnectModal = {
      show: true,
      remote: 'my-drive',
      loading: true,
      headlessRequired: false,
      authorizeCommand: null,
      tokenInput: '',
      submittingToken: false,
      tokenError: null,
      configState: null,
      configOption: null,
      submittingConfig: false,
      configError: null,
      error: null,
      msg: 'Waiting for authorization...',
      authUrl: 'http://localhost:53682/auth',
    }

    const cancelSpy = vi.spyOn(remotesStore, 'cancelReconnect').mockResolvedValue()

    const wrapper = mount(ModalRemoteReconnect, {
      global: {
        plugins: [pinia],
      },
    })

    const cancelBtn = wrapper.findAll('button').find((b) => b.text().includes('Cancel Authorization'))
    expect(cancelBtn).toBeDefined()
    await cancelBtn!.trigger('click')

    expect(cancelSpy).toHaveBeenCalledWith('my-drive')
    expect(remotesStore.reconnectModal.show).toBe(false)
  })

  it('cancelling authorization when remote is empty calls stopOAuth and closes modal', async () => {
    const remotesStore = useRemotesStore()
    remotesStore.reconnectModal = {
      show: true,
      remote: '',
      loading: true,
      headlessRequired: false,
      authorizeCommand: null,
      tokenInput: '',
      submittingToken: false,
      tokenError: null,
      configState: null,
      configOption: null,
      submittingConfig: false,
      configError: null,
      error: null,
      msg: 'Authorizing...',
      authUrl: null,
    }

    const stopSpy = vi.spyOn(remotesStore, 'stopOAuth').mockResolvedValue()

    const wrapper = mount(ModalRemoteReconnect, {
      global: {
        plugins: [pinia],
      },
    })

    const cancelBtn = wrapper.findAll('button').find((b) => b.text().includes('Cancel Authorization'))
    expect(cancelBtn).toBeDefined()
    await cancelBtn!.trigger('click')

    expect(stopSpy).toHaveBeenCalled()
    expect(remotesStore.reconnectModal.show).toBe(false)
  })

  it('closes modal even if cancelReconnect throws an error (finally safety)', async () => {
    const remotesStore = useRemotesStore()
    remotesStore.reconnectModal = {
      show: true,
      remote: 'failing-remote',
      loading: true,
      headlessRequired: false,
      authorizeCommand: null,
      tokenInput: '',
      submittingToken: false,
      tokenError: null,
      configState: null,
      configOption: null,
      submittingConfig: false,
      configError: null,
      error: null,
      msg: 'Waiting...',
      authUrl: null,
    }

    vi.spyOn(remotesStore, 'cancelReconnect').mockRejectedValue(new Error('Network glitch'))

    const wrapper = mount(ModalRemoteReconnect, {
      global: {
        plugins: [pinia],
      },
    })

    const cancelBtn = wrapper.findAll('button').find((b) => b.text().includes('Cancel Authorization'))
    expect(cancelBtn).toBeDefined()
    await cancelBtn!.trigger('click')

    expect(remotesStore.reconnectModal.show).toBe(false)
  })

  it('renders copyable authorize command and submits pasted token in headless mode', async () => {
    const remotesStore = useRemotesStore()
    remotesStore.reconnectModal = {
      show: true,
      remote: 'gdrive',
      loading: false,
      headlessRequired: true,
      authorizeCommand: 'rclone authorize "drive"',
      tokenInput: '{"access_token":"tok123"}',
      submittingToken: false,
      tokenError: null,
      configState: null,
      configOption: null,
      submittingConfig: false,
      configError: null,
      error: null,
      msg: 'Headless/Docker environment detected.',
      authUrl: null,
    }

    const submitSpy = vi.spyOn(remotesStore, 'submitRemoteToken').mockResolvedValue(true)

    const wrapper = mount(ModalRemoteReconnect, {
      global: {
        plugins: [pinia],
      },
    })

    expect(wrapper.text()).toContain('Paste OAuth Token')
    expect(wrapper.text()).toContain('rclone authorize "drive"')

    const saveBtn = wrapper.findAll('button').find((b) => b.text().includes('Save Token'))
    expect(saveBtn).toBeDefined()
    await saveBtn!.trigger('click')

    expect(submitSpy).toHaveBeenCalledWith('gdrive', '{"access_token":"tok123"}')
  })

  it('clears pasted token and error when dismissed via dialog update:visible', async () => {
    const remotesStore = useRemotesStore()
    remotesStore.reconnectModal = {
      show: true,
      remote: 'gdrive',
      loading: false,
      headlessRequired: true,
      authorizeCommand: 'rclone authorize "drive"',
      tokenInput: '{"access_token":"secret-tok"}',
      submittingToken: false,
      tokenError: 'Previous error',
      configState: null,
      configOption: null,
      submittingConfig: false,
      configError: null,
      error: null,
      msg: 'Paste token',
      authUrl: null,
    }

    const wrapper = mount(ModalRemoteReconnect, {
      global: { plugins: [pinia] },
    })

    const dialog = wrapper.findComponent({ name: 'Dialog' })
    dialog.vm.$emit('update:visible', false)
    await wrapper.vm.$nextTick()

    expect(remotesStore.reconnectModal.show).toBe(false)
    expect(remotesStore.reconnectModal.tokenInput).toBe('')
    expect(remotesStore.reconnectModal.tokenError).toBeNull()
  })
})
