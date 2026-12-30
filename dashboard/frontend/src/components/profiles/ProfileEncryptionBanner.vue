<script setup lang="ts">
defineProps<{
  isSwitchingEncryption: boolean
  pipeline: {
    isEncrypted: boolean
    isAccelerated: boolean
    chain: string[]
  }
  cryptOverlay?: string
}>()
</script>

<template>
  <!-- Encryption Switch Warning -->
  <div
    v-if="isSwitchingEncryption"
    class="p-3 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-300 space-y-1"
  >
    <div class="flex items-center gap-1.5 font-bold text-amber-200">
      <i class="pi pi-exclamation-triangle text-amber-400"></i>
      <span>Switching Encryption Target Requires Resync (--resync)</span>
    </div>
    <p class="text-[11px] leading-relaxed text-amber-300/90 font-sans">
      You are changing between an encrypted (Crypt) and an unencrypted remote target. Existing bisync state listings will not match. A full <strong>--resync</strong> is required after saving to re-index directory state safely.
    </p>
  </div>

  <!-- Selected Remote Overlay Pipeline Preview -->
  <div
    v-if="pipeline.chain.length > 1"
    class="p-2.5 rounded-xl bg-carbon-surface/80 border border-carbon-border/70 flex items-center justify-between gap-3 text-xs"
  >
    <div class="flex items-center gap-2">
      <span
        v-if="pipeline.isEncrypted"
        class="px-1.5 py-0.5 rounded font-mono font-bold uppercase text-[9px] bg-cyan-500/10 text-cyan-400 border border-cyan-500/20 flex items-center gap-1"
      >
        <i class="pi pi-shield text-[9px]"></i> Encrypted
      </span>
      <span
        v-if="pipeline.isAccelerated"
        class="px-1.5 py-0.5 rounded font-mono font-bold uppercase text-[9px] bg-violet-500/10 text-violet-400 border border-violet-500/20 flex items-center gap-1"
      >
        <i class="pi pi-bolt text-[9px]"></i> Accelerated
      </span>
      <span class="text-[11px] text-slate-400 font-sans">Pipeline:</span>
    </div>
    <div class="flex items-center gap-1.5 font-mono text-[11px] overflow-x-auto">
      <span class="px-1.5 py-0.2 rounded bg-slate-800 text-slate-300 border border-slate-700 text-[10px]">local</span>
      <i class="pi pi-arrow-right text-[8px] text-slate-500"></i>
      <template v-for="(node, idx) in pipeline.chain" :key="node">
        <span
          class="px-1.5 py-0.2 rounded border text-[10px]"
          :class="
            idx === 0 && pipeline.isEncrypted
              ? 'bg-cyan-950/60 text-cyan-300 border-cyan-800'
              : idx === 0 && pipeline.isAccelerated
                ? 'bg-violet-950/60 text-violet-300 border-violet-800'
                : 'bg-slate-900 text-slate-400 border-slate-800'
          "
        >
          {{ node }}
        </span>
        <i v-if="idx < pipeline.chain.length - 1" class="pi pi-arrow-right text-[8px] text-slate-500"></i>
      </template>
    </div>
  </div>

  <!-- Hint if plain base remote selected and crypt overlay is available -->
  <div
    v-if="!pipeline.isEncrypted && cryptOverlay"
    class="text-[11px] text-cyan-400/90 flex items-center gap-1.5 font-sans px-1"
  >
    <i class="pi pi-info-circle text-xs shrink-0"></i>
    <span>Tip: Encrypted overlay <strong>{{ cryptOverlay }}</strong> is configured for this remote. Select it to bisync encrypted ciphertext.</span>
  </div>
</template>
