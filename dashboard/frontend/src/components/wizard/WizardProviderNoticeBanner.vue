<template>
  <!-- Bisync Incompatibility Notice (union / combine) -->
  <div
    v-if="variant === 'incompatibility' && isBisyncBad"
    class="p-3 rounded-lg bg-amber-500/10 border border-amber-500/20 text-xs text-amber-300 flex items-start gap-2.5"
  >
    <i class="pi pi-exclamation-triangle text-amber-400 text-base shrink-0 mt-0.5"></i>
    <div class="space-y-1">
      <span class="font-bold block text-white">{{ provider?.name?.toUpperCase() }} Bisync Incompatibility</span>
      <p class="text-[11px] text-amber-300/90 leading-relaxed font-sans">
        {{ provider?.name }} backends cannot be targeted for bidirectional sync due to asymmetric write ambiguity. Linked sync profile provisioning is disabled.
      </p>
    </div>
  </div>

  <!-- Pipeline Visualization Badge (shown when virtual overlays are active) -->
  <div
    v-else-if="variant === 'pipeline' && !isVirtual && (encryptRemote || accelerateHasher)"
    class="p-2.5 rounded-xl bg-carbon-surface border border-carbon-border/60 flex items-center justify-between gap-3 text-xs"
  >
    <span class="text-slate-400 text-[11px] font-sans flex items-center gap-1.5">
      <i class="pi pi-sitemap text-electric-blue text-xs"></i>
      Pipeline Topology:
    </span>
    <div class="flex items-center gap-1.5 font-mono text-[11px] overflow-x-auto">
      <span class="px-2 py-0.5 rounded bg-slate-800 text-slate-300 border border-slate-700">
        {{ baseName }}
      </span>
      <i class="pi pi-arrow-right text-[9px] text-slate-500"></i>
      <template v-if="encryptRemote">
        <span class="px-2 py-0.5 rounded bg-cyan-950/60 text-cyan-400 border border-cyan-800">
          {{ baseName }}_crypt
        </span>
        <i v-if="accelerateHasher" class="pi pi-arrow-right text-[9px] text-slate-500"></i>
      </template>
      <span v-if="accelerateHasher" class="px-2 py-0.5 rounded bg-violet-950/60 text-violet-400 border border-violet-800">
        {{ baseName }}_hasher
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { ProviderCatalogItem } from '../../types'

const props = defineProps<{
  variant: 'incompatibility' | 'pipeline'
  provider: ProviderCatalogItem | null
  isBisyncBad?: boolean
  isVirtual?: boolean
  remoteName?: string
  encryptRemote?: boolean
  accelerateHasher?: boolean
}>()

const baseName = computed(() => props.remoteName?.trim() || 'base')
</script>
