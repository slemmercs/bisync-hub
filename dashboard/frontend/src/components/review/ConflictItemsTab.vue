<script setup lang="ts">
import { formatBytes } from '../../composables/useFormatters'
import {
  formatConflictModTime,
  formatShortHash,
  formatSuggestedAction,
  getHashDelta,
  getLargerSide,
  getNewerSide,
} from '../../utils/conflict-metadata'
import type { ActionDecision, ConflictCandidate } from '../../types/models'

export interface ConflictHashEntry {
  localHash?: string
  remoteHash?: string
  algorithm?: string
}

defineProps<{
  normalConflicts: ConflictCandidate[]
  filteredConflicts: ConflictCandidate[]
  selectedConflictIds: Set<string>
  conflictHashes: Record<string, ConflictHashEntry>
  loading: boolean
  getRiskBadgeClass: (risk?: string) => string
  getRiskTierClass: (risk?: string) => string
}>()

const emit = defineEmits<{
  (e: 'toggle-select-all'): void
  (e: 'toggle-select', id: string): void
  (e: 'auto-apply-heuristics'): void
  (e: 'batch-decide', decision: ActionDecision): void
  (e: 'stage-decision', id: string, decision: ActionDecision): void
  (e: 'open-compare', candidate: ConflictCandidate): void
  (e: 'open-preview', candidate: ConflictCandidate, side: 'local' | 'remote'): void
}>()
</script>

<template>
  <div class="space-y-3">
    <!-- Multi-select & Batch Bar -->
    <div v-if="normalConflicts.length > 0" class="flex flex-wrap items-center justify-between gap-2 p-2 bg-carbon-950 rounded-lg border border-carbon-800 text-[11px]">
      <div class="flex items-center gap-2">
        <input
          type="checkbox"
          :checked="selectedConflictIds.size > 0 && selectedConflictIds.size === filteredConflicts.length"
          :indeterminate="selectedConflictIds.size > 0 && selectedConflictIds.size < filteredConflicts.length"
          @change="emit('toggle-select-all')"
          class="rounded border-carbon-600 bg-carbon-900 text-electric-blue cursor-pointer"
        />
        <span class="text-carbon-400">
          {{ selectedConflictIds.size > 0 ? `${selectedConflictIds.size} of ${filteredConflicts.length} selected` : 'Select All' }}
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <button
          @click="emit('auto-apply-heuristics')"
          :disabled="loading"
          class="px-2.5 py-1 rounded bg-amber-500/20 hover:bg-amber-500/30 text-amber-300 border border-amber-500/50 font-semibold transition-colors flex items-center gap-1.5 cursor-pointer disabled:opacity-40"
          title="Auto-apply rule-based heuristic recommendations (minimum 70% confidence, medium risk ceiling)"
        >
          <i class="pi pi-bolt text-xs text-amber-400"></i>
          <span>Auto-Apply Recommendations</span>
        </button>
        <button
          @click="emit('batch-decide', 'keep-local')"
          class="px-2 py-1 rounded bg-carbon-800 hover:bg-carbon-750 text-electric-blue border border-carbon-700 transition-colors cursor-pointer"
        >
          {{ selectedConflictIds.size > 0 ? 'Keep Local (Selected)' : 'Keep All Local' }}
        </button>
        <button
          @click="emit('batch-decide', 'keep-remote')"
          class="px-2 py-1 rounded bg-carbon-800 hover:bg-carbon-750 text-electric-blue border border-carbon-700 transition-colors cursor-pointer"
        >
          {{ selectedConflictIds.size > 0 ? 'Keep Remote (Selected)' : 'Keep All Remote' }}
        </button>
        <button
          @click="emit('batch-decide', 'keep-both')"
          class="px-2 py-1 rounded bg-carbon-800 hover:bg-carbon-750 text-indigo-300 border border-carbon-700 transition-colors cursor-pointer"
        >
          {{ selectedConflictIds.size > 0 ? 'Keep Both (Selected)' : 'Keep Both (Rename)' }}
        </button>
      </div>
    </div>
    <!-- Conflict Candidates List -->
    <div class="max-h-[350px] overflow-y-auto space-y-2 pr-1">
      <div
        v-for="c in filteredConflicts"
        :key="c.id"
        class="p-3 rounded-lg bg-carbon-950 border border-carbon-800 flex flex-col gap-2 transition-colors hover:border-carbon-700"
        :class="{ 'border-electric-500/40 bg-electric-950/10': selectedConflictIds.has(c.id) }"
      >
        <div class="flex flex-col md:flex-row md:items-center justify-between gap-3">
          <div class="flex items-start gap-2.5 min-w-0 flex-1">
            <input
              type="checkbox"
              :checked="selectedConflictIds.has(c.id)"
              @change="emit('toggle-select', c.id)"
              class="mt-1 rounded border-carbon-600 bg-carbon-900 text-electric-blue cursor-pointer shrink-0"
            />
            <div class="space-y-1 min-w-0 flex-1">
              <div class="flex items-center gap-2 flex-wrap">
                <span class="px-1.5 py-0.2 rounded font-mono text-[10px] font-bold uppercase bg-amber-950 text-amber-400 border border-amber-800">
                  conflict
                </span>
                <span class="font-mono text-carbon-200 text-xs truncate" :title="c.path">{{ c.name || c.path }}</span>

                <!-- Heuristic Badge -->
                <div v-if="c.recommendation" class="flex items-center gap-1.5 flex-wrap">
                  <span
                    class="px-1.5 py-0.5 rounded text-[10px] font-mono font-bold uppercase flex items-center gap-1"
                    :class="getRiskBadgeClass(c.recommendation.risk)"
                    :title="`Advisory heuristic suggestion: ${formatSuggestedAction(c.recommendation.suggested_action)} (${Math.round(c.recommendation.confidence * 100)}% confidence)`"
                  >
                    <i class="pi pi-bolt text-[9px]"></i>
                    Suggested: {{ formatSuggestedAction(c.recommendation.suggested_action) }} · {{ Math.round(c.recommendation.confidence * 100) }}% conf
                  </span>
                  <span
                    class="px-1.5 py-0.5 rounded text-[9px] font-mono border"
                    :class="getRiskTierClass(c.recommendation.risk)"
                  >
                    {{ c.recommendation.risk || 'LOW' }} RISK
                  </span>
                </div>
              </div>

              <!-- Side-by-Side Metadata Comparison Grid (Local vs. Remote) -->
              <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 pt-1 text-[11px] font-mono">
                <div
                  data-testid="conflict-meta-local"
                  class="p-2 rounded bg-carbon-900/80 border border-carbon-800 space-y-1"
                >
                  <div class="flex items-center justify-between gap-2">
                    <span class="text-[10px] font-bold uppercase tracking-wide text-indigo-300">Local</span>
                    <div class="flex items-center gap-1">
                      <span
                        v-if="getNewerSide(c.local_mod_time, c.remote_mod_time) === 'local'"
                        class="px-1.5 py-0.2 rounded text-[9px] font-bold uppercase bg-sky-950 text-sky-300 border border-sky-700/60"
                      >Newer</span>
                      <span
                        v-if="getLargerSide(c.local_size, c.remote_size) === 'local'"
                        class="px-1.5 py-0.2 rounded text-[9px] font-bold uppercase bg-indigo-950 text-indigo-300 border border-indigo-700/60"
                      >Larger</span>
                    </div>
                  </div>
                  <div class="flex items-center justify-between text-carbon-300">
                    <span class="text-carbon-500">Size</span>
                    <span>{{ formatBytes(c.local_size) }}</span>
                  </div>
                  <div class="flex items-center justify-between text-carbon-300">
                    <span class="text-carbon-500">Modified</span>
                    <span>{{ formatConflictModTime(c.local_mod_time) }}</span>
                  </div>
                  <div class="flex items-center justify-between text-carbon-300 gap-2">
                    <span class="text-carbon-500 shrink-0">Hash</span>
                    <span
                      class="truncate"
                      :class="conflictHashes[c.id]?.localHash ? 'text-carbon-200' : 'text-carbon-500'"
                      :title="conflictHashes[c.id]?.localHash || 'Not yet computed'"
                    >{{ formatShortHash(conflictHashes[c.id]?.localHash) }}</span>
                  </div>
                </div>

                <div
                  data-testid="conflict-meta-remote"
                  class="p-2 rounded bg-carbon-900/80 border border-carbon-800 space-y-1"
                >
                  <div class="flex items-center justify-between gap-2">
                    <span class="text-[10px] font-bold uppercase tracking-wide text-emerald-300">Remote</span>
                    <div class="flex items-center gap-1">
                      <span
                        v-if="getNewerSide(c.local_mod_time, c.remote_mod_time) === 'remote'"
                        class="px-1.5 py-0.2 rounded text-[9px] font-bold uppercase bg-sky-950 text-sky-300 border border-sky-700/60"
                      >Newer</span>
                      <span
                        v-if="getLargerSide(c.local_size, c.remote_size) === 'remote'"
                        class="px-1.5 py-0.2 rounded text-[9px] font-bold uppercase bg-emerald-950 text-emerald-300 border border-emerald-700/60"
                      >Larger</span>
                    </div>
                  </div>
                  <div class="flex items-center justify-between text-carbon-300">
                    <span class="text-carbon-500">Size</span>
                    <span>{{ formatBytes(c.remote_size) }}</span>
                  </div>
                  <div class="flex items-center justify-between text-carbon-300">
                    <span class="text-carbon-500">Modified</span>
                    <span>{{ formatConflictModTime(c.remote_mod_time) }}</span>
                  </div>
                  <div class="flex items-center justify-between text-carbon-300 gap-2">
                    <span class="text-carbon-500 shrink-0">Hash</span>
                    <span
                      class="truncate"
                      :class="conflictHashes[c.id]?.remoteHash ? 'text-carbon-200' : 'text-carbon-500'"
                      :title="conflictHashes[c.id]?.remoteHash || 'Not yet computed'"
                    >{{ formatShortHash(conflictHashes[c.id]?.remoteHash) }}</span>
                  </div>
                </div>
              </div>
              <!-- Inline Hash Delta & Safe Inspection Actions -->
              <div class="flex flex-wrap items-center gap-2 pt-1 text-[11px] font-mono">
                <span
                  v-if="conflictHashes[c.id]"
                  data-testid="conflict-hash-delta"
                  class="px-1.5 py-0.5 rounded text-[10px] font-bold uppercase border"
                  :class="getHashDelta(conflictHashes[c.id]?.localHash, conflictHashes[c.id]?.remoteHash) === 'match'
                    ? 'bg-emerald-950/70 text-emerald-300 border-emerald-700/60'
                    : getHashDelta(conflictHashes[c.id]?.localHash, conflictHashes[c.id]?.remoteHash) === 'differ'
                      ? 'bg-amber-950/70 text-amber-300 border-amber-700/60'
                      : 'bg-carbon-900 text-carbon-400 border-carbon-700'"
                >
                  <template v-if="getHashDelta(conflictHashes[c.id]?.localHash, conflictHashes[c.id]?.remoteHash) === 'match'">
                    Hash Match ({{ conflictHashes[c.id]?.algorithm?.toUpperCase() || 'HASH' }})
                  </template>
                  <template v-else-if="getHashDelta(conflictHashes[c.id]?.localHash, conflictHashes[c.id]?.remoteHash) === 'differ'">
                    Hashes Differ ({{ conflictHashes[c.id]?.algorithm?.toUpperCase() || 'HASH' }})
                  </template>
                  <template v-else>
                    No Common Hash
                  </template>
                </span>

                <button
                  type="button"
                  data-testid="compare-hashes-btn"
                  @click="emit('open-compare', c)"
                  class="px-2 py-0.5 rounded bg-carbon-900 hover:bg-carbon-800 text-electric-blue border border-carbon-700 transition-colors cursor-pointer flex items-center gap-1"
                >
                  <i class="pi pi-arrows-h text-[10px]"></i>
                  <span>Compare Hashes</span>
                </button>
                <button
                  type="button"
                  data-testid="preview-local-btn"
                  @click="emit('open-preview', c, 'local')"
                  class="px-2 py-0.5 rounded bg-carbon-900 hover:bg-carbon-800 text-indigo-300 border border-carbon-700 transition-colors cursor-pointer flex items-center gap-1"
                >
                  <i class="pi pi-eye text-[10px]"></i>
                  <span>Preview Local</span>
                </button>
                <button
                  type="button"
                  data-testid="preview-remote-btn"
                  @click="emit('open-preview', c, 'remote')"
                  class="px-2 py-0.5 rounded bg-carbon-900 hover:bg-carbon-800 text-emerald-300 border border-carbon-700 transition-colors cursor-pointer flex items-center gap-1"
                >
                  <i class="pi pi-eye text-[10px]"></i>
                  <span>Preview Remote</span>
                </button>
                <span v-if="c.decision" class="text-electric-blue font-semibold">
                  Staged: {{ c.decision }}
                </span>
              </div>

              <div v-if="c.recommendation?.primary_reason" class="text-[11px] text-amber-300/80 italic font-sans flex items-center gap-1.5 pt-0.5">
                <i class="pi pi-info-circle text-[10px] text-amber-400 shrink-0"></i>
                <span>{{ c.recommendation.primary_reason }}</span>
              </div>
            </div>
          </div>

          <!-- Action Buttons -->
          <div class="flex items-center gap-1.5 shrink-0 font-mono text-[11px]">
            <button
              type="button"
              @click="emit('stage-decision', c.id, 'keep-local')"
              class="px-2 py-1 rounded border transition-colors cursor-pointer"
              :class="c.decision === 'keep-local' ? 'bg-electric-600 text-white border-electric-400 font-bold' : 'bg-carbon-850 text-carbon-300 border-carbon-700 hover:text-white'"
            >
              Keep Local
            </button>
            <button
              type="button"
              @click="emit('stage-decision', c.id, 'keep-remote')"
              class="px-2 py-1 rounded border transition-colors cursor-pointer"
              :class="c.decision === 'keep-remote' ? 'bg-electric-600 text-white border-electric-400 font-bold' : 'bg-carbon-850 text-carbon-300 border-carbon-700 hover:text-white'"
            >
              Keep Remote
            </button>
            <button
              type="button"
              @click="emit('stage-decision', c.id, 'keep-both')"
              class="px-2 py-1 rounded border transition-colors cursor-pointer"
              :class="c.decision === 'keep-both' ? 'bg-indigo-600 text-white border-indigo-500 font-bold' : 'bg-carbon-850 text-carbon-300 border-carbon-700 hover:text-white'"
            >
              Keep Both
            </button>
          </div>
        </div>
      </div>

      <div v-if="filteredConflicts.length === 0" class="p-8 text-center text-carbon-500">
        <i class="pi pi-check-circle text-2xl text-emerald-400 block mb-2"></i>
        No conflict candidates requiring resolution.
      </div>
    </div>
  </div>
</template>
