<script setup lang="ts">
import { useAppStore } from '../../stores/app'

const emit = defineEmits<{
  (e: 'openProfiles'): void
  (e: 'openRemoteWizard'): void
}>()

const appStore = useAppStore()

function handleQuickNewProfile() {
  appStore.setQuickCreate(false)
  emit('openProfiles')
}

function handleQuickNewRemote() {
  appStore.setQuickCreate(false)
  emit('openRemoteWizard')
}

function handleOpenShortcuts() {
  appStore.setQuickCreate(false)
  appStore.openShortcutsModal()
}
</script>

<template>
  <!-- Global Quick-Create Menu -->
  <div class="relative">
    <button
      type="button"
      @click="appStore.toggleQuickCreate()"
      class="flex items-center gap-1.5 px-3 py-1 rounded-md bg-electric-600 hover:bg-electric-500 text-white text-xs font-semibold shadow-sm transition-all cursor-pointer"
      title="Global Quick Action (C / Ctrl+K)"
    >
      <i class="pi pi-plus text-xs"></i>
      <span>Create</span>
      <i class="pi pi-chevron-down text-[10px] transition-transform duration-200" :class="appStore.quickCreateOpen ? 'rotate-180' : ''"></i>
    </button>

    <!-- Quick Create Dropdown Menu -->
    <div
      v-if="appStore.quickCreateOpen"
      class="absolute right-0 mt-2 w-56 bg-carbon-900 border border-carbon-700 rounded-xl shadow-2xl z-50 overflow-hidden text-xs py-1"
    >
      <div class="px-3 py-1.5 text-[10px] uppercase font-bold text-carbon-400 border-b border-carbon-800 tracking-wider">
        Quick Actions
      </div>
      <button
        type="button"
        @click="handleQuickNewProfile"
        class="w-full px-3 py-2 text-left hover:bg-carbon-800 text-carbon-100 flex items-center justify-between cursor-pointer transition-colors"
      >
        <div class="flex items-center gap-2">
          <i class="pi pi-folder-plus text-electric-400"></i>
          <span class="font-medium">New Sync Profile</span>
        </div>
        <kbd class="px-1.5 py-0.5 rounded bg-carbon-850 text-carbon-400 border border-carbon-700 text-[10px] font-mono">N</kbd>
      </button>
      <button
        type="button"
        @click="handleQuickNewRemote"
        class="w-full px-3 py-2 text-left hover:bg-carbon-800 text-carbon-100 flex items-center justify-between cursor-pointer transition-colors"
      >
        <div class="flex items-center gap-2">
          <i class="pi pi-cloud-upload text-emerald-400"></i>
          <span class="font-medium">Connect Remote</span>
        </div>
        <kbd class="px-1.5 py-0.5 rounded bg-carbon-850 text-carbon-400 border border-carbon-700 text-[10px] font-mono">R</kbd>
      </button>
      <div class="border-t border-carbon-800 my-1"></div>
      <button
        type="button"
        @click="handleOpenShortcuts"
        class="w-full px-3 py-1.5 text-left hover:bg-carbon-800 text-carbon-400 hover:text-carbon-200 flex items-center justify-between cursor-pointer transition-colors"
      >
        <div class="flex items-center gap-2">
          <i class="pi pi-compass text-carbon-400"></i>
          <span>Keyboard Shortcuts</span>
        </div>
        <kbd class="px-1.5 py-0.5 rounded bg-carbon-850 text-carbon-400 border border-carbon-700 text-[10px] font-mono">?</kbd>
      </button>
    </div>
  </div>
</template>
