import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import HelpDrawer from './HelpDrawer.vue'
import { useHelpStore } from '../stores/help'

describe('HelpDrawer - Self-Check & Redacted Diagnostic Bundle', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  function mountDrawer() {
    const store = useHelpStore()
    store.isOpen = true
    store.activeTab = 'diagnostics'
    return mount(HelpDrawer, {
      global: {
        stubs: {
          Drawer: {
            props: ['visible'],
            template: '<div v-if="visible"><slot name="header" /><slot /></div>',
          },
        },
      },
    })
  }

  it('runs self-check and renders status, message, and hint', async () => {
    const mockReport = {
      status: 'WARN',
      summary: { pass: 1, warn: 1, fail: 0, total: 2 },
      checks: [
        { id: 'rclone_bin', category: 'rclone', name: 'Rclone Binary', status: 'PASS', message: 'rclone v1.68.0 found' },
        { id: 'db_audit', category: 'database', name: 'Audit DB', status: 'WARN', message: 'not initialized yet', hint: 'Run bisync-hub audit verify' },
      ],
      system_info: {
        version: 'v1.0.0',
        go_version: 'go1.24',
        os: 'linux',
        arch: 'amd64',
        is_container: true,
        is_headless: true,
        euid: 1000,
        offline: false,
      },
      timestamp: '2026-12-30T00:00:00Z',
    }

    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      headers: new Headers({ 'Content-Type': 'application/json' }),
      json: async () => mockReport,
      text: async () => JSON.stringify(mockReport),
    })
    globalThis.fetch = fetchMock as any

    const wrapper = mountDrawer()
    await wrapper.find('[data-test="run-selfcheck-btn"]').trigger('click')
    await flushPromises()

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/selfcheck',
      expect.objectContaining({
        method: 'GET',
      })
    )
    expect(wrapper.text()).toContain('Rclone Binary')
    expect(wrapper.text()).toContain('Audit DB')
    expect(wrapper.text()).toContain('Run bisync-hub audit verify')
    expect(wrapper.text()).toContain('Docker')
  })

  it('exports redacted diagnostic bundle with X-Dashboard-Request CSRF header', async () => {
    vi.useFakeTimers()
    const createObjectURL = vi.fn().mockReturnValue('blob:http://localhost/diag-zip')
    const revokeObjectURL = vi.fn()
    vi.stubGlobal('URL', { createObjectURL, revokeObjectURL })

    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      headers: new Headers({
        'Content-Type': 'application/zip',
        'Content-Disposition': 'attachment; filename="bisync-hub-diagnostics-test.zip"',
      }),
      blob: async () => new Blob(['zipdata'], { type: 'application/zip' }),
    })
    globalThis.fetch = fetchMock as any

    const wrapper = mountDrawer()
    await wrapper.find('[data-test="export-bundle-btn"]').trigger('click')
    await flushPromises()

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/selfcheck/export',
      expect.objectContaining({
        method: 'POST',
        headers: expect.objectContaining({
          'X-Dashboard-Request': '1',
        }),
      })
    )
    expect(createObjectURL).toHaveBeenCalled()
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1000)
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:http://localhost/diag-zip')
    vi.useRealTimers()
  })

  it('ignores stale out-of-order fetchSelfCheck responses', async () => {
    let resolveFirst!: (val: any) => void
    const firstPromise = new Promise((r) => { resolveFirst = r })
    const secondReport = {
      status: 'PASS',
      summary: { pass: 1, warn: 0, fail: 0, total: 1 },
      checks: [{ id: 'fresh', category: 'rclone', name: 'Fresh Check', status: 'PASS', message: 'latest result' }],
      system_info: { version: 'v1.0.0', go_version: 'go1.24', os: 'linux', arch: 'amd64', is_container: false, is_headless: true, euid: 1000, offline: true },
      timestamp: '2026-12-30T00:00:01Z',
    }
    const staleReport = {
      ...secondReport,
      checks: [{ id: 'stale', category: 'rclone', name: 'Stale Check', status: 'FAIL', message: 'older result' }],
    }

    const fetchMock = vi.fn()
      .mockImplementationOnce(() => firstPromise)
      .mockResolvedValueOnce({
        ok: true,
        status: 200,
        headers: new Headers({ 'Content-Type': 'application/json' }),
        json: async () => secondReport,
        text: async () => JSON.stringify(secondReport),
      })
    globalThis.fetch = fetchMock as any

    const store = useHelpStore()
    const p1 = store.fetchSelfCheck(false)
    const p2 = store.fetchSelfCheck(true)
    await p2
    resolveFirst({
      ok: true,
      status: 200,
      headers: new Headers({ 'Content-Type': 'application/json' }),
      json: async () => staleReport,
      text: async () => JSON.stringify(staleReport),
    })
    await p1

    expect(store.selfCheck?.checks?.[0]?.id).toBe('fresh')
  })
})
