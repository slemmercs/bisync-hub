<script setup lang="ts">
import { ref, computed, getCurrentInstance, onBeforeUnmount } from 'vue'
import { useReviewStore } from '../../stores/review'
import { useProfilesStore } from '../../stores/profiles'
import { useHelpStore } from '../../stores/help'
import { useToastNotification } from '../../composables/useToastNotification'
import { getAutoExcludePatterns } from '../../composables/useProfileCliPreview'
import { splitExcludePatterns } from '../../utils/globUtils'
import FilterSimulatorPanel from './FilterSimulatorPanel.vue'
import type { Profile } from '../../types/models'

const props = defineProps<{
  editingProfile: Partial<Profile>
  fallbackProfileId?: string
  activeRemoteType?: string
  excludeInput: string
  hasSyncBaseline: boolean
  baselineExcludes: string[]
  isModifyingExcludesWithBaseline: boolean
}>()

const autoExcludes = computed(() =>
  getAutoExcludePatterns(
    props.editingProfile,
    props.activeRemoteType,
    splitExcludePatterns(props.excludeInput)
  )
)

const integrityAuditSchedule = computed({
  get: () => props.editingProfile.safety?.integrity_audit_schedule || 'disabled',
  set: (val: string) => {
    if (props.editingProfile.safety) {
      props.editingProfile.safety.integrity_audit_schedule = val
    }
  },
})

const emit = defineEmits<{
  (e: 'update:excludeInput', value: string): void
}>()

const reviewStore = useReviewStore()
const profilesStore = useProfilesStore()
const helpStore = useHelpStore()
const toast = useToastNotification()

function openSafetyHelp(searchTopic: string) {
  helpStore.openDrawer('safety', searchTopic, { id: 'modal_profiles_safety', title: 'Safety & Filters' })
}

const showFilterSimulator = ref(false)
const requestingPreview = ref(false)
let isUnmounted = false

if (getCurrentInstance()) {
  onBeforeUnmount(() => {
    isUnmounted = true
  })
}

function handleApplyExcludes(patterns: string[]) {
  emit('update:excludeInput', patterns.join(', '))
}

async function openResyncPreview() {
  if (requestingPreview.value) return
  const targetId = props.editingProfile.id || props.fallbackProfileId || 'default'
  requestingPreview.value = true
  try {
    await profilesStore.triggerResyncPreview(targetId)
    if (isUnmounted) return
    reviewStore.openModal(targetId, 'resync')
  } catch (err: any) {
    if (!isUnmounted) {
      toast.error(err?.message || 'Failed to enqueue --resync dry-run preview', 'Resync Preview Error')
    }
  } finally {
    if (!isUnmounted) {
      requestingPreview.value = false
    }
  }
}
</script>

<template>
  <div class="space-y-4">
    <!-- Safety & Excludes -->
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-x-3 gap-y-2.5 p-3 bg-carbon-surface/60 border border-carbon-border rounded-xl">
      <!-- Row 1 Left: Max Delete Threshold (bisync only; one_way_copy never deletes) -->
      <div v-if="editingProfile.engine_mode !== 'one_way_copy'">
        <div class="flex items-center justify-between mb-1">
          <div class="flex items-center gap-1">
            <label class="text-[11px] text-slate-400 font-semibold">Max Delete Threshold (%)</label>
            <button
              type="button"
              @click="openSafetyHelp('Max Delete Threshold')"
              class="text-slate-500 hover:text-electric-blue cursor-pointer transition-colors"
              title="Help for Max Delete Threshold (%)"
              aria-label="Help for Max Delete Threshold"
            >
              <i class="pi pi-question-circle text-[10px]"></i>
            </button>
          </div>
          <span class="text-[10px] text-slate-500 font-mono">{{ editingProfile.safety?.delete_threshold_pct ?? 10 }}%</span>
        </div>
        <input
          v-if="editingProfile.safety"
          v-model.number="editingProfile.safety.delete_threshold_pct"
          type="number"
          min="0"
          max="100"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        />
      </div>

      <!-- Row 1 Right: Exclude Patterns -->
      <div>
        <div class="flex items-center justify-between mb-1">
          <div class="flex items-center gap-1">
            <label class="block text-[11px] text-slate-400 font-semibold">Exclude Patterns</label>
            <button
              type="button"
              @click="openSafetyHelp('Exclude Patterns')"
              class="text-slate-500 hover:text-electric-blue cursor-pointer transition-colors"
              title="Help for Exclude Patterns"
              aria-label="Help for Exclude Patterns"
            >
              <i class="pi pi-question-circle text-[10px]"></i>
            </button>
          </div>
          <button
            type="button"
            @click="showFilterSimulator = !showFilterSimulator"
            class="text-[10px] text-electric-400 hover:underline flex items-center gap-1 cursor-pointer"
          >
            <i class="pi pi-filter text-[9px]"></i>
            <span>{{ showFilterSimulator ? 'Hide Simulator' : 'Simulate Rules' }}</span>
          </button>
        </div>
        <input
          :value="excludeInput"
          @input="emit('update:excludeInput', ($event.target as HTMLInputElement).value)"
          type="text"
          placeholder=".git/**, *.tmp, .DS_Store"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        />
      </div>

      <!-- Row 2 Left: Failure Threshold -->
      <div>
        <div class="flex items-center justify-between mb-1">
          <div class="flex items-center gap-1">
            <label class="text-[11px] text-slate-400 font-semibold">Failure Threshold (Consecutive)</label>
            <button
              type="button"
              @click="openSafetyHelp('Failure Threshold')"
              class="text-slate-500 hover:text-electric-blue cursor-pointer transition-colors"
              title="Help for Failure Threshold (Consecutive)"
              aria-label="Help for Failure Threshold"
            >
              <i class="pi pi-question-circle text-[10px]"></i>
            </button>
          </div>
          <span class="text-[10px] text-slate-500 font-mono">{{ editingProfile.safety?.failure_threshold ?? 3 }}</span>
        </div>
        <input
          v-if="editingProfile.safety"
          v-model.number="editingProfile.safety.failure_threshold"
          type="number"
          min="1"
          max="20"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        />
      </div>

      <!-- Row 2 Right: Notifications -->
      <div>
        <div class="flex items-center gap-1 mb-1">
          <label class="block text-[11px] text-slate-400 font-semibold">Notifications</label>
          <button
            type="button"
            @click="openSafetyHelp('Notifications')"
            class="text-slate-500 hover:text-electric-blue cursor-pointer transition-colors"
            title="Help for Notifications"
            aria-label="Help for Notifications"
          >
            <i class="pi pi-question-circle text-[10px]"></i>
          </button>
        </div>
        <select
          v-model="editingProfile.notification_pref"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white focus:outline-none focus:border-electric-blue"
        >
          <option value="all">All Events</option>
          <option value="failures-only">Failures Only</option>
          <option value="review-required">Review Required</option>
          <option value="disabled">Disabled</option>
        </select>
      </div>

      <!-- Row 3 Left: Integrity Audit Schedule (matching Notifications sizing) -->
      <div v-if="editingProfile.safety">
        <div class="flex items-center gap-1 mb-1">
          <label for="integrity-audit-schedule" class="text-[11px] text-slate-400 font-semibold">
            Integrity Audit Schedule
          </label>
          <button
            type="button"
            @click="openSafetyHelp('Integrity Audit')"
            class="text-slate-500 hover:text-electric-blue cursor-pointer transition-colors"
            title="Help for Integrity Audit Schedule"
            aria-label="Help for Integrity Audit Schedule"
          >
            <i class="pi pi-question-circle text-[10px]"></i>
          </button>
        </div>
        <select
          id="integrity-audit-schedule"
          v-model="integrityAuditSchedule"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white focus:outline-none focus:border-electric-blue"
        >
          <option value="disabled">Disabled</option>
          <option value="daily">Daily (every 24h)</option>
          <option value="weekly">Weekly (every 7d)</option>
          <option value="monthly">Monthly (every 30d)</option>
        </select>
      </div>

      <!-- Row 3 Right: Safety Toggles -->
      <div class="flex flex-col justify-end gap-2 pb-1">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
          <div class="flex items-center gap-1">
            <label
              class="flex items-center gap-1.5 cursor-pointer text-[11px] text-slate-300"
              :title="
                editingProfile.engine_mode === 'one_way_copy'
                  ? 'One-Way Copy checks for RCLONE_TEST in the local source directory before copying (remote destination is not required to exist yet)'
                  : 'Verifies RCLONE_TEST canary file on both local and remote before syncing'
              "
            >
              <input
                v-if="editingProfile.safety"
                type="checkbox"
                v-model="editingProfile.safety.canary_validation"
                class="rounded bg-carbon-bg border border-carbon-border text-electric-blue focus:ring-0"
              />
              <span>Canary Validation</span>
            </label>
            <button
              type="button"
              @click="openSafetyHelp('Canary Validation')"
              class="text-slate-500 hover:text-electric-blue cursor-pointer transition-colors"
              title="Help for Canary Validation"
              aria-label="Help for Canary Validation"
            >
              <i class="pi pi-question-circle text-[10px]"></i>
            </button>
          </div>
          <div class="flex items-center gap-1">
            <label class="flex items-center gap-1.5 cursor-pointer text-[11px] text-slate-300">
              <input
                v-if="editingProfile.safety"
                type="checkbox"
                v-model="editingProfile.safety.deep_verify_after_sync"
                class="rounded bg-carbon-bg border border-carbon-border text-electric-blue focus:ring-0"
              />
              <span>Deep Verify After Sync</span>
            </label>
            <button
              type="button"
              @click="openSafetyHelp('Deep Verify')"
              class="text-slate-500 hover:text-electric-blue cursor-pointer transition-colors"
              title="Learn about post-sync deep verification"
              aria-label="Help for Deep Verify After Sync"
            >
              <i class="pi pi-question-circle text-[10px]"></i>
            </button>
          </div>
        </div>
      </div>

      <!-- Row 4: Full-width Auto-excluded pills -->
      <div
        v-if="autoExcludes.length > 0"
        data-testid="auto-excludes-list"
        class="sm:col-span-2 pt-1.5 border-t border-carbon-border/60 flex flex-wrap items-center gap-1.5 text-[10px] text-slate-400"
      >
        <span class="text-slate-500">Auto-excluded:</span>
        <span
          v-for="item in autoExcludes"
          :key="item.pattern"
          :title="`Automatically excluded (${item.reason})`"
          class="px-1.5 py-0.5 rounded bg-carbon-bg border border-carbon-border font-mono text-slate-300"
        >
          {{ item.pattern }}<span class="text-slate-500 ml-1">({{ item.reason }})</span>
        </span>
      </div>
    </div>

    <!-- Exclude Patterns --resync Invalidation Warning -->
    <div
      v-if="isModifyingExcludesWithBaseline"
      data-testid="form-resync-warning"
      class="p-3 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-300 space-y-1"
    >
      <div class="flex items-center gap-1.5 font-bold text-amber-200">
        <i class="pi pi-exclamation-triangle text-amber-400"></i>
        <span>Filter Changes Require Resync (--resync)</span>
      </div>
      <p class="text-[11px] leading-relaxed text-amber-300/90 font-sans">
        This profile has an existing sync baseline. Save configuration first, then run <strong>--resync</strong> preview so the dry-run reflects the new exclude rules.
        <button
          type="button"
          data-testid="form-resync-preview-btn"
          :disabled="requestingPreview"
          @click="openResyncPreview"
          class="underline font-semibold text-amber-200 hover:text-white cursor-pointer ml-1 disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {{ requestingPreview ? 'Starting preview...' : 'Open --resync preview' }}
        </button>
      </p>
    </div>

    <!-- Filter Rule Simulator Panel -->
    <FilterSimulatorPanel
      v-if="showFilterSimulator"
      :profile-id="editingProfile.id || fallbackProfileId || 'default'"
      :initial-excludes="splitExcludePatterns(excludeInput)"
      :baseline-excludes="baselineExcludes"
      :has-sync-baseline="hasSyncBaseline"
      @apply-excludes="handleApplyExcludes"
    />
  </div>
</template>