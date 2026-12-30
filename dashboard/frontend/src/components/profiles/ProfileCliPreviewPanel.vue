<script setup lang="ts">
defineProps<{
  cliPreview: string
  expanded: boolean
  copied: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-expanded'): void
  (e: 'copy'): void
}>()
</script>

<template>
  <div class="bg-carbon-bg border border-carbon-border rounded-xl px-3 py-2 space-y-1.5">
    <div class="flex items-center justify-between gap-2 text-[11px] text-slate-400">
      <button
        type="button"
        data-testid="toggle-cli-preview-btn"
        @click="emit('toggle-expanded')"
        class="flex items-center gap-1.5 font-semibold text-slate-300 hover:text-white cursor-pointer"
      >
        <i :class="expanded ? 'pi pi-chevron-down' : 'pi pi-chevron-right'" class="text-[10px]"></i>
        <span>Live Compiled CLI Preview</span>
      </button>
      <div class="flex items-center gap-3 min-w-0">
        <span
          v-if="!expanded"
          class="hidden md:inline font-mono text-[10px] text-emerald-300/80 truncate max-w-[26rem]"
          :title="cliPreview"
        >
          {{ cliPreview }}
        </span>
        <button
          type="button"
          @click="emit('copy')"
          class="text-electric-blue hover:underline cursor-pointer flex items-center gap-1 font-mono shrink-0"
        >
          <i :class="copied ? 'pi pi-check text-emerald-400' : 'pi pi-copy text-xs'"></i>
          <span>{{ copied ? 'Copied!' : 'Copy CLI' }}</span>
        </button>
      </div>
    </div>
    <div
      v-show="expanded"
      class="font-mono text-[11px] p-2 bg-carbon-surface rounded-lg border border-carbon-border text-emerald-300 break-all select-all"
    >
      {{ cliPreview }}
    </div>
  </div>
</template>
