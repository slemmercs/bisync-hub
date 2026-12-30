import { ref, onUnmounted, getCurrentInstance } from 'vue'
import type { ConfigOption } from '../types/models.gen'

export interface ContinueConfigResult {
  status?: string
  config_state?: string
  config_option?: ConfigOption | null
  msg?: string
}

export interface UsePendingConfigFlowOptions {
  continueConfig: (remote: string, state: string, result: string) => Promise<ContinueConfigResult | null | undefined>
  getFallbackError?: () => string | null | undefined
  onNextStep?: (res: ContinueConfigResult) => void
  onComplete?: (res: ContinueConfigResult) => void
}

/**
 * Shared state machine for multi-step Rclone RC config/continue flows.
 * Owns step counting, submitting/error state, and a stale-response sequence guard
 * so closing or switching remotes never mutates the active modal state.
 */
export function usePendingConfigFlow(options: UsePendingConfigFlowOptions) {
  const remote = ref<string | null>(null)
  const configState = ref<string | null>(null)
  const configOption = ref<ConfigOption | null>(null)
  const stepCount = ref<number>(1)
  const submitting = ref<boolean>(false)
  const errorMsg = ref<string | null>(null)

  let seq = 0

  function invalidate() {
    seq += 1
    submitting.value = false
  }

  function reset() {
    invalidate()
    remote.value = null
    configState.value = null
    configOption.value = null
    stepCount.value = 1
    errorMsg.value = null
  }

  function start(remoteName: string, state: string | null, option?: ConfigOption | null) {
    invalidate()
    remote.value = remoteName
    configState.value = state
    configOption.value = option || null
    stepCount.value = 1
    errorMsg.value = null
  }

  async function submitStep(result: string, targetRemote?: string | null, targetState?: string | null) {
    if (submitting.value) return null
    const activeRemote = targetRemote ?? remote.value
    const activeState = targetState ?? configState.value
    if (!activeRemote || !activeState) return null

    const currentSeq = ++seq
    submitting.value = true
    errorMsg.value = null
    try {
      const res = await options.continueConfig(activeRemote, activeState, result)
      if (currentSeq !== seq) return null
      if (!res) {
        errorMsg.value =
          options.getFallbackError?.() || 'Failed to continue configuration.'
        return null
      }
      if (res.status === 'config_step_required' && res.config_state) {
        configState.value = res.config_state
        configOption.value = res.config_option || null
        stepCount.value += 1
        options.onNextStep?.(res)
        return res
      }
      reset()
      options.onComplete?.(res)
      return res
    } catch (e: any) {
      if (currentSeq !== seq) return null
      errorMsg.value = e?.message || 'Failed to continue configuration.'
      return null
    } finally {
      if (currentSeq === seq) {
        submitting.value = false
      }
    }
  }

  if (getCurrentInstance()) {
    onUnmounted(() => {
      invalidate()
    })
  }

  return {
    remote,
    configState,
    configOption,
    stepCount,
    submitting,
    errorMsg,
    invalidate,
    reset,
    start,
    submitStep,
  }
}
