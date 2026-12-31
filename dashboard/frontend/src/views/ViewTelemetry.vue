<template>
  <div class="space-y-6">
    <div class="bg-carbon-surface border border-carbon-border p-3.5 rounded-2xl flex flex-wrap items-center justify-between gap-3 shadow-lg shadow-black/40">
      <div class="flex items-center gap-2.5 px-1">
        <span class="w-2.5 h-2.5 rounded-full" :class="isSyncing ? 'bg-amber-400 animate-pulse' : 'bg-emerald-400'"></span>
        <span class="text-xs font-semibold uppercase tracking-wider text-slate-300 font-mono">
          Engine: {{ isSyncing ? 'SYNCING' : (fsmStore.currentState || 'IDLE') }}
        </span>
        <span v-if="activeProfile" class="text-[11px] font-mono px-2 py-0.5 rounded bg-carbon-elevated text-electric-blue border border-carbon-border ml-1">
          {{ activeProfile.name }}
        </span>
        <span
          v-if="activeProfile"
          class="text-[11px] font-mono px-2 py-0.5 rounded border flex items-center gap-1 font-semibold"
          :class="
            isOneWayCopy
              ? 'bg-emerald-950/60 border-emerald-700/70 text-emerald-300'
              : 'bg-electric-950/60 border-electric-700/70 text-electric-300'
          "
          :title="isOneWayCopy ? 'One-Way Copy (additive, never deletes destination)' : 'Two-Way Bisync'"
        >
          <i :class="isOneWayCopy ? 'pi pi-arrow-right' : 'pi pi-arrows-h'" class="text-[10px]"></i>
          {{ isOneWayCopy ? 'Copy' : 'Bisync' }}
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          @click="handleAction('start_sync')"
          :disabled="actionLoading !== null || !activeProfile"
          :title="activeProfileLabel ? `Sync \x22${activeProfileLabel}\x22` : 'Select a profile to start sync'"
          class="px-3 py-1.5 bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 rounded-xl hover:bg-emerald-500/20 text-xs font-semibold transition-colors flex items-center gap-1.5 disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer max-w-[260px]"
        >
          <i v-if="actionLoading === 'start_sync'" class="pi pi-spin pi-spinner text-xs shrink-0"></i>
          <i v-else class="pi pi-play text-xs shrink-0"></i>
          <span class="truncate">{{ actionLoading === 'start_sync' ? 'Executing...' : (activeProfileLabel ? `Sync \x22${activeProfileLabel}\x22` : 'Start Sync') }}</span>
        </button>

        <button
          @click="handleAction('dry_run')"
          :disabled="actionLoading !== null || !activeProfile"
          :title="activeProfileLabel ? `Dry Run (${activeProfileLabel})` : 'Select a profile to run a dry-run preview'"
          class="px-3 py-1.5 bg-sky-500/10 text-electric-blue border border-sky-500/20 rounded-xl hover:bg-sky-500/20 text-xs font-semibold transition-colors flex items-center gap-1.5 disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer max-w-[260px]"
        >
          <i v-if="actionLoading === 'dry_run'" class="pi pi-spin pi-spinner text-xs shrink-0"></i>
          <i v-else class="pi pi-eye text-xs shrink-0"></i>
          <span class="truncate">{{ actionLoading === 'dry_run' ? 'Simulating...' : (activeProfileLabel ? `Dry Run (${activeProfileLabel})` : 'Dry Run') }}</span>
        </button>

        <!-- More Actions ▾ Split Dropdown (bisync-only: resync & force) -->
        <div v-if="!isOneWayCopy" ref="moreActionsRef" class="relative inline-block text-left">
          <button
            type="button"
            @click.stop="showMoreActions = !showMoreActions"
            :disabled="actionLoading !== null"
            class="px-3 py-1.5 bg-carbon-elevated hover:bg-slate-700 text-slate-300 border border-carbon-border rounded-xl text-xs font-semibold transition-colors flex items-center gap-1.5 disabled:opacity-50 cursor-pointer"
            :class="{ 'border-electric-blue text-electric-blue': showMoreActions }"
            title="Advanced synchronization actions"
          >
            <span>More Actions</span>
            <i class="pi pi-chevron-down text-[10px] transition-transform duration-200" :class="{ 'rotate-180': showMoreActions }"></i>
          </button>

          <!-- Dropdown Menu -->
          <div
            v-if="showMoreActions"
            class="absolute right-0 mt-2 w-72 rounded-xl bg-carbon-surface border border-carbon-border shadow-2xl shadow-black/80 py-1.5 z-50 focus:outline-none"
          >
            <button
              type="button"
              @click.stop="showMoreActions = false; handleAction('resync')"
              :disabled="actionLoading !== null"
              class="w-full text-left px-3.5 py-2.5 hover:bg-carbon-elevated/80 transition-colors flex items-start gap-2.5 cursor-pointer disabled:opacity-50 group"
            >
              <div class="p-1.5 rounded-lg bg-amber-500/10 border border-amber-500/30 text-amber-300 group-hover:bg-amber-500/20 shrink-0 mt-0.5">
                <i v-if="actionLoading === 'resync'" class="pi pi-spin pi-spinner text-xs"></i>
                <i v-else class="pi pi-refresh text-xs"></i>
              </div>
              <div>
                <div class="text-xs font-semibold text-amber-300 group-hover:text-amber-200">Resync (Baseline)</div>
                <div class="text-[11px] text-slate-400 mt-0.5 leading-snug">Rebuild baseline listings without applying changes until dry-run/sync</div>
              </div>
            </button>

            <div class="my-1 border-t border-carbon-border"></div>

            <button
              type="button"
              @click.stop="showMoreActions = false; handleAction('force_sync')"
              :disabled="actionLoading !== null"
              class="w-full text-left px-3.5 py-2.5 hover:bg-carbon-elevated/80 transition-colors flex items-start gap-2.5 cursor-pointer disabled:opacity-50 group"
            >
              <div class="p-1.5 rounded-lg bg-rose-500/10 border border-rose-500/30 text-rose-400 group-hover:bg-rose-500/20 shrink-0 mt-0.5">
                <i v-if="actionLoading === 'force_sync'" class="pi pi-spin pi-spinner text-xs"></i>
                <i v-else class="pi pi-bolt text-xs"></i>
              </div>
              <div>
                <div class="text-xs font-semibold text-rose-400 group-hover:text-rose-300">Force Sync</div>
                <div class="text-[11px] text-slate-400 mt-0.5 leading-snug">Bypass lock files and safety threshold circuit breakers</div>
              </div>
            </button>
          </div>
        </div>

        <button @click="logsStore.openDaemonModal(null)" class="px-3 py-1.5 bg-carbon-elevated hover:bg-slate-700 text-slate-300 border border-carbon-border rounded-xl text-xs font-semibold transition-colors flex items-center gap-1.5 cursor-pointer" title="Inspect live correlated daemon logs">
          <i class="pi pi-terminal text-xs"></i>
          <span>Daemon Logs</span>
        </button>

        <button
          v-if="telemetryStore.hasPendingDeletions"
          @click="telemetryStore.openDeletionsModal()"
          class="px-3 py-1.5 bg-rose-500/20 text-rose-300 border border-rose-500/40 rounded-xl hover:bg-rose-500/30 text-xs font-semibold transition-colors flex items-center gap-1.5 cursor-pointer animate-pulse"
          title="Inspect and authorize pending mass deletions"
        >
          <i class="pi pi-shield text-xs"></i>
          <span>Pending Deletions ({{ telemetryStore.pendingDeletions?.total_count || 0 }})</span>
        </button>
      </div>
    </div>


    <div v-if="actionNotice" class="p-3 bg-sky-950/40 border border-sky-500/30 rounded-xl text-xs text-sky-200 flex items-center justify-between gap-3">
      <div class="flex items-center gap-2"><i class="pi pi-info-circle text-sky-400"></i><span>{{ actionNotice }}</span></div>
      <div class="flex items-center gap-2 shrink-0">
        <button
          v-if="actionNoticeShowReview"
          type="button"
          @click="openResyncReview"
          class="px-2.5 py-1 rounded-lg bg-cyan-600/80 hover:bg-cyan-500 text-white text-xs font-semibold cursor-pointer transition-colors"
        >
          Open Review
        </button>
        <button @click="actionNotice = null; actionNoticeShowReview = false" class="text-sky-400 hover:text-sky-100 text-xs cursor-pointer">Dismiss</button>
      </div>
    </div>

    <TelemetryChart />

    <div class="grid grid-cols-1 md:grid-cols-3 gap-4 text-xs font-mono">
      <div class="bg-carbon-surface p-4 rounded-2xl border border-carbon-border">
        <span class="text-slate-500 block uppercase tracking-wider text-[10px] font-bold mb-1">Local Source</span>
        <span class="text-indigo-300 break-all font-semibold">{{ activeProfile?.local_path || '--' }}</span>
      </div>
      <div class="bg-carbon-surface p-4 rounded-2xl border border-carbon-border">
        <span class="text-slate-500 block uppercase tracking-wider text-[10px] font-bold mb-1">Target Remote</span>
        <span class="text-emerald-400 break-all font-semibold">{{ activeProfile?.remote ? `${activeProfile.remote}:${activeProfile.remote_path || ''}` : '--' }}</span>
      </div>
      <div class="bg-carbon-surface p-4 rounded-2xl border border-carbon-border">
        <span class="text-slate-500 block uppercase tracking-wider text-[10px] font-bold mb-1">Schedule & Mode</span>
        <span class="text-white font-semibold">
          {{ activeProfile?.schedule || 'manual' }}
          <template v-if="isOneWayCopy"> (One-Way Copy)</template>
          <template v-else> (Review: {{ activeProfile?.review_mode || 'deletions' }})</template>
        </span>
      </div>
    </div>

    <!-- Unified Run-Aggregated Timeline Ledger -->
    <ViewTelemetryLedger />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useProfilesStore } from '../stores/profiles'
import { useTelemetryStore } from '../stores/telemetry'
import { useFSMStore } from '../stores/fsm'
import { useLogsStore } from '../stores/logs'
import { useReviewStore } from '../stores/review'
import TelemetryChart from '../components/TelemetryChart.vue'
import ViewTelemetryLedger from './ViewTelemetryLedger.vue'

const profilesStore = useProfilesStore()
const telemetryStore = useTelemetryStore()
const fsmStore = useFSMStore()
const logsStore = useLogsStore()
const reviewStore = useReviewStore()

const showMoreActions = ref<boolean>(false)
const moreActionsRef = ref<HTMLElement | null>(null)

function handleClickOutside(e: MouseEvent) {
  if (moreActionsRef.value && !moreActionsRef.value.contains(e.target as Node)) {
    showMoreActions.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  logsStore.autoCollapseForTelemetry(true)
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
})

const activeProfile = computed(() => profilesStore.activeProfile)
const activeProfileLabel = computed(() => activeProfile.value?.name || activeProfile.value?.id || '')
const isOneWayCopy = computed(() => activeProfile.value?.engine_mode === 'one_way_copy')
const isSyncing = computed(() => telemetryStore.isSyncing)

const actionLoading = ref<string | null>(null)
const actionNotice = ref<string | null>(null)
const actionNoticeShowReview = ref<boolean>(false)

watch(
  () => fsmStore.currentState,
  (state) => {
    if (actionNoticeShowReview.value && (state === 'RUNNING' || state === 'COMPLETED')) {
      actionNotice.value = null
      actionNoticeShowReview.value = false
    }
  }
)

watch(
  () => profilesStore.selectedProfileId,
  () => {
    actionNotice.value = null
    actionNoticeShowReview.value = false
  }
)

async function openResyncReview() {
  const profileId = profilesStore.selectedProfileId || 'default'
  await telemetryStore.fetchPendingDeletions()
  reviewStore.openModal(profileId, 'resync')
}

async function handleAction(action: 'start_sync' | 'dry_run' | 'resync' | 'force_sync') {
  actionLoading.value = action
  actionNotice.value = null
  actionNoticeShowReview.value = false
  try {
    const res = await profilesStore.triggerSync({
      dryRun: action === 'dry_run',
      resync: action === 'resync',
      force: action === 'force_sync',
    })
    if (res?.status === 'requires_resync' || res?.requires_resync) {
      actionNotice.value = res.msg || 'Initial synchronization requires Resync to establish baseline.'
    } else if (res?.status === 'resync_preview_required') {
      actionNotice.value = res.msg || 'Resync preview enqueued. Review candidate changes before confirming live resync.'
      actionNoticeShowReview.value = true
      await telemetryStore.fetchPendingDeletions()
      reviewStore.openModal(profilesStore.selectedProfileId || 'default', 'resync')
    } else {
      actionNotice.value = res?.msg || `Action ${action} triggered successfully.`
    }
  } catch (e: any) {
    actionNotice.value = `Error: ${e.message}`
  } finally {
    actionLoading.value = null
  }
}
</script>
