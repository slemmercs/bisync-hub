import { ref, getCurrentInstance, onBeforeUnmount, type Ref, type ComputedRef } from 'vue'
import { useReviewStore } from '../stores/review'
import { useTelemetryStore } from '../stores/telemetry'
import { useProfilesStore } from '../stores/profiles'
import { useToastNotification } from './useToastNotification'

export interface UseResyncPreviewPollingOptions {
  visible: ComputedRef<boolean> | Ref<boolean>
  resyncConfirmationToken: ComputedRef<string | undefined> | Ref<string | undefined>
  maxAttempts?: number
  intervalMs?: number
}

export function useResyncPreviewPolling(options: UseResyncPreviewPollingOptions) {
  const reviewStore = useReviewStore()
  const telemetryStore = useTelemetryStore()
  const profilesStore = useProfilesStore()
  const toast = useToastNotification()

  const maxAttempts = options.maxAttempts ?? 20 // 30s at 1.5s interval
  const intervalMs = options.intervalMs ?? 1500

  let pollTimer: ReturnType<typeof setInterval> | null = null
  let pollAttempts = 0
  let pollInFlight = false
  let isUnmounted = false

  const awaitingResyncPreview = ref(false)
  const resyncPollTimedOut = ref(false)
  const retryingResyncPreview = ref(false)

  function stopResyncPolling(timedOut = false) {
    if (pollTimer !== null) {
      clearInterval(pollTimer)
      pollTimer = null
    }
    awaitingResyncPreview.value = false
    resyncPollTimedOut.value = timedOut
  }

  function startResyncPolling() {
    if (pollTimer !== null || isUnmounted || !options.visible.value) return
    pollAttempts = 0
    resyncPollTimedOut.value = false
    awaitingResyncPreview.value = true
    pollTimer = setInterval(async () => {
      if (isUnmounted || !options.visible.value || options.resyncConfirmationToken.value) {
        stopResyncPolling(false)
        return
      }
      if (pollInFlight) return
      pollAttempts++
      if (pollAttempts >= maxAttempts) {
        stopResyncPolling(true)
        return
      }
      pollInFlight = true
      try {
        await Promise.all([
          reviewStore.fetchActiveReview(reviewStore.targetProfileId),
          telemetryStore.fetchPendingDeletions(),
        ])
      } catch (err: any) {
        const status = err?.status ?? err?.response?.status
        if (status === 401 || status === 403) {
          stopResyncPolling(false)
        }
      } finally {
        pollInFlight = false
      }
    }, intervalMs)
  }

  async function retryResyncPreview() {
    if (retryingResyncPreview.value) return
    const targetProfileId = reviewStore.targetProfileId || profilesStore.selectedProfileId
    if (!targetProfileId) {
      toast.error('No profile selected for resync preview.', 'Resync Preview Error')
      return
    }
    retryingResyncPreview.value = true
    try {
      await profilesStore.triggerResyncPreview(targetProfileId)
      if (isUnmounted || !options.visible.value) return
      startResyncPolling()
    } catch (err: any) {
      if (!isUnmounted) {
        toast.error(err?.message || 'Failed to enqueue --resync dry-run preview', 'Resync Preview Error')
      }
    } finally {
      retryingResyncPreview.value = false
    }
  }

  if (getCurrentInstance()) {
    onBeforeUnmount(() => {
      isUnmounted = true
      stopResyncPolling()
    })
  }

  return {
    awaitingResyncPreview,
    resyncPollTimedOut,
    retryingResyncPreview,
    startResyncPolling,
    stopResyncPolling,
    retryResyncPreview,
  }
}
