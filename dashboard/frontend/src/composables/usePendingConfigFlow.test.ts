import { describe, it, expect, vi } from 'vitest'
import { usePendingConfigFlow, type ContinueConfigResult } from './usePendingConfigFlow'

describe('usePendingConfigFlow', () => {
  it('advances stepCount across multi-step prompts and resets on completion', async () => {
    const continueConfig = vi
      .fn()
      .mockResolvedValueOnce({
        status: 'config_step_required',
        config_state: 'choose_region',
        config_option: { name: 'region', help: 'Pick region' },
        msg: 'Pick region',
      })
      .mockResolvedValueOnce({ status: 'ok' })

    const onNextStep = vi.fn()
    const onComplete = vi.fn()
    const flow = usePendingConfigFlow({ continueConfig, onNextStep, onComplete })

    flow.start('onedrive_remote', 'choose_type', { name: 'config_type' })
    expect(flow.stepCount.value).toBe(1)

    await flow.submitStep('onedrive')
    expect(flow.stepCount.value).toBe(2)
    expect(flow.configState.value).toBe('choose_region')
    expect(onNextStep).toHaveBeenCalledTimes(1)

    await flow.submitStep('global')
    expect(flow.stepCount.value).toBe(1)
    expect(flow.remote.value).toBeNull()
    expect(flow.configState.value).toBeNull()
    expect(onComplete).toHaveBeenCalledTimes(1)
  })

  it('ignores stale responses after reset()', async () => {
    let resolveDeferred!: (v: ContinueConfigResult) => void
    const deferred = new Promise<ContinueConfigResult>((resolve) => {
      resolveDeferred = resolve
    })
    const flow = usePendingConfigFlow({
      continueConfig: () => deferred,
    })

    flow.start('remote-a', 'choose_type')
    const inFlight = flow.submitStep('onedrive')
    expect(flow.submitting.value).toBe(true)

    flow.reset()
    expect(flow.submitting.value).toBe(false)
    expect(flow.stepCount.value).toBe(1)

    resolveDeferred({
      status: 'config_step_required',
      config_state: 'stale_step',
    })
    await inFlight

    expect(flow.configState.value).toBeNull()
    expect(flow.stepCount.value).toBe(1)
  })

  it('ignores re-entrant submitStep() calls while submitting is true', async () => {
    let resolveDeferred!: (v: ContinueConfigResult) => void
    const deferred = new Promise<ContinueConfigResult>((resolve) => {
      resolveDeferred = resolve
    })
    const continueConfig = vi.fn(() => deferred)
    const flow = usePendingConfigFlow({ continueConfig })

    flow.start('onedrive_remote', 'choose_drive')
    const first = flow.submitStep('drv-1')
    const second = flow.submitStep('drv-2')

    expect(continueConfig).toHaveBeenCalledTimes(1)
    expect(await second).toBeNull()

    resolveDeferred({ status: 'success' })
    await first
    expect(flow.submitting.value).toBe(false)
  })
})
