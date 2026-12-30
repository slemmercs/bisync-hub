import { ref, computed, type Ref } from 'vue'
import { api } from '../api/client'
import type { BrowseItem, BrowseResponse } from '../types/models'

export function useDedupeExplorer(remote: Ref<string>) {
  const explorerPath = ref<string>('')
  const explorerItems = ref<BrowseItem[]>([])
  const explorerLoading = ref<boolean>(false)
  const explorerError = ref<string | null>(null)

  const breadcrumbs = computed(() => {
    const raw = (explorerPath.value || '').trim().replace(/^\/+|\/+$/g, '')
    const rootLabel = remote.value ? `${remote.value}:` : '~'
    const crumbs = [{ name: rootLabel, path: '' }]
    if (!raw) return crumbs
    const parts = raw.split('/').filter(Boolean)
    let accum = ''
    for (const part of parts) {
      accum = accum ? `${accum}/${part}` : part
      crumbs.push({ name: part, path: accum })
    }
    return crumbs
  })

  async function loadExplorer(folderPath?: string) {
    if (folderPath !== undefined) {
      explorerPath.value = folderPath
    }
    explorerLoading.value = true
    explorerError.value = null

    try {
      const cleanPath = (explorerPath.value || '').trim().replace(/^\/+|\/+$/g, '')
      const res = await api.post<BrowseResponse>('/api/browse', {
        remote: remote.value,
        path: cleanPath,
      })
      if (res.error) {
        explorerError.value = res.error
        explorerItems.value = []
      } else {
        explorerItems.value = res.items || []
      }
    } catch (e: any) {
      explorerError.value = e.message || 'Failed to load directory'
      explorerItems.value = []
    } finally {
      explorerLoading.value = false
    }
  }

  function navigateExplorerParent() {
    const current = (explorerPath.value || '').trim().replace(/^\/+|\/+$/g, '')
    if (!current) return
    const parts = current.split('/')
    parts.pop()
    loadExplorer(parts.join('/'))
  }

  function selectExplorerItem(item: BrowseItem) {
    if (item.IsDir) {
      loadExplorer(item.Path)
    }
  }

  return {
    explorerPath,
    explorerItems,
    explorerLoading,
    explorerError,
    breadcrumbs,
    loadExplorer,
    navigateExplorerParent,
    selectExplorerItem,
  }
}
