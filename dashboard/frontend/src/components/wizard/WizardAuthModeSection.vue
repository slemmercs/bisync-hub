<template>
  <div class="p-3.5 bg-carbon-surface border border-carbon-border rounded-xl space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <label class="text-slate-200 font-semibold text-xs flex items-center gap-1.5">
        <i class="pi pi-shield text-emerald-400 text-xs"></i>
        <span>Authentication Mode</span>
      </label>
      <div class="inline-flex rounded-lg bg-carbon-canvas p-1 border border-carbon-border text-[11px]">
        <button
          type="button"
          @click="form.authMode = 'browser'"
          :class="form.authMode === 'browser' ? 'bg-electric-blue text-black font-bold shadow' : 'text-slate-400 hover:text-white'"
          class="px-2.5 py-1 rounded-md transition-all cursor-pointer flex items-center gap-1.5"
          title="Automatic browser sign-in"
        >
          <i class="pi pi-globe text-[11px]" :class="form.authMode === 'browser' ? 'text-black' : 'text-emerald-400'"></i>
          <span>Browser OAuth</span>
        </button>
        <button
          type="button"
          @click="form.authMode = 'custom'"
          :class="form.authMode === 'custom' ? 'bg-electric-blue text-black font-bold shadow' : 'text-slate-400 hover:text-white'"
          class="px-2.5 py-1 rounded-md transition-all cursor-pointer flex items-center gap-1.5"
          title="Custom Client ID and Secret"
        >
          <i class="pi pi-key text-[11px]" :class="form.authMode === 'custom' ? 'text-black' : 'text-amber-400'"></i>
          <span>Custom Credentials</span>
        </button>
        <button
          type="button"
          @click="form.authMode = 'token'"
          :class="form.authMode === 'token' ? 'bg-electric-blue text-black font-bold shadow' : 'text-slate-400 hover:text-white'"
          class="px-2.5 py-1 rounded-md transition-all cursor-pointer flex items-center gap-1.5"
          title="Paste JSON token from rclone authorize (headless / Docker)"
        >
          <i class="pi pi-code text-[11px]" :class="form.authMode === 'token' ? 'text-black' : 'text-sky-400'"></i>
          <span>Token Paste</span>
        </button>
      </div>
    </div>

    <div v-if="isHeadless" class="p-2.5 rounded-lg bg-amber-500/10 border border-amber-500/20 text-[11px] text-amber-200 font-sans">
      Headless/Docker environment detected — token-paste mode is recommended because no local browser is available.
    </div>

    <div v-if="form.authMode === 'browser'" class="p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/20 text-xs text-emerald-300 flex items-start gap-2.5">
      <i class="pi pi-check-circle text-emerald-400 text-base shrink-0 mt-0.5"></i>
      <div class="space-y-1">
        <span class="font-bold block text-white">Interactive Browser Authorization</span>
        <p class="text-[11px] text-emerald-300/90 leading-relaxed font-sans">
          Upon deployment, Bisync Hub will coordinate with Rclone's local web server to launch a browser authorization window to sign into your {{ provider?.name }} account.
        </p>
      </div>
    </div>

    <div v-else-if="form.authMode === 'custom'" class="space-y-3 pt-1">
      <p class="text-[11px] text-slate-400 font-sans leading-relaxed">
        Recommended for Google Drive &amp; OneDrive to use your own cloud project credentials and avoid shared rate limits.
      </p>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <div>
          <label class="block text-slate-300 mb-1 text-[11px]">OAuth Client ID</label>
          <input
            type="text"
            v-model="form.customClientId"
            placeholder="e.g. 123456789.apps.googleusercontent.com"
            class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-slate-200 focus:outline-none focus:border-electric-blue"
          />
        </div>
        <div>
          <div class="flex justify-between items-center mb-1">
            <label class="text-slate-300 text-[11px]">OAuth Client Secret</label>
            <button
              type="button"
              @click="showSecret = !showSecret"
              class="text-[10px] text-electric-blue hover:text-sky-300 cursor-pointer font-sans"
            >
              {{ showSecret ? 'Hide' : 'Show' }}
            </button>
          </div>
          <input
            :type="showSecret ? 'text' : 'password'"
            v-model="form.customClientSecret"
            placeholder="e.g. GOCSPX-..."
            class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-slate-200 focus:outline-none focus:border-electric-blue"
          />
        </div>
      </div>
    </div>

    <div v-else-if="form.authMode === 'token'" class="space-y-2.5 pt-1">
      <p class="text-[11px] text-slate-400 font-sans leading-relaxed">
        Run the command below on a machine with a web browser, then paste the returned JSON token object.
      </p>
      <div class="flex items-center gap-2 bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5">
        <code class="text-[11px] text-emerald-300 flex-1 break-all select-all">{{ authorizeCommand }}</code>
        <button
          type="button"
          @click="copyAuthorizeCommand"
          class="px-2 py-1 text-[10px] rounded bg-carbon-elevated hover:bg-slate-700 text-slate-200 border border-carbon-border cursor-pointer shrink-0"
        >
          {{ copiedTokenCmd ? 'Copied' : 'Copy' }}
        </button>
      </div>
      <div>
        <div class="flex justify-between items-center mb-1">
          <label class="text-slate-300 text-[11px]">OAuth Token JSON</label>
          <button
            type="button"
            @click="showToken = !showToken"
            class="text-[10px] text-electric-blue hover:text-sky-300 cursor-pointer font-sans"
          >
            {{ showToken ? 'Hide' : 'Show' }}
          </button>
        </div>
        <textarea
          v-if="showToken"
          v-model="form.oauthToken"
          rows="3"
          placeholder='{"access_token":"...","refresh_token":"...","expiry":"..."}'
          class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-200 focus:outline-none focus:border-electric-blue font-mono"
        ></textarea>
        <input
          v-else
          type="password"
          v-model="form.oauthToken"
          placeholder='{"access_token":"...","refresh_token":"...","expiry":"..."}'
          autocomplete="off"
          class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-200 focus:outline-none focus:border-electric-blue font-mono"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onUnmounted } from 'vue'
import type { ProviderCatalogItem, WizardConfigForm } from '../../types'

const props = defineProps<{
  provider: ProviderCatalogItem | null
  form: WizardConfigForm
  isHeadless?: boolean
}>()

const showSecret = ref<boolean>(false)
const showToken = ref<boolean>(false)
const copiedTokenCmd = ref<boolean>(false)
let copyTimer: ReturnType<typeof setTimeout> | null = null

onUnmounted(() => {
  if (copyTimer) {
    clearTimeout(copyTimer)
    copyTimer = null
  }
})

const authorizeCommand = computed(() => {
  const raw = props.provider?.name || ''
  const safe = /^[a-zA-Z0-9_-]+$/.test(raw) ? raw : '<provider>'
  return `rclone authorize "${safe}"`
})

async function copyAuthorizeCommand() {
  try {
    await navigator.clipboard.writeText(authorizeCommand.value)
    copiedTokenCmd.value = true
    if (copyTimer) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copiedTokenCmd.value = false
      copyTimer = null
    }, 2000)
  } catch {
    copiedTokenCmd.value = false
  }
}
</script>
