<script setup lang="ts">
import { formatBytes } from '../../composables/useFormatters'
import { formatSuggestedAction } from '../../utils/conflict-metadata'
import type { ActionDecision, DeletionCandidate, PendingDeletionsData } from '../../types/models'

defineProps<{
  hasPendingDeletions: boolean
  pendingDeletions: PendingDeletionsData | null | undefined
  authorizingForce: boolean
  normalDeletions: DeletionCandidate[]
  filteredDeletions: DeletionCandidate[]
  filteredRawDeletions: string[]
  selectedDeletionIds: Set<string>
  getRiskBadgeClass: (risk?: string) => string
  getRiskTierClass: (risk?: string) => string
}>()

const emit = defineEmits<{
  (e: 'authorize-force-sync'): void
  (e: 'toggle-select-all'): void
  (e: 'toggle-select', id: string): void
  (e: 'batch-decide', decision: ActionDecision): void
  (e: 'stage-decision', id: string, decision: ActionDecision): void
}>()
</script>

<template>
  <div class="space-y-3">
    <!-- Safety Alert Banner if pending deletions exist -->
    <div v-if="hasPendingDeletions" class="p-3 bg-amber-950/20 border border-amber-600/30 rounded-xl text-[11px] text-amber-200/90 flex items-center justify-between gap-3">
      <div class="flex items-center gap-2">
        <i class="pi pi-exclamation-triangle text-amber-400 shrink-0"></i>
        <span>Queued deletions exceed safe thresholds. Authorizing with <strong>--force</strong> will purge items on next run.</span>
      </div>
      <button
        type="button"
        @click="emit('authorize-force-sync')"
        :disabled="authorizingForce"
        class="px-3 py-1 bg-rose-600 hover:bg-rose-500 text-white rounded-lg text-xs font-bold transition-colors shrink-0 cursor-pointer disabled:opacity-50 flex items-center gap-1.5"
      >
        <i v-if="authorizingForce" class="pi pi-spin pi-spinner text-xs"></i>
        <i v-else class="pi pi-bolt text-xs"></i>
        <span>Authorize with --force</span>
      </button>
    </div>

    <!-- Multi-select & Batch Bar for Deletions -->
    <div v-if="normalDeletions.length > 0" class="flex flex-wrap items-center justify-between gap-2 p-2 bg-carbon-950 rounded-lg border border-carbon-800 text-[11px]">
      <div class="flex items-center gap-2">
        <input
          type="checkbox"
          :checked="selectedDeletionIds.size > 0 && selectedDeletionIds.size === filteredDeletions.length"
          :indeterminate="selectedDeletionIds.size > 0 && selectedDeletionIds.size < filteredDeletions.length"
          @change="emit('toggle-select-all')"
          class="rounded border-carbon-600 bg-carbon-900 text-electric-blue cursor-pointer"
        />
        <span class="text-carbon-400">
          {{ selectedDeletionIds.size > 0 ? `${selectedDeletionIds.size} of ${filteredDeletions.length} selected` : 'Select All' }}
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <button
          @click="emit('batch-decide', 'accept-delete')"
          class="px-2 py-1 rounded bg-carbon-800 hover:bg-carbon-750 text-rose-400 border border-carbon-700 transition-colors cursor-pointer"
        >
          {{ selectedDeletionIds.size > 0 ? 'Confirm Delete (Selected)' : 'Confirm All Deletes' }}
        </button>
        <button
          @click="emit('batch-decide', 'restore-item')"
          class="px-2 py-1 rounded bg-carbon-800 hover:bg-carbon-750 text-emerald-300 border border-carbon-700 transition-colors cursor-pointer"
        >
          {{ selectedDeletionIds.size > 0 ? 'Restore Item (Selected)' : 'Restore All Deletions' }}
        </button>
      </div>
    </div>

    <!-- Deletion Candidates List -->
    <div class="max-h-[350px] overflow-y-auto space-y-2 pr-1">
      <!-- Session Candidate Deletions -->
      <div
        v-for="d in filteredDeletions"
        :key="d.id"
        class="p-3 rounded-lg bg-carbon-950 border border-carbon-800 flex flex-col gap-2 transition-colors hover:border-carbon-700"
        :class="{ 'border-electric-500/40 bg-electric-950/10': selectedDeletionIds.has(d.id) }"
      >
        <div class="flex flex-col md:flex-row md:items-center justify-between gap-3">
          <div class="flex items-start gap-2.5 min-w-0 flex-1">
            <input
              type="checkbox"
              :checked="selectedDeletionIds.has(d.id)"
              @change="emit('toggle-select', d.id)"
              class="mt-1 rounded border-carbon-600 bg-carbon-900 text-electric-blue cursor-pointer shrink-0"
            />
            <div class="space-y-1 min-w-0 flex-1">
              <div class="flex items-center gap-2 flex-wrap">
                <span class="px-1.5 py-0.2 rounded font-mono text-[10px] font-bold uppercase bg-red-950 text-red-400 border border-red-800">
                  deletion
                </span>
                <span class="font-mono text-carbon-200 text-xs truncate" :title="d.path">{{ d.name || d.path }}</span>

                <div v-if="d.recommendation" class="flex items-center gap-1.5 flex-wrap">
                  <span
                    data-testid="deletion-recommendation-badge"
                    class="px-1.5 py-0.5 rounded text-[10px] font-mono font-bold uppercase flex items-center gap-1"
                    :class="getRiskBadgeClass(d.recommendation.risk)"
                    :title="`Advisory heuristic suggestion: ${formatSuggestedAction(d.recommendation.suggested_action)} (${Math.round(d.recommendation.confidence * 100)}% confidence)${d.recommendation.primary_reason ? ' — ' + d.recommendation.primary_reason : ''}`"
                  >
                    <i class="pi pi-bolt text-[9px]"></i>
                    Suggested: {{ formatSuggestedAction(d.recommendation.suggested_action) }} · {{ Math.round(d.recommendation.confidence * 100) }}% conf
                  </span>
                  <span
                    class="px-1.5 py-0.5 rounded text-[9px] font-mono border"
                    :class="getRiskTierClass(d.recommendation.risk)"
                  >
                    {{ d.recommendation.risk || 'LOW' }} RISK
                  </span>
                </div>
              </div>

              <div class="text-[11px] text-carbon-500 font-mono flex items-center gap-3 flex-wrap">
                <span>Source: {{ d.source }}</span>
                <span>Size: {{ d.size ? formatBytes(d.size) : '--' }}</span>
                <span v-if="d.decision" class="text-electric-blue font-semibold">
                  Staged: {{ d.decision }}
                </span>
                <span
                  v-if="d.decision && d.recommendation?.suggested_action && d.decision !== d.recommendation.suggested_action"
                  data-testid="deletion-override-badge"
                  class="px-1.5 py-0.2 rounded text-[10px] bg-amber-950/60 text-amber-300 border border-amber-700/60"
                >
                  Overrides suggestion
                </span>
              </div>

              <div v-if="d.recommendation?.primary_reason" class="text-[11px] text-amber-300/80 italic font-sans flex items-center gap-1.5 pt-0.5">
                <i class="pi pi-info-circle text-[10px] text-amber-400 shrink-0"></i>
                <span>{{ d.recommendation.primary_reason }}</span>
              </div>
            </div>
          </div>

          <div class="flex items-center gap-1.5 shrink-0 font-mono text-[11px]">
            <button
              type="button"
              @click="emit('stage-decision', d.id, 'accept-delete')"
              class="px-2 py-1 rounded border transition-colors cursor-pointer"
              :class="d.decision === 'accept-delete' ? 'bg-red-600 text-white border-red-500 font-bold' : 'bg-carbon-850 text-carbon-300 border-carbon-700 hover:text-white'"
            >
              Confirm Delete
            </button>
            <button
              type="button"
              @click="emit('stage-decision', d.id, 'restore-item')"
              class="px-2 py-1 rounded border transition-colors cursor-pointer"
              :class="d.decision === 'restore-item' ? 'bg-emerald-600 text-white border-emerald-500 font-bold' : 'bg-carbon-850 text-carbon-300 border-carbon-700 hover:text-white'"
            >
              Restore Item
            </button>
          </div>
        </div>
      </div>

      <!-- Fallback raw queued files list if no session deletions parsed -->
      <template v-if="normalDeletions.length === 0 && (pendingDeletions?.files?.length || 0) > 0">
        <div
          v-for="file in filteredRawDeletions"
          :key="file"
          class="px-3 py-2 rounded-lg bg-carbon-950 border border-carbon-800 text-carbon-200 flex items-center justify-between gap-2"
        >
          <span class="truncate text-rose-300 font-mono text-[11px]" :title="file">
            <span class="text-rose-500 font-bold mr-1.5">✕</span>{{ file }}
          </span>
          <span class="text-[10px] uppercase font-mono px-1.5 py-0.5 rounded bg-rose-950/60 text-rose-400 border border-rose-800">
            Queued Delete
          </span>
        </div>
      </template>

      <div v-if="normalDeletions.length === 0 && (!pendingDeletions || (pendingDeletions.files?.length || 0) === 0)" class="p-8 text-center text-carbon-500">
        <i class="pi pi-shield text-2xl text-emerald-400 block mb-2"></i>
        No pending deletions blocked by safety thresholds.
      </div>
    </div>
  </div>
</template>
