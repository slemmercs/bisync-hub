<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { api } from '../api/client'
import { useProfilesStore } from '../stores/profiles'
import { useToastNotification } from '../composables/useToastNotification'
import type {
  ReviewBackupItem,
  ReviewBackupListResponse,
  RestoreBackupRequest,
  RestoreBackupResponse,
} from '../types/models.gen'

const profilesStore = useProfilesStore()
const toast = useToastNotification()

const loading = ref(false)
const error = ref<string | null>(null)
const data = ref<ReviewBackupListResponse | null>(null)
const searchQuery = ref('')
const sideFilter = ref<'all' | 'local' | 'remote'>('all')

const restoreDialogOpen = ref(false)
const selectedItem = ref<ReviewBackupItem | null>(null)
const targetPath = ref('')
const touchModTime = ref(false)
const mirrorToBothSides = ref(false)
const restoring = ref(false)
const restoreError = ref<string | null>(null)
let fetchSeq = 0

const activeProfileId = computed(() => profilesStore.activeProfile?.id || '')

const filteredItems = computed(() => {
  const items = data.value?.items || []
  const q = searchQuery.value.trim().toLowerCase()
  return items.filter((item) => {
    if (sideFilter.value !== 'all' && item.side !== sideFilter.value) return false
    if (!q) return true
    return (
      item.rel_path.toLowerCase().includes(q) ||
      item.session_id.toLowerCase().includes(q)
    )
  })
})

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  return `${(bytes / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

function formatModTime(iso?: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime()) || d.getUTCFullYear() < 1980) return '—'
  return d.toLocaleString()
}

async function fetchBackups() {
  const seq = ++fetchSeq
  loading.value = true
  error.value = null
  try {
    const query = activeProfileId.value
      ? `?profile_id=${encodeURIComponent(activeProfileId.value)}`
      : ''
    const resp = await api.get<ReviewBackupListResponse>(`/api/review/backups${query}`)
    if (seq !== fetchSeq) return
    data.value = resp
  } catch (err: any) {
    if (seq !== fetchSeq) return
    error.value = err.message || 'Failed to load review backups'
  } finally {
    if (seq === fetchSeq) {
      loading.value = false
    }
  }
}

function openRestoreModal(item: ReviewBackupItem) {
  selectedItem.value = item
  targetPath.value = item.rel_path
  mirrorToBothSides.value = false
  touchModTime.value = (data.value?.conflict_resolve || 'newer') === 'newer'
  restoreError.value = null
  restoreDialogOpen.value = true
}

function closeRestoreModal() {
  if (restoring.value) return
  restoreDialogOpen.value = false
  selectedItem.value = null
  restoreError.value = null
}

function onModalKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && restoreDialogOpen.value && !restoring.value) {
    closeRestoreModal()
  }
}

const targetPathValidationError = computed(() => {
  const val = targetPath.value.trim()
  if (!val) return null
  if (val.includes('\\') || val.includes('\0')) return 'Path cannot contain backslashes or NUL bytes.'
  if (val.startsWith('/')) return 'Target path must be relative to the sync root.'
  if (val.split('/').some((seg) => seg === '..')) return 'Target path cannot contain parent traversal (..).'
  if (val.toUpperCase().includes('RCLONE_TEST')) return 'Refusing to overwrite RCLONE_TEST canary file.'
  return null
})

async function submitRestore() {
  if (!selectedItem.value || restoring.value || targetPathValidationError.value) return
  const targetProfileId = activeProfileId.value
  restoring.value = true
  restoreError.value = null
  try {
    const payload: RestoreBackupRequest = {
      session_id: selectedItem.value.session_id,
      side: selectedItem.value.side,
      rel_path: selectedItem.value.rel_path,
      target_path: targetPath.value.trim(),
      touch_mod_time: touchModTime.value,
      mirror_to_both_sides: mirrorToBothSides.value,
    }
    const query = targetProfileId
      ? `?profile_id=${encodeURIComponent(targetProfileId)}`
      : ''
    let res = await api.post<RestoreBackupResponse>(
      `/api/review/backups/restore${query}`,
      payload
    )
    const nextToken = res?.token || res?.ticket_id
    if (res && res.status === 'confirmation_required' && nextToken) {
      payload.confirmation_token = nextToken
      res = await api.post<RestoreBackupResponse>(
        `/api/review/backups/restore${query}`,
        payload
      )
    }
    toast.success(
      `Restored ${res.restored_path}${res.mirrored ? ' (mirrored to both sides)' : ''}`,
      'Backup Restored'
    )
    restoreDialogOpen.value = false
    selectedItem.value = null
    if (activeProfileId.value === targetProfileId) {
      await fetchBackups()
    }
  } catch (err: any) {
    const msg = err.message || 'Failed to restore backup'
    if (activeProfileId.value === targetProfileId) {
      restoreError.value = msg
    }
    toast.error(msg, 'Restore Failed')
  } finally {
    restoring.value = false
    if (activeProfileId.value !== targetProfileId) {
      restoreDialogOpen.value = false
      selectedItem.value = null
      restoreError.value = null
    }
  }
}

watch(activeProfileId, () => {
  if (!restoring.value) {
    restoreDialogOpen.value = false
    selectedItem.value = null
    restoreError.value = null
  }
  fetchBackups()
})

onMounted(() => {
  window.addEventListener('keydown', onModalKeydown)
  fetchBackups()
})

onUnmounted(() => {
  window.removeEventListener('keydown', onModalKeydown)
})
</script>


<template>
  <div class="space-y-4">
    <div class="bg-carbon-900 border border-carbon-700 rounded-xl p-5 flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
      <div>
        <h2 class="text-base font-semibold text-carbon-50 flex items-center gap-2">
          <i class="pi pi-history text-electric-400"></i>
          Review Backups
        </h2>
        <p class="text-xs text-carbon-400 mt-1">
          Browse and restore local or remote <code class="text-carbon-200">.review_backups</code> snapshots without triggering <code class="text-carbon-200">--resync</code>.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-3 text-xs">
        <div class="bg-carbon-950 border border-carbon-800 rounded-lg px-3 py-1.5">
          <span class="text-carbon-400">Local:</span>
          <span class="ml-1.5 font-mono text-carbon-100">{{ formatBytes(data?.local_total_bytes || 0) }}</span>
        </div>
        <div class="bg-carbon-950 border border-carbon-800 rounded-lg px-3 py-1.5">
          <span class="text-carbon-400">Remote:</span>
          <span class="ml-1.5 font-mono text-carbon-100">{{ formatBytes(data?.remote_total_bytes || 0) }}</span>
        </div>
        <div class="bg-carbon-950 border border-carbon-800 rounded-lg px-3 py-1.5">
          <span class="text-carbon-400">Retention:</span>
          <span class="ml-1.5 font-mono text-carbon-100">
            <template v-if="data">
              {{ data.retention_ttl_hours }}h / {{ data.retention_max_size_mb ? `${data.retention_max_size_mb} MB` : 'unlimited' }}
            </template>
            <template v-else>—</template>
          </span>
        </div>
        <div class="bg-carbon-950 border border-carbon-800 rounded-lg px-3 py-1.5">
          <span class="text-carbon-400">Conflict policy:</span>
          <span class="ml-1.5 font-mono text-electric-400">{{ data?.conflict_resolve || 'newer' }}</span>
        </div>
        <button
          type="button"
          @click="fetchBackups"
          :disabled="loading"
          class="px-3 py-1.5 rounded-lg bg-carbon-800 hover:bg-carbon-700 border border-carbon-600 text-carbon-100 font-semibold transition-colors cursor-pointer disabled:opacity-50"
        >
          <i class="pi pi-refresh mr-1" :class="{ 'pi-spin': loading }"></i>
          Refresh
        </button>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-3">
      <input
        v-model="searchQuery"
        type="text"
        placeholder="Filter by file path or session ID..."
        class="flex-1 min-w-[240px] bg-carbon-900 border border-carbon-700 rounded-lg px-3 py-2 text-xs text-carbon-100 placeholder-carbon-500 focus:outline-none focus:border-electric-500"
      />
      <div class="flex items-center gap-1 bg-carbon-900 border border-carbon-700 rounded-lg p-1 text-xs">
        <button
          v-for="opt in (['all', 'local', 'remote'] as const)"
          :key="opt"
          type="button"
          @click="sideFilter = opt"
          class="px-2.5 py-1 rounded capitalize font-medium cursor-pointer"
          :class="sideFilter === opt ? 'bg-carbon-700 text-electric-400' : 'text-carbon-400 hover:text-carbon-200'"
        >
          {{ opt }}
        </button>
      </div>
    </div>

    <div
      v-if="error"
      class="bg-rose-950/50 border border-rose-800/70 text-rose-200 rounded-lg px-4 py-3 text-xs"
    >
      {{ error }}
    </div>
    <div class="bg-carbon-900 border border-carbon-700 rounded-xl overflow-hidden">
      <div v-if="loading && !data" class="p-8 text-center text-xs text-carbon-400">
        <i class="pi pi-spin pi-spinner mr-2"></i> Loading backups...
      </div>
      <div v-else-if="filteredItems.length === 0" class="p-8 text-center text-xs text-carbon-400">
        No review backups found for the current filter.
      </div>
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-carbon-950 text-carbon-400 border-b border-carbon-800">
            <tr>
              <th class="px-4 py-2.5 font-semibold">Side</th>
              <th class="px-4 py-2.5 font-semibold">Session</th>
              <th class="px-4 py-2.5 font-semibold">Relative Path</th>
              <th class="px-4 py-2.5 font-semibold text-right">Size</th>
              <th class="px-4 py-2.5 font-semibold">Modified</th>
              <th class="px-4 py-2.5 font-semibold text-right">Action</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-carbon-800/80">
            <tr
              v-for="item in filteredItems"
              :key="`${item.side}:${item.session_id}:${item.rel_path}`"
              class="hover:bg-carbon-800/40 transition-colors"
            >
              <td class="px-4 py-2.5">
                <span
                  class="inline-flex items-center px-2 py-0.5 rounded text-[11px] font-semibold border"
                  :class="item.side === 'local'
                    ? 'bg-sky-950/70 text-sky-300 border-sky-800/60'
                    : 'bg-indigo-950/70 text-indigo-300 border-indigo-800/60'"
                >
                  {{ item.side }}
                </span>
              </td>
              <td class="px-4 py-2.5 font-mono text-carbon-300">{{ item.session_id }}</td>
              <td class="px-4 py-2.5 font-mono text-carbon-100 break-all">{{ item.rel_path }}</td>
              <td class="px-4 py-2.5 font-mono text-carbon-300 text-right whitespace-nowrap">{{ formatBytes(item.size) }}</td>
              <td class="px-4 py-2.5 text-carbon-400 whitespace-nowrap">{{ formatModTime(item.mod_time) }}</td>
              <td class="px-4 py-2.5 text-right whitespace-nowrap">
                <button
                  type="button"
                  @click="openRestoreModal(item)"
                  class="px-2.5 py-1 rounded bg-electric-600/20 hover:bg-electric-600/30 border border-electric-500/40 text-electric-300 font-semibold transition-colors cursor-pointer"
                >
                  Restore
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div
      v-if="restoreDialogOpen && selectedItem"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
      @click.self="closeRestoreModal"
    >
      <div class="bg-carbon-900 border border-carbon-700 rounded-xl shadow-2xl w-full max-w-lg p-5 space-y-4">
        <div class="flex items-start justify-between gap-2">
          <div>
            <h3 class="text-sm font-semibold text-carbon-50">Restore Backup File</h3>
            <p class="text-xs text-carbon-400 mt-0.5 font-mono break-all">
              {{ selectedItem.side }} / {{ selectedItem.session_id }} / {{ selectedItem.rel_path }}
            </p>
          </div>
          <button
            type="button"
            @click="closeRestoreModal"
            :disabled="restoring"
            class="text-carbon-400 hover:text-carbon-100 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
            aria-label="Close"
          >
            <i class="pi pi-times"></i>
          </button>
        </div>

        <div class="space-y-3 text-xs">
          <div>
            <label for="restore-target-path" class="block text-carbon-300 font-medium mb-1">Restore target path</label>
            <input
              id="restore-target-path"
              v-model="targetPath"
              type="text"
              placeholder="Defaults to original backup path"
              class="w-full bg-carbon-950 border border-carbon-700 rounded-lg px-3 py-2 font-mono text-carbon-100 placeholder-carbon-500 focus:outline-none focus:border-electric-500"
            />
          </div>
          <div
            v-if="targetPathValidationError"
            class="bg-amber-950/50 border border-amber-800/70 text-amber-200 rounded-lg px-3 py-2"
          >
            {{ targetPathValidationError }}
          </div>
          <div
            v-if="restoreError"
            class="bg-rose-950/50 border border-rose-800/70 text-rose-200 rounded-lg px-3 py-2"
          >
            {{ restoreError }}
          </div>
          <label class="flex items-center gap-2 text-carbon-300 cursor-pointer">
            <input v-model="touchModTime" type="checkbox" class="rounded" />
            <span>Touch modification time to now (recommended when <code class="text-carbon-100">conflict_resolve=newer</code>)</span>
          </label>
          <label class="flex items-center gap-2 text-carbon-300 cursor-pointer">
            <input v-model="mirrorToBothSides" type="checkbox" class="rounded" />
            <span>Mirror restored file to both local and remote sides</span>
          </label>
          <div
            v-if="data?.conflict_resolve && data.conflict_resolve !== 'newer'"
            class="bg-amber-950/40 border border-amber-800/60 text-amber-200 rounded-lg px-3 py-2"
          >
            Active conflict policy is <code class="font-mono">{{ data.conflict_resolve }}</code>. Enabling <strong>Mirror to both sides</strong> avoids a follow-up conflict on the next bisync run.
          </div>
        </div>

        <div class="flex items-center justify-end gap-2 pt-2 border-t border-carbon-800">
          <button
            type="button"
            @click="closeRestoreModal"
            :disabled="restoring"
            class="px-3 py-1.5 rounded-lg bg-carbon-800 hover:bg-carbon-700 text-carbon-200 text-xs font-medium cursor-pointer disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="button"
            @click="submitRestore"
            :disabled="restoring || !!targetPathValidationError"
            class="px-3 py-1.5 rounded-lg bg-electric-600 hover:bg-electric-500 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
          >
            <i v-if="restoring" class="pi pi-spin pi-spinner mr-1"></i>
            Confirm Restore
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
