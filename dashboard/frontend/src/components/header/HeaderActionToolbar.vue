<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import BandwidthPopover from '../BandwidthPopover.vue'
import HeaderQuickCreateMenu from './HeaderQuickCreateMenu.vue'
import HeaderSafetyAlertMenu from './HeaderSafetyAlertMenu.vue'
import { useAppStore } from '../../stores/app'
import { useProfilesStore } from '../../stores/profiles'
import { useFSMStore } from '../../stores/fsm'
import { useLogsStore } from '../../stores/logs'
import { useHelpStore } from '../../stores/help'
import { useSettingsStore } from '../../stores/settings'
import { useQueueStore } from '../../stores/queue'
import { useBandwidthStore } from '../../stores/bandwidth'
import { formatSpeed } from '../../composables/useFormatters'
import { useToastNotification } from '../../composables/useToastNotification'

const props = defineProps<{
  activeTab: string
}>()

const emit = defineEmits<{
  (e: 'openReview'): void
  (e: 'openProfiles'): void
  (e: 'openRemoteWizard'): void
}>()

const appStore = useAppStore()
const profilesStore = useProfilesStore()
const fsmStore = useFSMStore()
const logsStore = useLogsStore()
const helpStore = useHelpStore()
const settingsStore = useSettingsStore()
const queueStore = useQueueStore()
const bandwidthStore = useBandwidthStore()
const toast = useToastNotification()

const bandwidthPopoverRef = ref<InstanceType<typeof BandwidthPopover> | null>(null)

onMounted(() => {
  bandwidthStore.startPolling(5000)
})

onUnmounted(() => {
  bandwidthStore.stopPolling()
})

function handleToggleBandwidth(event: Event) {
  bandwidthPopoverRef.value?.toggle(event)
}

const activeContext = computed(() => {
  switch (props.activeTab) {
    case 'telemetry':
      return { id: 'view_telemetry', title: 'Engine & Telemetry' }
    case 'remotes':
      return { id: 'view_remotes', title: 'Storage Remotes' }
    case 'explorer':
      return { id: 'view_explorer', title: 'File Explorer' }
    case 'audit':
      return { id: 'view_audit', title: 'Audit Trail' }
    case 'fleet':
    default:
      return { id: 'global', title: 'Fleet Overview' }
  }
})

async function handleRunSync() {
  if (!fsmStore.canTrigger || !profilesStore.activeProfile) return
  try {
    await profilesStore.triggerSync({ dryRun: false })
  } catch (err: any) {
    console.error('Failed to run sync:', err)
    toast.error(err?.message || 'Failed to start sync', 'Sync Trigger Failed')
  }
}
</script>

<template>
  <div class="flex items-center gap-3">
    <!-- Execution Queue Manager Pill -->
    <button
      type="button"
      @click="queueStore.openModal()"
      class="flex items-center gap-1.5 px-2.5 py-1 rounded-md border text-xs font-mono transition-colors cursor-pointer"
      :class="queueStore.isPaused
        ? 'bg-amber-950/80 border-amber-600 text-amber-300'
        : (queueStore.queuedCount > 0 || queueStore.runningCount > 0)
          ? 'bg-electric-950/80 border-electric-500 text-electric-300'
          : 'bg-carbon-850 hover:bg-carbon-800 border-carbon-700 text-carbon-300'"
      title="Open Execution Queue Manager"
    >
      <i class="pi pi-list text-xs"></i>
      <span>Queue</span>
      <span
        v-if="queueStore.isPaused"
        class="px-1 py-0.2 rounded bg-amber-900/60 border border-amber-700/80 text-[10px] text-amber-300"
      >
        PAUSED
      </span>
      <span
        v-else-if="queueStore.runningCount > 0 || queueStore.queuedCount > 0"
        class="px-1 py-0.2 rounded bg-carbon-900 border border-carbon-700 text-[10px] text-electric-300"
      >
        {{ queueStore.runningCount }}/{{ queueStore.queuedCount }}
      </span>
    </button>

    <!-- Bandwidth Throttling & Live Transfer Button -->
    <button
      type="button"
      @click="handleToggleBandwidth"
      class="flex items-center gap-1.5 px-2.5 py-1 rounded-md border text-xs font-mono transition-colors cursor-pointer"
      :class="bandwidthStore.currentLimit !== 'off' && bandwidthStore.currentLimit !== ''
        ? 'bg-amber-950/80 border-amber-600 text-amber-300'
        : 'bg-carbon-850 hover:bg-carbon-800 border-carbon-700 text-carbon-300'"
      title="Toggle Bandwidth Throttling & Live Transfer Rates"
    >
      <i class="pi pi-gauge text-xs"></i>
      <span>BW:</span>
      <span class="text-white font-bold">{{ bandwidthStore.rateFormatted }}</span>
      <span
        v-if="bandwidthStore.speed > 0"
        class="px-1 py-0.2 rounded bg-electric-950/80 border border-electric-700/80 text-[10px] text-electric-300 font-sans"
      >
        {{ formatSpeed(bandwidthStore.speed) }}
      </span>
    </button>

    <!-- Log Dock Stream Toggle Button -->
    <button
      type="button"
      @click="logsStore.toggleDock()"
      class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-carbon-850 hover:bg-carbon-800 border border-carbon-700 text-carbon-300 hover:text-white text-xs font-mono transition-colors cursor-pointer"
      title="Toggle Streaming Log Dock"
    >
      <i class="pi pi-terminal text-xs text-electric-blue"></i>
      <span>Logs</span>
    </button>

    <!-- Help & Diagnostics Drawer Button -->
    <button
      type="button"
      @click="helpStore.openDrawer(undefined, '', activeContext)"
      class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-carbon-850 hover:bg-carbon-800 border border-carbon-700 text-carbon-300 hover:text-white text-xs font-mono transition-colors cursor-pointer"
      title="Open Reference Manual & Diagnostics Drawer"
    >
      <i class="pi pi-question-circle text-xs text-electric-blue"></i>
      <span>Help</span>
    </button>

    <!-- Parity & Integrity Verification Button -->
    <button
      type="button"
      @click="profilesStore.openIntegrityModal()"
      class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-carbon-850 hover:bg-carbon-800 border border-carbon-700 text-carbon-300 hover:text-emerald-300 text-xs font-mono transition-colors cursor-pointer"
      title="Open Deep Parity & Cryptographic Verification"
    >
      <i class="pi pi-shield text-xs text-emerald-400"></i>
      <span>Verify</span>
    </button>

    <!-- Global Fleet Settings Button -->
    <button
      type="button"
      @click="settingsStore.openGlobalSettingsModal()"
      class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-carbon-850 hover:bg-carbon-800 border border-carbon-700 text-carbon-300 hover:text-white text-xs font-mono transition-colors cursor-pointer"
      title="Open Global Fleet Settings"
    >
      <i class="pi pi-cog text-xs"></i>
      <span>Settings</span>
    </button>

    <!-- Keyboard Shortcuts Dialog Trigger -->
    <button
      type="button"
      @click="appStore.openShortcutsModal()"
      class="flex items-center gap-1 px-2 py-1 rounded-md bg-carbon-850 hover:bg-carbon-800 border border-carbon-700 text-carbon-400 hover:text-white text-xs font-mono transition-colors cursor-pointer"
      title="Open Keyboard Shortcuts Reference (?)"
    >
      <i class="pi pi-compass text-xs"></i>
    </button>
    <!-- Global Quick-Create Menu -->
    <HeaderQuickCreateMenu
      @openProfiles="emit('openProfiles')"
      @openRemoteWizard="emit('openRemoteWizard')"
    />

    <!-- Unified Safety & Review Alert Trigger -->
    <HeaderSafetyAlertMenu />

    <!-- Sync Action Button -->
    <button
      type="button"
      @click="handleRunSync"
      :disabled="!fsmStore.canTrigger || !profilesStore.activeProfile"
      class="flex items-center gap-2 px-3 py-1.5 rounded-md text-xs font-bold transition-all shadow-md cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
      :class="fsmStore.canTrigger && profilesStore.activeProfile
        ? 'bg-electric-600 hover:bg-electric-500 text-white shadow-electric-900/30'
        : 'bg-carbon-800 text-carbon-500 border border-carbon-700'"
      :title="profilesStore.activeProfile ? `Sync \x22${profilesStore.activeProfile.name || profilesStore.activeProfile.id}\x22` : 'Select a profile to trigger sync'"
    >
      <i class="pi pi-play text-xs"></i>
      <span class="truncate max-w-[140px] sm:max-w-[200px] xl:max-w-[260px]">Sync: {{ profilesStore.activeProfile?.name || profilesStore.activeProfile?.id || 'No Profile' }}</span>
    </button>

    <!-- Bandwidth Throttling Popover -->
    <BandwidthPopover ref="bandwidthPopoverRef" />

  </div>
</template>
