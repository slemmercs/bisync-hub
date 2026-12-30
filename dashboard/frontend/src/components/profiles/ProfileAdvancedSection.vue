<script setup lang="ts">
import FlagsBuilder from '../FlagsBuilder.vue'
import type { Profile } from '../../types/models'
import type { ProviderOptionSchema } from '../../data/provider-options-schema'

defineProps<{
  editingProfile: Partial<Profile>
  activeRemoteType: string
  activeProviderOptions: ProviderOptionSchema[]
}>()
</script>

<template>
  <div class="space-y-4">
    <!-- Dynamic Target Provider Options (Tier 1 Providers) -->
    <div v-if="activeProviderOptions.length > 0" class="p-3 bg-carbon-surface/60 border border-carbon-border rounded-xl space-y-2.5">
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-2">
          <label class="text-xs font-semibold text-slate-200">Target Provider Options</label>
          <span class="text-[9px] px-2 py-0.5 rounded font-mono font-bold uppercase bg-emerald-500/10 text-emerald-400 border border-emerald-500/20">
            {{ activeRemoteType }}
          </span>
        </div>
        <span class="text-[10px] text-slate-500 font-mono">{{ editingProfile.remote }}</span>
      </div>

      <div class="grid grid-cols-2 sm:grid-cols-3 gap-2">
        <label
          v-for="opt in activeProviderOptions.filter((o) => o.type === 'bool')"
          :key="opt.key"
          class="flex items-center gap-2 p-2 bg-carbon-bg rounded-lg border border-carbon-border cursor-pointer hover:border-slate-600 transition"
          :title="opt.desc"
        >
          <input
            v-if="editingProfile.flags?.provider_options"
            type="checkbox"
            v-model="editingProfile.flags.provider_options[opt.key]"
            class="rounded bg-carbon-surface border-carbon-border text-electric-blue"
          />
          <span class="text-[11px] text-slate-300 font-medium">{{ opt.label }}</span>
        </label>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <div
          v-for="opt in activeProviderOptions.filter((o) => o.type !== 'bool')"
          :key="opt.key"
        >
          <label class="block text-[10px] font-semibold text-slate-400 mb-1">{{ opt.label }}</label>
          <select
            v-if="opt.type === 'select' && editingProfile.flags?.provider_options"
            v-model="editingProfile.flags.provider_options[opt.key]"
            class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
          >
            <option v-for="c in opt.options" :key="c" :value="c">{{ c }}</option>
          </select>
          <input
            v-else-if="editingProfile.flags?.provider_options"
            v-model="editingProfile.flags.provider_options[opt.key]"
            type="text"
            :placeholder="opt.placeholder || ''"
            class="w-full bg-carbon-bg border border-carbon-border rounded-md px-2 py-1 text-xs text-white font-mono focus:outline-none focus:border-electric-blue"
          />
        </div>
      </div>
    </div>

    <!-- Guided Flags Builder -->
    <FlagsBuilder
      v-if="editingProfile.flags"
      v-model="editingProfile.flags.custom_flags"
      :remote-type="activeRemoteType"
    />
  </div>
</template>
