import { ref, getCurrentInstance, onBeforeUnmount, type Ref, type ComputedRef } from 'vue'
import { useExplorerStore } from '../stores/explorer'
import { useProfilesStore } from '../stores/profiles'
import { useReviewStore } from '../stores/review'
import { useToastNotification } from './useToastNotification'
import { joinRemotePath, normalizeProfileRemote } from '../utils/conflict-metadata'
import type { ConflictCandidate, ReviewSession } from '../types/models'
import type { FileCompareResponse, FilePreviewResponse } from '../types/explorer'

export interface CachedConflictHashes {
  localHash?: string
  remoteHash?: string
  algorithm?: string
  matches?: boolean
}

export function useConflictInspectModals(session: ComputedRef<ReviewSession | null> | Ref<ReviewSession | null>) {
  const explorerStore = useExplorerStore()
  const profilesStore = useProfilesStore()
  const reviewStore = useReviewStore()
  const toast = useToastNotification()

  const compareModalVisible = ref(false)
  const compareLoading = ref(false)
  const compareError = ref<string | null>(null)
  const compareData = ref<FileCompareResponse | null>(null)
  const conflictHashes = ref<Record<string, CachedConflictHashes>>({})
  let compareSeq = 0

  const previewModalVisible = ref(false)
  const previewLoading = ref(false)
  const previewError = ref<string | null>(null)
  const previewData = ref<FilePreviewResponse | null>(null)
  const previewProfileId = ref<string | undefined>(undefined)
  let previewSeq = 0

  let isUnmounted = false
  if (getCurrentInstance()) {
    onBeforeUnmount(() => {
      isUnmounted = true
    })
  }

  function clearHashes() {
    compareSeq += 1
    previewSeq += 1
    conflictHashes.value = {}
    compareData.value = null
    compareError.value = null
    compareLoading.value = false
    previewData.value = null
    previewError.value = null
    previewLoading.value = false
  }

  function resolveConflictProfileContext(c: ConflictCandidate) {
    const profileId =
      c.profile_id ||
      session.value?.profile_id ||
      reviewStore.targetProfileId ||
      profilesStore.selectedProfileId ||
      undefined
    const profile = profileId ? profilesStore.profiles.find((p) => p.id === profileId) : undefined
    const remote = normalizeProfileRemote(profile?.remote)
    const remotePath = joinRemotePath(profile?.remote_path, c.path)
    return { profileId, remote, remotePath }
  }

  async function openCompareModal(c: ConflictCandidate) {
    const { profileId, remote, remotePath } = resolveConflictProfileContext(c)
    if (!remote || !remotePath) {
      toast.warn('Remote endpoint or path is unavailable for this conflict profile.', 'Compare Unavailable')
      return
    }
    const reqId = ++compareSeq
    compareModalVisible.value = true
    compareLoading.value = true
    compareError.value = null
    compareData.value = null
    try {
      const res = await explorerStore.compareFiles(
        [
          { remote: 'local', path: c.path, profile_id: profileId },
          { remote, path: remotePath, profile_id: profileId },
        ],
        profileId
      )
      if (isUnmounted || reqId !== compareSeq) return
      if (res.status === 'error') {
        compareError.value = res.error || 'Checksum comparison failed'
        return
      }
      compareData.value = res
      const localItem = res.items?.find((item) => item.remote === 'local')
      const remoteItem = res.items?.find((item) => item.remote !== 'local')
      conflictHashes.value = {
        ...conflictHashes.value,
        [c.id]: {
          localHash: localItem?.primary_hash || undefined,
          remoteHash: remoteItem?.primary_hash || undefined,
          algorithm: res.algorithm,
          matches: res.matches,
        },
      }
    } catch (err: any) {
      if (!isUnmounted && reqId === compareSeq) {
        compareError.value = err?.message || 'Checksum comparison failed'
      }
    } finally {
      if (!isUnmounted && reqId === compareSeq) {
        compareLoading.value = false
      }
    }
  }

  async function openPreviewModal(c: ConflictCandidate, side: 'local' | 'remote') {
    const { profileId, remote, remotePath } = resolveConflictProfileContext(c)
    const targetRemote = side === 'local' ? 'local' : remote
    const targetPath = side === 'local' ? c.path : remotePath
    if (!targetRemote || !targetPath) {
      toast.warn('Remote endpoint or path is unavailable for this conflict profile.', 'Preview Unavailable')
      return
    }
    const reqId = ++previewSeq
    previewProfileId.value = profileId
    previewModalVisible.value = true
    previewLoading.value = true
    previewError.value = null
    previewData.value = null
    try {
      const res = await explorerStore.previewFile(targetRemote, targetPath, profileId)
      if (isUnmounted || reqId !== previewSeq) return
      previewData.value = res
    } catch (err: any) {
      if (!isUnmounted && reqId === previewSeq) {
        previewError.value = err?.message || 'Failed to load file preview'
      }
    } finally {
      if (!isUnmounted && reqId === previewSeq) {
        previewLoading.value = false
      }
    }
  }

  return {
    compareModalVisible,
    compareLoading,
    compareError,
    compareData,
    conflictHashes,
    previewModalVisible,
    previewLoading,
    previewError,
    previewData,
    previewProfileId,
    clearHashes,
    openCompareModal,
    openPreviewModal,
  }
}
