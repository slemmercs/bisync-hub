<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useRemotesStore } from '../../stores/remotes'
import type { Profile } from '../../types/models'
import { PROVIDER_OPTIONS_SCHEMA, type ProviderOptionSchema } from '../../data/provider-options-schema'
import { splitExcludePatterns } from '../../utils/globUtils'
import { hasExcludeChanges, profileHasSyncBaseline } from '../../data/filter-presets'
import { useProfileCliPreview } from '../../composables/useProfileCliPreview'
import ProfileSafetySection from './ProfileSafetySection.vue'
import ProfileAdvancedSection from './ProfileAdvancedSection.vue'
import ProfileEncryptionBanner from './ProfileEncryptionBanner.vue'
import ProfileCliPreviewPanel from './ProfileCliPreviewPanel.vue'

const props = defineProps<{
  isCreate: boolean
  profile: Partial<Profile>
  normalizedRemotes: Array<{
    name: string
    type: string
    rawName?: string
    underlying_remote?: string
    underlying_path?: string
    crypt_overlay?: string
    hasher_overlay?: string
  }>
}>()

const emit = defineEmits<{
  (e: 'save', profile: Partial<Profile>, excludeInput: string, confirmModeTransition?: boolean): void
  (e: 'cancel'): void
  (e: 'open-remote-wizard'): void
}>()

const remotesStore = useRemotesStore()

const editingProfile = ref<Partial<Profile>>(JSON.parse(JSON.stringify(props.profile)))
if (!editingProfile.value.engine_mode) {
  editingProfile.value.engine_mode = 'bisync'
}
const excludeInput = ref((props.profile.exclude_patterns || []).join(', '))
const activeSection = ref<'general' | 'safety' | 'advanced'>('general')
const hasAttemptedSave = ref(false)
const confirmModeTransition = ref(false)

const isOneWayCopy = computed(() => editingProfile.value.engine_mode === 'one_way_copy')
const originalEngineMode = computed(() => props.profile.engine_mode || 'bisync')
const isChangingEngineMode = computed(
  () =>
    !props.isCreate &&
    hasSyncBaseline.value &&
    (editingProfile.value.engine_mode || 'bisync') !== originalEngineMode.value
)

defineExpose({ activeSection })

const hasMissingRequiredGeneral = computed(() => {
  return (
    !editingProfile.value.name?.trim() ||
    !editingProfile.value.local_path?.trim() ||
    !editingProfile.value.remote?.trim()
  )
})

const advancedFlagsCount = computed(() => {
  let count = 0
  if (editingProfile.value.flags?.custom_flags?.trim()) count++
  const provOpts = editingProfile.value.flags?.provider_options || {}
  for (const opt of activeProviderOptions.value) {
    const val = provOpts[opt.key]
    if (opt.type === 'bool' && (val === true || val === 'true')) count++
    else if (opt.type !== 'bool' && val && val !== opt.default) count++
  }
  return count
})

const selectedRemoteInfo = computed(() => {
  const r = (editingProfile.value.remote || '').replace(/:+$/, '').trim().toLowerCase()
  if (!r || r === 'local') return null
  return remotesStore.remotes.find((x) => (x.name || '').toLowerCase() === r) || null
})

const selectedRemotePipeline = computed(() => {
  const r = (editingProfile.value.remote || '').replace(/:+$/, '').trim()
  if (!r || r.toLowerCase() === 'local') {
    return { isEncrypted: false, isAccelerated: false, chain: [] as string[] }
  }

  let isEncrypted = false
  let isAccelerated = false
  const chain: string[] = [r]
  let currentName = r
  const visited = new Set<string>([r.toLowerCase()])

  while (currentName) {
    const entry = (remotesStore.remotes || []).find(
      (x) => (x.name || '').toLowerCase() === currentName.toLowerCase()
    )
    if (!entry) break
    const rtype = (entry.type || '').toLowerCase()
    if (rtype === 'crypt') isEncrypted = true
    if (rtype === 'hasher') isAccelerated = true

    if (entry.underlying_remote && !visited.has(entry.underlying_remote.toLowerCase())) {
      chain.push(entry.underlying_remote)
      visited.add(entry.underlying_remote.toLowerCase())
      currentName = entry.underlying_remote
    } else {
      break
    }
  }

  return { isEncrypted, isAccelerated, chain }
})

const originalRemoteInfo = computed(() => {
  const orig = (props.profile.remote || '').replace(/:+$/, '').trim().toLowerCase()
  if (!orig || orig === 'local') return null
  return remotesStore.remotes.find((x) => (x.name || '').toLowerCase() === orig) || null
})

const isSwitchingEncryption = computed(() => {
  if (props.isCreate || isOneWayCopy.value) return false
  const origType = (originalRemoteInfo.value?.type || '').toLowerCase()
  const newType = (selectedRemoteInfo.value?.type || '').toLowerCase()
  const origEncrypted = origType === 'crypt'
  const newEncrypted = newType === 'crypt'
  return origEncrypted !== newEncrypted
})

const hasSyncBaseline = computed(() => !props.isCreate && profileHasSyncBaseline(props.profile))

const baselineExcludes = computed(() => props.profile.exclude_patterns || [])

const isModifyingExcludesWithBaseline = computed(() => {
  if (!hasSyncBaseline.value || isOneWayCopy.value) return false
  return hasExcludeChanges(baselineExcludes.value, splitExcludePatterns(excludeInput.value))
})

watch(
  () => editingProfile.value.engine_mode,
  () => {
    confirmModeTransition.value = false
  }
)

watch(
  () => props.profile,
  (newVal) => {
    editingProfile.value = JSON.parse(JSON.stringify(newVal))
    if (!editingProfile.value.engine_mode) {
      editingProfile.value.engine_mode = 'bisync'
    }
    excludeInput.value = (newVal.exclude_patterns || []).join(', ')
    confirmModeTransition.value = false
    ensureProviderOptionsDefaults()
  },
  { deep: true }
)

const activeRemoteType = computed(() => {
  const r = (editingProfile.value.remote || '').replace(/:+$/, '').trim().toLowerCase()
  if (!r || r === 'local') return 'local'
  const f = props.normalizedRemotes.find((x) => x.name.toLowerCase() === r)
  return f?.type?.toLowerCase() || 'generic'
})

const activeProviderOptions = computed<ProviderOptionSchema[]>(() => {
  return PROVIDER_OPTIONS_SCHEMA.filter((o) => o.provider === activeRemoteType.value)
})

function ensureProviderOptionsDefaults() {
  if (!editingProfile.value.flags) editingProfile.value.flags = {}
  if (!editingProfile.value.flags.provider_options) editingProfile.value.flags.provider_options = {}

  for (const opt of activeProviderOptions.value) {
    if (editingProfile.value.flags.provider_options[opt.key] === undefined) {
      if (opt.type === 'bool') {
        editingProfile.value.flags.provider_options[opt.key] = opt.default === 'true'
      } else if (opt.default) {
        editingProfile.value.flags.provider_options[opt.key] = opt.default
      }
    }
  }
}

watch(activeRemoteType, () => {
  ensureProviderOptionsDefaults()
})

const { cliCopied, cliExpanded, synthesizedCliPreview, copyCli } = useProfileCliPreview(
  editingProfile,
  activeProviderOptions,
  activeRemoteType,
  excludeInput
)

function handleSave() {
  hasAttemptedSave.value = true
  if (isChangingEngineMode.value && !confirmModeTransition.value) {
    return
  }
  emit('save', editingProfile.value, excludeInput.value, confirmModeTransition.value)
}
</script>

<template>
  <div class="flex flex-col max-h-[75vh] text-xs">
    <!-- Sub-tab Navigation -->
    <div
      role="tablist"
      aria-label="Profile configuration sections"
      class="flex items-center gap-1 p-1 mb-3 bg-carbon-bg border border-carbon-border rounded-xl shrink-0"
    >
      <button
        type="button"
        role="tab"
        data-testid="form-section-tab-general"
        :aria-selected="activeSection === 'general'"
        @click="activeSection = 'general'"
        class="flex-1 flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold transition cursor-pointer"
        :class="
          activeSection === 'general'
            ? 'bg-carbon-elevated text-white border border-carbon-border shadow-sm'
            : 'text-slate-400 hover:text-white border border-transparent'
        "
      >
        <i class="pi pi-sliders-h text-[11px]"></i>
        <span>General</span>
        <span
          v-if="hasAttemptedSave && hasMissingRequiredGeneral"
          data-testid="tab-dot-general-error"
          title="Required field missing"
          class="w-1.5 h-1.5 rounded-full bg-rose-400"
        ></span>
        <span
          v-else-if="isSwitchingEncryption"
          data-testid="tab-dot-general-warning"
          title="Switching encryption target requires --resync"
          class="w-1.5 h-1.5 rounded-full bg-amber-400"
        ></span>
      </button>

      <button
        type="button"
        role="tab"
        data-testid="form-section-tab-safety"
        :aria-selected="activeSection === 'safety'"
        @click="activeSection = 'safety'"
        class="flex-1 flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold transition cursor-pointer"
        :class="
          activeSection === 'safety'
            ? 'bg-carbon-elevated text-white border border-carbon-border shadow-sm'
            : 'text-slate-400 hover:text-white border border-transparent'
        "
      >
        <i class="pi pi-shield text-[11px]"></i>
        <span>Safety &amp; Filters</span>
        <span
          v-if="isModifyingExcludesWithBaseline"
          data-testid="tab-dot-safety-warning"
          title="Filter changes require --resync"
          class="w-1.5 h-1.5 rounded-full bg-amber-400"
        ></span>
      </button>

      <button
        type="button"
        role="tab"
        data-testid="form-section-tab-advanced"
        :aria-selected="activeSection === 'advanced'"
        @click="activeSection = 'advanced'"
        class="flex-1 flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold transition cursor-pointer"
        :class="
          activeSection === 'advanced'
            ? 'bg-carbon-elevated text-white border border-carbon-border shadow-sm'
            : 'text-slate-400 hover:text-white border border-transparent'
        "
      >
        <i class="pi pi-cog text-[11px]"></i>
        <span>Advanced</span>
        <span
          v-if="advancedFlagsCount > 0"
          class="px-1.5 py-0.2 rounded-full bg-electric-blue/20 text-electric-400 font-mono text-[10px]"
        >
          {{ advancedFlagsCount }}
        </span>
      </button>
    </div>

    <!-- Scrollable Tab Content -->
    <div class="flex-1 overflow-y-auto pr-1 space-y-4 min-h-0">
      <!-- ==================== SECTION: GENERAL ==================== -->
      <div v-show="activeSection === 'general'" data-testid="form-section-general" class="space-y-4">
        <!-- Identity & Remote Target -->
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <div>
        <label class="block text-slate-300 font-semibold mb-1">Profile Name <span class="text-rose-400">*</span></label>
        <input
          v-model="editingProfile.name"
          type="text"
          placeholder="e.g. Work Drive Sync"
          class="w-full bg-carbon-bg border border-carbon-border rounded-lg px-3 py-1.5 text-xs text-white focus:outline-none focus:border-electric-blue"
        />
      </div>
      <div>
        <div class="flex items-center justify-between mb-1">
          <label class="block text-slate-300 font-semibold">Profile ID</label>
          <span class="text-[10px] text-slate-500 font-mono">{{ !isCreate ? 'immutable' : 'auto-generated' }}</span>
        </div>
        <input
          v-model="editingProfile.id"
          type="text"
          :disabled="!isCreate"
          class="w-full bg-carbon-bg border border-carbon-border disabled:opacity-50 rounded-lg px-3 py-1.5 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        />
      </div>
    </div>

    <div class="flex items-center justify-between p-2.5 bg-carbon-surface/60 border border-carbon-border rounded-xl">
      <div>
        <div class="text-xs font-semibold text-slate-200">Profile Active</div>
        <div class="text-[11px] text-slate-400">Enable or disable manual and scheduled synchronization for this profile.</div>
      </div>
      <label class="inline-flex items-center gap-2 cursor-pointer select-none">
        <input
          v-model="editingProfile.enabled"
          type="checkbox"
          class="rounded bg-carbon-bg border-carbon-border text-electric-blue focus:ring-0 w-4 h-4 cursor-pointer"
        />
        <span class="text-xs font-mono font-semibold" :class="editingProfile.enabled ? 'text-emerald-400' : 'text-slate-500'">
          {{ editingProfile.enabled ? 'ENABLED' : 'DISABLED' }}
        </span>
      </label>
    </div>

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <div>
        <label class="block text-slate-300 font-semibold mb-1">Storage Remote <span class="text-rose-400">*</span></label>
        <select
          v-if="normalizedRemotes.length > 0"
          v-model="editingProfile.remote"
          @change="editingProfile.remote = ($event.target as HTMLSelectElement).value.replace(/:+$/, '').trim()"
          class="w-full bg-carbon-bg border border-carbon-border rounded-lg px-3 py-1.5 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        >
          <option v-for="r in normalizedRemotes" :key="r.name" :value="r.name">{{ r.name }} ({{ r.type }})</option>
        </select>
        <input
          v-else
          v-model="editingProfile.remote"
          @blur="editingProfile.remote = (editingProfile.remote || '').replace(/:+$/, '').trim()"
          type="text"
          placeholder="e.g. gdrive"
          class="w-full bg-carbon-bg border border-carbon-border rounded-lg px-3 py-1.5 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        />
        <div class="mt-1 flex items-center justify-between text-[11px]">
          <span class="text-slate-500">Need a new target?</span>
          <button
            type="button"
            @click="emit('open-remote-wizard')"
            class="text-electric-blue hover:underline cursor-pointer"
          >
            + Provision Remote
          </button>
        </div>
      </div>
      <div>
        <label class="block text-slate-300 font-semibold mb-1">Remote Subpath (Optional)</label>
        <input
          v-model="editingProfile.remote_path"
          type="text"
          placeholder="e.g. Documents"
          class="w-full bg-carbon-bg border border-carbon-border rounded-lg px-3 py-1.5 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        />
      </div>
    </div>

    <!-- Encryption Switch Warning & Overlay Pipeline -->
    <ProfileEncryptionBanner
      :is-switching-encryption="isSwitchingEncryption"
      :pipeline="selectedRemotePipeline"
      :crypt-overlay="selectedRemoteInfo?.crypt_overlay"
    />

    <div>
      <label class="block text-slate-300 font-semibold mb-1">Local Directory Path <span class="text-rose-400">*</span></label>
      <input
        v-model="editingProfile.local_path"
        type="text"
        placeholder="e.g. ~/Sync/Documents"
        class="w-full bg-carbon-bg border border-carbon-border rounded-lg px-3 py-1.5 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
      />
    </div>

    <!-- Engine Mode Selector & Warnings -->
    <div class="p-3 bg-carbon-surface/60 border border-carbon-border rounded-xl space-y-2.5">
      <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
        <div>
          <label class="block text-xs font-semibold text-slate-200">Engine Mode</label>
          <p class="text-[11px] text-slate-400">
            Choose two-way bidirectional sync or additive one-way copy from local to remote.
          </p>
        </div>
        <select
          v-model="editingProfile.engine_mode"
          data-testid="engine-mode-select"
          class="bg-carbon-bg border border-carbon-border rounded-lg px-3 py-1.5 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
        >
          <option value="bisync">Two-Way Bisync (bisync)</option>
          <option value="one_way_copy">One-Way Copy (one_way_copy)</option>
        </select>
      </div>

      <div
        v-if="isOneWayCopy"
        data-testid="one-way-copy-warning"
        class="p-2.5 rounded-lg bg-amber-950/50 border border-amber-700/70 text-amber-200 text-[11px] leading-relaxed flex items-start gap-2"
      >
        <i class="pi pi-exclamation-triangle text-amber-400 mt-0.5 shrink-0"></i>
        <span>
          <strong>One-Way Copy (Additive):</strong> Never deletes destination files, but
          <strong>overwrites differing destination files</strong> when the source changes.
          Manual edits on the destination may be replaced. Bisync-only settings (Review, Compare, Conflict) are hidden and preserved if you switch back.
        </span>
      </div>

      <label
        v-if="isChangingEngineMode"
        data-testid="mode-transition-confirm"
        class="flex items-start gap-2 p-2.5 rounded-lg bg-rose-950/40 border border-rose-700/60 text-rose-200 text-[11px] cursor-pointer select-none"
      >
        <input
          v-model="confirmModeTransition"
          type="checkbox"
          class="mt-0.5 rounded bg-carbon-bg border-rose-500 text-rose-500 focus:ring-0 w-3.5 h-3.5 cursor-pointer"
        />
        <span>
          Confirm changing engine mode from <code>{{ originalEngineMode }}</code> to
          <code>{{ editingProfile.engine_mode }}</code>. This transition will be recorded in profile version history.
        </span>
      </label>
    </div>

    <!-- Core Sync & Comparison Settings Grid -->
    <div
      class="grid gap-3 p-3 bg-carbon-surface/60 border border-carbon-border rounded-xl"
      :class="isOneWayCopy ? 'grid-cols-1 sm:grid-cols-2' : 'grid-cols-2 sm:grid-cols-4'"
    >
      <div>
        <label class="block text-[11px] text-slate-400 font-semibold mb-1">Schedule</label>
        <select
          v-model="editingProfile.schedule"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white focus:outline-none focus:border-electric-blue"
        >
          <option value="manual">Manual</option>
          <option value="15m">15 min</option>
          <option value="30m">30 min</option>
          <option value="1h">1 hour</option>
          <option value="4h">4 hours</option>
          <option value="daily">Daily</option>
        </select>
      </div>
      <div v-if="!isOneWayCopy">
        <label class="block text-[11px] text-slate-400 font-semibold mb-1">Review</label>
        <select
          v-model="editingProfile.review_mode"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white focus:outline-none focus:border-electric-blue"
        >
          <option value="disabled">Disabled</option>
          <option value="deletions">Deletions</option>
          <option value="conflicts">Conflicts</option>
          <option value="all">All</option>
        </select>
      </div>
      <div v-if="!isOneWayCopy">
        <label class="block text-[11px] text-slate-400 font-semibold mb-1">Compare</label>
        <select
          v-if="editingProfile.flags"
          v-model="editingProfile.flags.compare_mode"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white focus:outline-none focus:border-electric-blue"
        >
          <option value="size,modtime">Size & ModTime</option>
          <option value="size,modtime,checksum">Size, ModTime, Hash</option>
          <option value="checksum">Hash Only</option>
          <option value="modtime">ModTime Only</option>
        </select>
      </div>
      <div v-if="!isOneWayCopy">
        <label class="block text-[11px] text-slate-400 font-semibold mb-1">Conflict</label>
        <select
          v-if="editingProfile.flags"
          v-model="editingProfile.flags.conflict_resolve"
          class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white focus:outline-none focus:border-electric-blue"
        >
          <option value="newer">Newer Wins</option>
          <option value="older">Older Wins</option>
          <option value="larger">Larger Wins</option>
          <option value="smaller">Smaller Wins</option>
          <option value="path1">Local Wins</option>
          <option value="path2">Remote Wins</option>
        </select>
      </div>
    </div>

      </div>

      <!-- ==================== SECTION: SAFETY & FILTERS ==================== -->
      <div v-show="activeSection === 'safety'" data-testid="form-section-safety">
        <ProfileSafetySection
          :editing-profile="editingProfile"
          :fallback-profile-id="props.profile.id"
          :active-remote-type="activeRemoteType"
          v-model:exclude-input="excludeInput"
          :has-sync-baseline="hasSyncBaseline"
          :baseline-excludes="baselineExcludes"
          :is-modifying-excludes-with-baseline="isModifyingExcludesWithBaseline"
        />
      </div>

      <!-- ==================== SECTION: ADVANCED ==================== -->
      <div v-show="activeSection === 'advanced'" data-testid="form-section-advanced">
        <ProfileAdvancedSection
          :editing-profile="editingProfile"
          :active-remote-type="activeRemoteType"
          :active-provider-options="activeProviderOptions"
        />
      </div>
    </div>

    <!-- Pinned Footer: Compact/Expandable CLI Preview + Actions -->
    <div class="shrink-0 mt-3 pt-2.5 border-t border-carbon-border space-y-2.5 bg-carbon-surface">
      <ProfileCliPreviewPanel
        :cli-preview="synthesizedCliPreview"
        :expanded="cliExpanded"
        :copied="cliCopied"
        @toggle-expanded="cliExpanded = !cliExpanded"
        @copy="copyCli"
      />

      <!-- Action Buttons -->
      <div class="flex items-center justify-end gap-2">
        <button
          type="button"
          @click="emit('cancel')"
          class="px-3 py-1.5 bg-carbon-elevated text-slate-300 rounded-lg text-xs cursor-pointer hover:bg-carbon-border transition"
        >
          Cancel
        </button>
        <button
          type="button"
          :disabled="isChangingEngineMode && !confirmModeTransition"
          :title="isChangingEngineMode && !confirmModeTransition ? 'Confirm the engine mode transition above before saving' : undefined"
          @click="handleSave()"
          class="px-4 py-1.5 bg-electric-blue hover:bg-electric-blue/90 disabled:opacity-50 disabled:cursor-not-allowed text-white rounded-lg text-xs font-semibold cursor-pointer transition shadow-sm"
        >
          Save Configuration
        </button>
      </div>
    </div>
  </div>
</template>
