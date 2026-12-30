<script setup lang="ts">
import { ref, onUnmounted } from 'vue'
import Dialog from 'primevue/dialog'
import { useRemotesStore } from '../stores/remotes'
import ConfigStepPrompt from './wizard/ConfigStepPrompt.vue'

const remotesStore = useRemotesStore()
const copied = ref(false)
const showToken = ref(false)
const configStepCount = ref(1)
let copyTimer: ReturnType<typeof setTimeout> | null = null
let reconnectConfigSeq = 0

onUnmounted(() => {
  reconnectConfigSeq += 1
  if (copyTimer) {
    clearTimeout(copyTimer)
    copyTimer = null
  }
})

function handleClose() {
  reconnectConfigSeq += 1
  remotesStore.reconnectModal.tokenInput = ''
  remotesStore.reconnectModal.tokenError = null
  remotesStore.reconnectModal.configState = null
  remotesStore.reconnectModal.configOption = null
  remotesStore.reconnectModal.configError = null
  configStepCount.value = 1
  remotesStore.reconnectModal.show = false
}

async function copyAuthorizeCommand() {
  const cmd = remotesStore.reconnectModal.authorizeCommand
  if (!cmd) return
  try {
    await navigator.clipboard.writeText(cmd)
    copied.value = true
    if (copyTimer) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copied.value = false
      copyTimer = null
    }, 2000)
  } catch {
    copied.value = false
  }
}

async function handleSaveToken() {
  if (!remotesStore.reconnectModal.remote) return
  await remotesStore.submitRemoteToken(
    remotesStore.reconnectModal.remote,
    remotesStore.reconnectModal.tokenInput
  )
}

async function handleContinueConfig(result: string) {
  const modal = remotesStore.reconnectModal
  if (!modal.remote || !modal.configState) return
  const seq = ++reconnectConfigSeq
  const res = await remotesStore.continueRemoteConfig(modal.remote, modal.configState, result)
  if (seq !== reconnectConfigSeq) return
  if (res?.status === 'config_step_required') {
    configStepCount.value += 1
  } else if (res) {
    configStepCount.value = 1
  }
}

async function handleCancel() {
  try {
    if (remotesStore.reconnectModal.remote) {
      await remotesStore.cancelReconnect(remotesStore.reconnectModal.remote)
    } else {
      await remotesStore.stopOAuth()
    }
  } catch (err) {
    console.warn('OAuth cancel reported error:', err)
  } finally {
    remotesStore.reconnectModal.show = false
  }
}
</script>

<template>
  <Dialog
    :visible="remotesStore.reconnectModal.show"
    @update:visible="(val) => { if (!val) handleClose(); else remotesStore.reconnectModal.show = true }"
    modal
    :style="{ width: '28rem', maxWidth: '95vw' }"
    :pt="{
      root: { class: 'bg-carbon-surface border border-carbon-border rounded-2xl text-slate-100 shadow-2xl p-5' },
      header: { class: 'border-b border-carbon-border pb-3 flex items-center justify-between' },
      content: { class: 'pt-3 space-y-4 text-center' },
    }"
  >
    <template #header>
      <div class="flex items-center gap-2">
        <i class="pi pi-sync text-electric-blue text-sm"></i>
        <h3 class="text-sm font-bold text-white">OAuth Re-Authentication</h3>
      </div>
    </template>

    <div class="space-y-4">
      <!-- Status Icon -->
      <div
        class="mx-auto w-12 h-12 rounded-2xl flex items-center justify-center"
        :class="
          remotesStore.reconnectModal.error
            ? 'bg-rose-500/10 text-rose-400 border border-rose-500/20'
            : remotesStore.reconnectModal.loading
            ? 'bg-electric-blue/10 text-electric-blue border border-electric-blue/20'
            : remotesStore.reconnectModal.headlessRequired
            ? 'bg-amber-500/10 text-amber-400 border border-amber-500/20'
            : 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20'
        "
      >
        <i
          v-if="remotesStore.reconnectModal.loading"
          class="pi pi-spin pi-spinner text-xl"
        ></i>
        <i
          v-else-if="remotesStore.reconnectModal.error"
          class="pi pi-exclamation-circle text-xl"
        ></i>
        <i
          v-else-if="remotesStore.reconnectModal.headlessRequired || remotesStore.reconnectModal.configState"
          class="pi pi-key text-xl"
        ></i>
        <i
          v-else
          class="pi pi-check text-xl"
        ></i>
      </div>

      <!-- Status Header -->
      <div>
        <h4 class="text-base font-bold text-white font-mono">
          {{
            remotesStore.reconnectModal.loading
              ? 'Authorizing in Browser...'
              : remotesStore.reconnectModal.error
              ? 'Reconnect Failed'
              : remotesStore.reconnectModal.configState
              ? 'Finish Remote Setup'
              : remotesStore.reconnectModal.headlessRequired
              ? 'Paste OAuth Token'
              : 'Re-Authentication Successful'
          }}
        </h4>
        <p class="text-xs text-slate-400 mt-1 font-mono">
          Remote: <span class="text-white font-semibold">{{ remotesStore.reconnectModal.remote }}</span>
        </p>
      </div>

      <!-- Detailed Info & Fallback OAuth URL -->
      <div class="text-xs text-slate-300 bg-carbon-bg p-3.5 rounded-xl border border-carbon-border space-y-2 text-left font-mono">
        <p class="leading-relaxed">
          {{
            remotesStore.reconnectModal.msg ||
            remotesStore.reconnectModal.error ||
            'Please grant access in the browser window that opened.'
          }}
        </p>

        <div v-if="remotesStore.reconnectModal.configState" class="pt-2 border-t border-carbon-border/80">
          <ConfigStepPrompt
            :remote-name="remotesStore.reconnectModal.remote"
            :config-state="remotesStore.reconnectModal.configState"
            :config-option="remotesStore.reconnectModal.configOption"
            :step-number="configStepCount"
            :loading="remotesStore.reconnectModal.submittingConfig"
            :error-msg="remotesStore.reconnectModal.configError"
            @submit="handleContinueConfig"
          />
        </div>

        <div v-else-if="remotesStore.reconnectModal.headlessRequired" class="pt-2 border-t border-carbon-border/80 space-y-2.5">
          <div v-if="remotesStore.reconnectModal.authorizeCommand">
            <span class="text-[11px] text-slate-400 block mb-1">Run on a machine with a browser:</span>
            <div class="flex items-center gap-2 bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5">
              <code class="text-[11px] text-emerald-300 flex-1 break-all select-all">{{ remotesStore.reconnectModal.authorizeCommand }}</code>
              <button
                type="button"
                @click="copyAuthorizeCommand"
                class="px-2 py-1 text-[10px] rounded bg-carbon-elevated hover:bg-slate-700 text-slate-200 border border-carbon-border cursor-pointer shrink-0"
              >
                {{ copied ? 'Copied' : 'Copy' }}
              </button>
            </div>
          </div>

          <div>
            <div class="flex items-center justify-between mb-1">
              <label class="text-[11px] text-slate-300">Pasted JSON Token</label>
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
              v-model="remotesStore.reconnectModal.tokenInput"
              rows="3"
              placeholder='{"access_token":"...","refresh_token":"...","expiry":"..."}'
              class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-200 focus:outline-none focus:border-electric-blue font-mono"
            ></textarea>
            <input
              v-else
              type="password"
              v-model="remotesStore.reconnectModal.tokenInput"
              placeholder='{"access_token":"...","refresh_token":"...","expiry":"..."}'
              autocomplete="off"
              class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-200 focus:outline-none focus:border-electric-blue font-mono"
            />
            <p v-if="remotesStore.reconnectModal.tokenError" class="text-[11px] text-rose-400 mt-1">
              {{ remotesStore.reconnectModal.tokenError }}
            </p>
          </div>
        </div>

        <div v-if="remotesStore.reconnectModal.authUrl" class="pt-2 border-t border-carbon-border/80">
          <span class="text-[11px] text-slate-400 block mb-1">If the browser did not open automatically:</span>
          <a
            :href="remotesStore.reconnectModal.authUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-electric-blue hover:underline text-[11px] break-all inline-flex items-center gap-1"
          >
            <span>Open OAuth Authorization Page</span>
            <i class="pi pi-external-link text-[10px]"></i>
          </a>
        </div>
      </div>

      <!-- Actions -->
      <div class="flex items-center justify-center gap-2 pt-2">
        <button
          v-if="remotesStore.reconnectModal.loading"
          type="button"
          @click="handleCancel"
          class="px-4 py-2 bg-carbon-elevated hover:bg-slate-800 text-slate-300 border border-carbon-border rounded-xl text-xs font-semibold transition-colors cursor-pointer"
        >
          Cancel Authorization
        </button>
        <template v-else-if="remotesStore.reconnectModal.headlessRequired">
          <button
            type="button"
            @click="handleClose"
            class="px-4 py-2 bg-carbon-elevated hover:bg-slate-800 text-slate-300 border border-carbon-border rounded-xl text-xs font-semibold transition-colors cursor-pointer"
          >
            Close
          </button>
          <button
            type="button"
            @click="handleSaveToken"
            :disabled="remotesStore.reconnectModal.submittingToken"
            class="px-5 py-2 bg-emerald-500 hover:bg-emerald-400 text-black rounded-xl text-xs font-bold font-mono transition-colors cursor-pointer shadow disabled:opacity-50"
          >
            {{ remotesStore.reconnectModal.submittingToken ? 'Saving...' : 'Save Token' }}
          </button>
        </template>
        <button
          v-else
          type="button"
          @click="handleClose"
          class="px-5 py-2 bg-electric-blue hover:bg-sky-400 text-black rounded-xl text-xs font-bold font-mono transition-colors cursor-pointer shadow"
        >
          Done
        </button>
      </div>
    </div>
  </Dialog>
</template>
