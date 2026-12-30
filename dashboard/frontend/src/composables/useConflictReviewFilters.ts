import { computed, type ComputedRef, type Ref } from 'vue'
import type {
  ActionDecision,
  ConflictCandidate,
  DeletionCandidate,
  PendingDeletionsData,
  ReviewSession,
} from '../types/models'

export interface ResyncBaselineItem {
  id: string
  name: string
  path: string
  type: 'conflict' | 'deletion'
  decision?: ActionDecision | string
  size?: number
  recommendation?: any
  isSynthetic?: boolean
}

export function useConflictReviewFilters(
  session: ComputedRef<ReviewSession | null | undefined>,
  pendingDeletions: ComputedRef<PendingDeletionsData | null | undefined>,
  searchQuery: Ref<string>
) {
  const isResyncBaseline = computed(() => {
    return pendingDeletions.value?.condition === 'RESYNC_BASELINE'
  })

  const resyncConfirmationToken = computed<string | undefined>(() => {
    return pendingDeletions.value?.condition === 'RESYNC_BASELINE'
      ? (pendingDeletions.value?.ticket_id || pendingDeletions.value?.confirmation_token)
      : undefined
  })

  const resyncZeroDelta = computed<boolean>(() => {
    return pendingDeletions.value?.condition === 'RESYNC_BASELINE' && pendingDeletions.value?.zero_delta === true
  })

  const normalConflicts = computed<ConflictCandidate[]>(() => {
    if (isResyncBaseline.value) return []
    return (session.value?.conflicts || []).filter((c) => c.condition !== 'RESYNC_BASELINE')
  })

  const normalDeletions = computed<DeletionCandidate[]>(() => {
    if (isResyncBaseline.value) return []
    return (session.value?.deletions || []).filter((d) => d.condition !== 'RESYNC_BASELINE')
  })

  const resyncItems = computed<ResyncBaselineItem[]>(() => {
    const list: ResyncBaselineItem[] = []
    for (const c of session.value?.conflicts || []) {
      if (isResyncBaseline.value || c.condition === 'RESYNC_BASELINE') {
        list.push({
          id: c.id,
          name: c.name || c.path,
          path: c.path,
          type: 'conflict',
          decision: c.decision,
          size: c.local_size || c.remote_size,
          recommendation: c.recommendation,
          isSynthetic: false,
        })
      }
    }
    for (const d of session.value?.deletions || []) {
      if (isResyncBaseline.value || d.condition === 'RESYNC_BASELINE') {
        list.push({
          id: d.id,
          name: d.name || d.path,
          path: d.path,
          type: 'deletion',
          decision: d.decision,
          size: d.size,
          recommendation: d.recommendation,
          isSynthetic: false,
        })
      }
    }

    if (list.length === 0 && pendingDeletions.value?.files) {
      const seen = new Set<string>()
      for (let i = 0; i < pendingDeletions.value.files.length; i++) {
        const f = pendingDeletions.value.files[i]?.trim()
        if (!f || seen.has(f)) continue
        seen.add(f)
        list.push({
          id: `resync-file-${seen.size - 1}`,
          name: f,
          path: f,
          type: 'conflict',
          isSynthetic: true,
        })
      }
    }
    return list
  })

  const hasSyntheticResync = computed<boolean>(() => {
    return resyncItems.value.some((r) => r.isSynthetic)
  })

  const filteredConflicts = computed(() => {
    const q = searchQuery.value.trim().toLowerCase()
    if (!q) return normalConflicts.value
    return normalConflicts.value.filter(
      (c) => (c.path && c.path.toLowerCase().includes(q)) || (c.name && c.name.toLowerCase().includes(q))
    )
  })

  const filteredDeletions = computed(() => {
    const q = searchQuery.value.trim().toLowerCase()
    if (!q) return normalDeletions.value
    return normalDeletions.value.filter(
      (d) => (d.path && d.path.toLowerCase().includes(q)) || (d.name && d.name.toLowerCase().includes(q))
    )
  })

  const filteredRawDeletions = computed(() => {
    const q = searchQuery.value.trim().toLowerCase()
    const files = pendingDeletions.value?.files || []
    if (!q) return files
    return files.filter((f) => f.toLowerCase().includes(q))
  })

  const filteredResyncItems = computed(() => {
    const q = searchQuery.value.trim().toLowerCase()
    if (!q) return resyncItems.value
    return resyncItems.value.filter(
      (item) => (item.path && item.path.toLowerCase().includes(q)) || (item.name && item.name.toLowerCase().includes(q))
    )
  })

  const conflictsCount = computed(() => normalConflicts.value.length)
  const deletionsCount = computed(() => normalDeletions.value.length || (pendingDeletions.value?.total_count || 0))
  const resyncCount = computed(() => resyncItems.value.length)

  const stagedCount = computed(() => {
    const cCount = (session.value?.conflicts || []).filter((c) => !!c.decision).length
    const dCount = (session.value?.deletions || []).filter((d) => !!d.decision).length
    return cCount + dCount
  })

  const canRollback = computed<boolean>(() => {
    if (!session.value) return false
    const status = (session.value.status || '').toUpperCase()
    const hasWal = Array.isArray(session.value.actions) && session.value.actions.length > 0
    return status === 'APPLIED' || status === 'RESOLVED' || hasWal
  })

  return {
    isResyncBaseline,
    resyncConfirmationToken,
    resyncZeroDelta,
    normalConflicts,
    normalDeletions,
    resyncItems,
    hasSyntheticResync,
    filteredConflicts,
    filteredDeletions,
    filteredRawDeletions,
    filteredResyncItems,
    conflictsCount,
    deletionsCount,
    resyncCount,
    stagedCount,
    canRollback,
  }
}
