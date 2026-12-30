<script setup lang="ts">
import type { ResyncBaselineItem } from '../../composables/useConflictReviewFilters'
import type { ActionDecision } from '../../types/models'

defineProps<{
  resyncConfirmationToken?: string
  hasSyntheticResync: boolean
  resyncItems: ResyncBaselineItem[]
  filteredResyncItems: ResyncBaselineItem[]
  selectedResyncIds: Set<string>
  resyncZeroDelta: boolean
  awaitingResyncPreview: boolean
  resyncPollTimedOut: boolean
  retryingResyncPreview: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-select-all'): void
  (e: 'toggle-select', id: string): void
  (e: 'batch-decide', decision: ActionDecision): void
  (e: 'stage-decision', type: 'conflict' | 'deletion', id: string, decision: ActionDecision): void
  (e: 'retry-resync-preview'): void
}>()
</script>

<template>
  <div class="space-y-3">
    <!-- Resync Baseline Banner -->
    <div class="bg-cyan-950/70 p-3 rounded-lg border border-cyan-700/60 flex items-center justify-between gap-3 text-cyan-200">
      <div class="flex items-center gap-2.5">
        <i class="pi pi-shield text-cyan-400 text-base shrink-0"></i>
        <div>
          <span class="font-bold uppercase tracking-wide text-xs">Resync Baseline Review Barrier Active</span>
          <p class="text-[11px] text-cyan-300/80 mt-0.5">
            Live resync requires confirmation of candidate modifications before initializing bisync state. No files will be overwritten until confirmed.
          </p>
        </div>
      </div>
      <div v-if="resyncConfirmationToken" class="text-right shrink-0">
        <span class="px-2 py-1 rounded bg-cyan-900 border border-cyan-600 font-mono text-[10px] text-cyan-200 font-bold">
          Token Ready
        </span>
      </div>
    </div>

    <!-- Warning banner if synthetic preview items -->
    <div v-if="hasSyntheticResync" class="p-3 bg-amber-500/10 border border-amber-500/30 rounded-lg text-xs text-amber-300 flex items-center gap-2">
      <i class="pi pi-info-circle text-amber-400 shrink-0"></i>
      <span>Previewing pending deletions from telemetry. Items are read-only until an active review session is initialized.</span>
    </div>

    <!-- Multi-select Bar for Resync -->
    <div v-if="resyncItems.length > 0 && !hasSyntheticResync" class="flex flex-wrap items-center justify-between gap-2 p-2 bg-carbon-950 rounded-lg border border-carbon-800 text-[11px]">
      <div class="flex items-center gap-2">
        <input
          type="checkbox"
          :checked="selectedResyncIds.size > 0 && selectedResyncIds.size === filteredResyncItems.length"
          :indeterminate="selectedResyncIds.size > 0 && selectedResyncIds.size < filteredResyncItems.length"
          @change="emit('toggle-select-all')"
          class="rounded border-carbon-600 bg-carbon-900 text-electric-blue cursor-pointer"
        />
        <span class="text-carbon-400">
          {{ selectedResyncIds.size > 0 ? `${selectedResyncIds.size} of ${filteredResyncItems.length} selected` : 'Select All' }}
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <button
          @click="emit('batch-decide', 'keep-local')"
          class="px-2 py-1 rounded bg-carbon-800 hover:bg-carbon-750 text-cyan-300 border border-carbon-700 transition-colors cursor-pointer"
        >
          {{ selectedResyncIds.size > 0 ? 'Keep Local (Selected)' : 'Keep All Local' }}
        </button>
        <button
          @click="emit('batch-decide', 'keep-remote')"
          class="px-2 py-1 rounded bg-carbon-800 hover:bg-carbon-750 text-cyan-300 border border-carbon-700 transition-colors cursor-pointer"
        >
          {{ selectedResyncIds.size > 0 ? 'Keep Remote (Selected)' : 'Keep All Remote' }}
        </button>
      </div>
    </div>

    <!-- Resync Diff Candidates List -->
    <div class="max-h-[350px] overflow-y-auto space-y-2 pr-1">
      <div
        v-for="r in filteredResyncItems"
        :key="r.id"
        class="p-3 rounded-lg bg-carbon-950 border border-carbon-800 flex flex-col gap-2 transition-colors hover:border-carbon-700"
        :class="{ 'border-cyan-500/40 bg-cyan-950/10': selectedResyncIds.has(r.id) }"
      >
        <div class="flex flex-col md:flex-row md:items-center justify-between gap-3">
          <div class="flex items-start gap-2.5 min-w-0 flex-1">
            <input
              v-if="!r.isSynthetic"
              type="checkbox"
              :checked="selectedResyncIds.has(r.id)"
              @change="emit('toggle-select', r.id)"
              class="mt-1 rounded border-carbon-600 bg-carbon-900 text-cyan-400 cursor-pointer shrink-0"
            />
            <div class="space-y-1 min-w-0 flex-1">
              <div class="flex items-center gap-2 flex-wrap">
                <span class="px-1.5 py-0.2 rounded font-mono text-[10px] font-bold uppercase bg-cyan-950 text-cyan-300 border border-cyan-800">
                  baseline diff
                </span>
                <span class="font-mono text-carbon-200 text-xs truncate" :title="r.path">{{ r.name || r.path }}</span>
              </div>

              <div class="text-[11px] text-carbon-500 font-mono flex items-center gap-3 flex-wrap">
                <span v-if="!r.isSynthetic || r.size">Size: {{ r.size ? `${r.size} B` : '--' }}</span>
                <span v-else class="text-carbon-400">Path-only telemetry preview (size unavailable without an active review session)</span>
                <span v-if="r.decision" class="text-cyan-300 font-semibold">
                  Staged: {{ r.decision }}
                </span>
              </div>
            </div>
          </div>

          <div v-if="r.isSynthetic" class="flex items-center shrink-0">
            <span
              class="preview-only-badge px-2 py-1 rounded bg-carbon-900 border border-amber-500/30 text-[10px] text-amber-400 font-mono flex items-center gap-1"
              title="Read-only preview from telemetry. Per-item decisions require an active server review session."
            >
              <i class="pi pi-eye text-[9px]"></i> Preview Only
            </span>
          </div>
          <div v-else class="flex items-center gap-1.5 shrink-0 font-mono text-[11px]">
            <button
              type="button"
              @click="emit('stage-decision', r.type, r.id, 'keep-local')"
              class="px-2 py-1 rounded border transition-colors cursor-pointer"
              :class="r.decision === 'keep-local' ? 'bg-cyan-600 text-white border-cyan-500 font-bold' : 'bg-carbon-850 text-carbon-300 border-carbon-700 hover:text-white'"
            >
              Keep Local
            </button>
            <button
              type="button"
              @click="emit('stage-decision', r.type, r.id, 'keep-remote')"
              class="px-2 py-1 rounded border transition-colors cursor-pointer"
              :class="r.decision === 'keep-remote' ? 'bg-cyan-600 text-white border-cyan-500 font-bold' : 'bg-carbon-850 text-carbon-300 border-carbon-700 hover:text-white'"
            >
              Keep Remote
            </button>
          </div>
        </div>
      </div>

      <div v-if="filteredResyncItems.length === 0" class="p-8 text-center text-carbon-500">
        <i
          class="pi text-2xl block mb-2"
          :class="
            resyncZeroDelta
              ? 'pi-check-circle text-emerald-400'
              : awaitingResyncPreview && !resyncConfirmationToken
                ? 'pi-spin pi-spinner text-cyan-400'
                : 'pi-sync text-cyan-400'
          "
        ></i>
        <span v-if="resyncZeroDelta" class="text-emerald-300 font-medium">
          Zero-Delta verified: Both paths are identical. Ready to confirm baseline initialization.
        </span>
        <span v-else-if="awaitingResyncPreview && !resyncConfirmationToken" class="text-cyan-300 font-medium">
          Running baseline dry-run preview... waiting for confirmation token.
        </span>
        <div v-else-if="resyncPollTimedOut && !resyncConfirmationToken" class="space-y-2">
          <p class="text-amber-300 font-medium">
            Timed out waiting for a --resync confirmation token.
          </p>
          <button
            type="button"
            data-testid="retry-resync-preview-btn"
            :disabled="retryingResyncPreview"
            @click="emit('retry-resync-preview')"
            class="px-3 py-1 rounded bg-cyan-700 hover:bg-cyan-600 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
          >
            {{ retryingResyncPreview ? 'Starting preview...' : 'Run --resync preview' }}
          </button>
        </div>
        <span v-else>
          No active resync baseline differences detected.
        </span>
      </div>
    </div>
  </div>
</template>
