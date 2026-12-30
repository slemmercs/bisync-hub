<script setup lang="ts">
import { ref, onUnmounted } from 'vue'

const props = defineProps<{
  remoteName: string
  authorizeCommand: string
  loading?: boolean
  errorMsg?: string | null
  showFinishLater?: boolean
}>()

const emit = defineEmits<{
  (e: 'submit', token: string): void
  (e: 'cancel'): void
}>()

const tokenInput = ref('')
const showToken = ref(false)
const copied = ref(false)
let copyTimer: ReturnType<typeof setTimeout> | null = null

onUnmounted(() => {
  tokenInput.value = ''
  if (copyTimer) {
    clearTimeout(copyTimer)
    copyTimer = null
  }
})

async function copyCommand() {
  try {
    await navigator.clipboard.writeText(props.authorizeCommand)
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

function handleSubmit() {
  if (props.loading || !tokenInput.value.trim()) return
  emit('submit', tokenInput.value)
}

function clearToken() {
  tokenInput.value = ''
  showToken.value = false
}

defineExpose({ clearToken })
</script>

<template>
  <div class="space-y-2.5">
    <p class="text-[11px] text-amber-100/90 font-sans leading-relaxed">
      No local browser needed — run this command on a computer with a web browser, then paste the returned JSON token below to finish authenticating <strong>{{ remoteName }}</strong>:
    </p>
    <div class="flex items-center gap-2 bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5">
      <code class="text-[11px] text-emerald-300 flex-1 break-all select-all font-mono">{{ authorizeCommand }}</code>
      <button
        type="button"
        @click="copyCommand"
        class="px-2 py-1 text-[10px] rounded bg-carbon-elevated hover:bg-slate-700 text-slate-200 border border-carbon-border cursor-pointer shrink-0 font-mono"
      >
        {{ copied ? 'Copied' : 'Copy' }}
      </button>
    </div>
    <div>
      <div class="flex items-center justify-between mb-1">
        <label class="text-[11px] text-slate-200 font-semibold font-mono">OAuth Token JSON</label>
        <button
          type="button"
          @click="showToken = !showToken"
          class="text-[10px] text-electric-blue hover:text-sky-300 cursor-pointer"
        >
          {{ showToken ? 'Hide' : 'Show' }}
        </button>
      </div>
      <textarea
        v-if="showToken"
        v-model="tokenInput"
        rows="3"
        placeholder='{"access_token":"...","refresh_token":"...","expiry":"..."}'
        class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-200 focus:outline-none focus:border-electric-blue font-mono"
      ></textarea>
      <input
        v-else
        type="password"
        v-model="tokenInput"
        placeholder='{"access_token":"...","refresh_token":"...","expiry":"..."}'
        autocomplete="off"
        class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-200 focus:outline-none focus:border-electric-blue font-mono"
      />
    </div>
    <div v-if="errorMsg" class="text-[11px] text-rose-300 font-mono">
      {{ errorMsg }}
    </div>
    <div class="flex items-center justify-end gap-2">
      <button
        v-if="showFinishLater"
        type="button"
        @click="emit('cancel')"
        class="px-3 py-1.5 rounded-lg bg-carbon-elevated hover:bg-slate-700 text-slate-200 border border-carbon-border text-[11px] font-mono cursor-pointer"
      >
        Finish Later
      </button>
      <button
        type="button"
        :disabled="loading || !tokenInput.trim()"
        @click="handleSubmit"
        class="px-3.5 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-black font-bold text-[11px] font-mono cursor-pointer disabled:opacity-40 flex items-center gap-1.5"
      >
        <i class="pi" :class="loading ? 'pi-spin pi-spinner' : 'pi-check'"></i>
        <span>Save Token &amp; Finish</span>
      </button>
    </div>
  </div>
</template>
