<template>
  <Dialog
    :visible="remotesStore.wizardOpen"
    @update:visible="val => !val && remotesStore.closeWizard()"
    modal
    :style="{ width: '90vw', maxWidth: '850px' }"
    :pt="{
      root: { class: 'bg-carbon-surface border border-carbon-border rounded-2xl shadow-2xl overflow-hidden' },
      header: { class: 'p-4 sm:p-5 border-b border-carbon-border bg-carbon-surface flex justify-between items-center text-white' },
      content: { class: 'p-5 bg-carbon-canvas flex flex-col max-h-[80vh] overflow-y-auto space-y-4' },
      closeButton: { class: 'text-slate-400 hover:text-white hover:bg-carbon-elevated rounded-lg p-1.5 transition-colors cursor-pointer' }
    }"
  >
    <template #header>
      <div class="flex items-center gap-2.5">
        <div class="w-8 h-8 rounded-xl bg-electric-blue/10 border border-electric-blue/30 flex items-center justify-center text-electric-blue shrink-0">
          <i class="pi pi-plus text-xs"></i>
        </div>
        <div>
          <h3 class="text-sm font-bold text-white uppercase tracking-wider">Remote Creation Wizard</h3>
          <div class="text-[11px] text-slate-400">Guided cloud remote configuration and sync profile bridging</div>
        </div>
      </div>
    </template>

    <!-- Stepper Indicator -->
    <div class="grid grid-cols-3 gap-2 border-b border-carbon-border/80 pb-3 shrink-0 text-xs font-mono">
      <button
        type="button"
        @click="step = 1"
        class="flex items-center gap-2 px-3 py-1.5 rounded-lg border transition-all cursor-pointer text-left"
        :class="step === 1 ? 'bg-electric-blue/20 border-electric-blue text-electric-blue font-bold' : (step > 1 ? 'bg-carbon-surface border-carbon-border text-emerald-400' : 'bg-carbon-canvas border-carbon-border text-slate-500')"
      >
        <span class="w-5 h-5 rounded-full flex items-center justify-center text-[10px] font-bold" :class="step === 1 ? 'bg-electric-blue text-white' : (step > 1 ? 'bg-emerald-500 text-black' : 'bg-carbon-elevated text-slate-400')">
          {{ step > 1 ? '✓' : '1' }}
        </span>
        <span class="truncate">Select Provider</span>
      </button>

      <button
        type="button"
        @click="selectedProvider && (step = 2)"
        :disabled="!selectedProvider"
        class="flex items-center gap-2 px-3 py-1.5 rounded-lg border transition-all text-left"
        :class="step === 2 ? 'bg-electric-blue/20 border-electric-blue text-electric-blue font-bold cursor-pointer' : (step > 2 ? 'bg-carbon-surface border-carbon-border text-emerald-400 cursor-pointer' : (selectedProvider ? 'bg-carbon-canvas border-carbon-border text-slate-400 cursor-pointer' : 'bg-carbon-canvas border-carbon-border text-slate-600 cursor-not-allowed'))"
      >
        <span class="w-5 h-5 rounded-full flex items-center justify-center text-[10px] font-bold" :class="step === 2 ? 'bg-electric-blue text-white' : (step > 2 ? 'bg-emerald-500 text-black' : 'bg-carbon-elevated text-slate-400')">
          {{ step > 2 ? '✓' : '2' }}
        </span>
        <span class="truncate">Configure & Bridge</span>
      </button>

      <button
        type="button"
        @click="canProceedToStep3 && (step = 3)"
        :disabled="!canProceedToStep3"
        class="flex items-center gap-2 px-3 py-1.5 rounded-lg border transition-all text-left"
        :class="step === 3 ? 'bg-electric-blue/20 border-electric-blue text-electric-blue font-bold cursor-pointer' : (canProceedToStep3 ? 'bg-carbon-canvas border-carbon-border text-slate-400 cursor-pointer' : 'bg-carbon-canvas border-carbon-border text-slate-600 cursor-not-allowed')"
      >
        <span class="w-5 h-5 rounded-full flex items-center justify-center text-[10px] font-bold" :class="step === 3 ? 'bg-electric-blue text-white' : 'bg-carbon-elevated text-slate-400'">
          3
        </span>
        <span class="truncate">Review & Deploy</span>
      </button>
    </div>

    <!-- Stepper Panes -->
    <WizardStepProviderSelect
      v-if="step === 1"
      :providers="remotesStore.providers"
      :loading="remotesStore.providersLoading"
      :selected="selectedProvider"
      @select="selectProvider"
    />

    <WizardStepConfigure
      v-else-if="step === 2"
      :provider="selectedProvider"
      :form="form"
      :is-headless="remotesStore.isHeadless"
      @change-provider="step = 1"
    />

    <WizardStepReview
      v-else-if="step === 3"
      :provider="selectedProvider"
      :form="form"
      :error-msg="errorMsg"
    />
    <div
      v-if="step === 3 && infoMsg"
      class="p-3.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-200 text-xs space-y-3"
    >
      <div class="flex items-start gap-2.5">
        <i class="pi pi-info-circle text-amber-400 text-base shrink-0 mt-0.5"></i>
        <div class="space-y-1">
          <span class="font-bold text-white block">Additional Configuration Step Required</span>
          <p class="leading-relaxed">{{ infoMsg }}</p>
        </div>
      </div>

      <div v-if="pendingConfigRemote && pendingConfigState" class="pt-2 border-t border-amber-500/20">
        <ConfigStepPrompt
          :remote-name="pendingConfigRemote"
          :config-state="pendingConfigState"
          :config-option="pendingConfigOption"
          :step-number="pendingConfigStepCount"
          :loading="submittingPendingConfig"
          :error-msg="pendingConfigError"
          show-finish-later
          @submit="handleContinuePendingConfig"
          @cancel="remotesStore.closeWizard()"
        />
      </div>

      <div v-else-if="pendingConfigRemote" class="pt-2 border-t border-amber-500/20">
        <HeadlessTokenPrompt
          ref="tokenPromptRef"
          :remote-name="pendingConfigRemote"
          :authorize-command="pendingAuthorizeCommand"
          :loading="submittingPendingToken"
          :error-msg="pendingTokenError"
          show-finish-later
          @submit="handleSubmitPendingToken"
          @cancel="remotesStore.closeWizard()"
        />
      </div>
    </div>

    <!-- Footer Controls -->
    <div class="flex items-center justify-between pt-3 pb-3 px-5 border-t border-carbon-border shrink-0 sticky -bottom-5 -mx-5 -mb-5 bg-carbon-surface/95 backdrop-blur-md z-10 shadow-lg">
      <button
        type="button"
        @click="step > 1 ? step-- : remotesStore.closeWizard()"
        class="px-3.5 py-1.5 rounded-lg bg-carbon-elevated hover:bg-slate-700 text-slate-300 text-xs font-mono border border-carbon-border cursor-pointer transition-colors"
      >
        {{ step > 1 ? '← Back' : 'Cancel' }}
      </button>

      <div class="flex items-center gap-2">
        <button
          v-if="step < 3"
          type="button"
          @click="step === 1 ? (selectedProvider && (step = 2)) : (canProceedToStep3 && (step = 3))"
          :disabled="step === 1 ? !selectedProvider : !canProceedToStep3"
          class="px-4 py-1.5 rounded-lg bg-electric-blue hover:bg-sky-400 text-black font-bold text-xs font-mono cursor-pointer transition-colors disabled:opacity-40"
        >
          Next Step →
        </button>
        <button
          v-else
          type="button"
          @click="handleDeploy()"
          :disabled="submitting"
          class="px-4 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-black font-bold text-xs font-mono cursor-pointer transition-colors disabled:opacity-40 flex items-center gap-1.5"
        >
          <i class="pi" :class="submitting ? 'pi-spin pi-spinner' : 'pi-check'"></i>
          <span>Deploy Remote</span>
        </button>
      </div>
    </div>
  </Dialog>
</template>

<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue'
import Dialog from 'primevue/dialog'
import { useRemotesStore } from '../stores/remotes'
import { useProfilesStore } from '../stores/profiles'
import type { ProviderCatalogItem, CreateRemotePayload, WizardConfigForm } from '../types'
import {
  isOAuthProvider,
  isVirtualProvider,
  isBisyncIncompatible,
  isBucketBasedProvider,
} from '../types'
import WizardStepProviderSelect from './wizard/WizardStepProviderSelect.vue'
import WizardStepConfigure from './wizard/WizardStepConfigure.vue'
import WizardStepReview from './wizard/WizardStepReview.vue'
import ConfigStepPrompt from './wizard/ConfigStepPrompt.vue'
import HeadlessTokenPrompt from './wizard/HeadlessTokenPrompt.vue'
import { usePendingConfigFlow } from '../composables/usePendingConfigFlow'

const remotesStore = useRemotesStore()
const profilesStore = useProfilesStore()

const step = ref<number>(1)
const selectedProvider = ref<ProviderCatalogItem | null>(null)
const errorMsg = ref<string | null>(null)
const infoMsg = ref<string | null>(null)
const submitting = ref<boolean>(false)
const pendingTokenError = ref<string | null>(null)
const submittingPendingToken = ref<boolean>(false)
const tokenPromptRef = ref<{ clearToken: () => void } | null>(null)

const pendingConfigFlow = usePendingConfigFlow({
  continueConfig: (remote, state, result) =>
    remotesStore.continueRemoteConfig(remote, state, result),
  getFallbackError: () => remotesStore.reconnectModal.configError,
  onNextStep: (res) => {
    infoMsg.value =
      res.msg || `Additional configuration step required (${res.config_state}).`
  },
  onComplete: () => {
    infoMsg.value = null
    remotesStore.closeWizard()
  },
})

const pendingConfigRemote = pendingConfigFlow.remote
const pendingConfigState = pendingConfigFlow.configState
const pendingConfigOption = pendingConfigFlow.configOption
const pendingConfigError = pendingConfigFlow.errorMsg
const submittingPendingConfig = pendingConfigFlow.submitting
const pendingConfigStepCount = pendingConfigFlow.stepCount

const pendingAuthorizeCommand = computed(() => {
  const raw = selectedProvider.value?.name || ''
  const safe = /^[a-zA-Z0-9_-]+$/.test(raw) ? raw : '<provider>'
  return `rclone authorize "${safe}"`
})

async function handleContinuePendingConfig(result: string) {
  await pendingConfigFlow.submitStep(result)
}

async function handleSubmitPendingToken(token: string) {
  if (!pendingConfigRemote.value || !token.trim()) return
  submittingPendingToken.value = true
  pendingTokenError.value = null
  try {
    const ok = await remotesStore.submitRemoteToken(pendingConfigRemote.value, token)
    if (ok) {
      tokenPromptRef.value?.clearToken()
      if (remotesStore.reconnectModal.configState) {
        pendingConfigFlow.start(
          pendingConfigRemote.value,
          remotesStore.reconnectModal.configState,
          remotesStore.reconnectModal.configOption
        )
        infoMsg.value =
          remotesStore.reconnectModal.msg ||
          `Additional configuration step required (${pendingConfigState.value}).`
        return
      }
      pendingConfigFlow.reset()
      infoMsg.value = null
      remotesStore.closeWizard()
    } else {
      pendingTokenError.value =
        remotesStore.reconnectModal.tokenError || 'Failed to save OAuth token.'
    }
  } catch (e: any) {
    pendingTokenError.value = e?.message || 'Failed to save OAuth token.'
  } finally {
    submittingPendingToken.value = false
  }
}

function defaultForm(): WizardConfigForm {
  return {
    remoteName: '',
    authMode: remotesStore.isHeadless ? 'token' : 'browser',
    customClientId: '',
    customClientSecret: '',
    oauthToken: '',
    providerParams: {},
    encryptRemote: false,
    cryptPassword: '',
    cryptPassword2: '',
    cryptFilenameEncryption: 'standard',
    accelerateHasher: false,
    hasherHashes: ['md5', 'sha1'],
    createProfile: true,
    localPath: '',
    remoteSubpath: '',
    schedule: 'manual',
  }
}

const form = ref<WizardConfigForm>(defaultForm())

function clearSensitiveFields() {
  form.value.cryptPassword = ''
  form.value.cryptPassword2 = ''
  form.value.customClientSecret = ''
  form.value.customClientId = ''
  form.value.oauthToken = ''
  tokenPromptRef.value?.clearToken()
  pendingTokenError.value = null
  if (form.value.providerParams) {
    for (const key of Object.keys(form.value.providerParams)) {
      form.value.providerParams[key] = ''
    }
    form.value.providerParams = {}
  }
}

onUnmounted(() => {
  pendingConfigFlow.invalidate()
  tokenPromptRef.value?.clearToken()
  clearSensitiveFields()
})

watch(
  () => remotesStore.wizardOpen,
  (isOpen) => {
    if (isOpen) {
      if (remotesStore.selectedProvider) {
        selectProvider(remotesStore.selectedProvider)
      }
    } else {
      pendingConfigFlow.reset()
      tokenPromptRef.value?.clearToken()
      clearSensitiveFields()
      step.value = 1
      selectedProvider.value = null
      errorMsg.value = null
      infoMsg.value = null
      pendingTokenError.value = null
      form.value = defaultForm()
    }
  }
)

watch(
  () => remotesStore.isHeadless,
  (headless) => {
    if (
      headless &&
      remotesStore.wizardOpen &&
      selectedProvider.value &&
      isOAuthProvider(selectedProvider.value) &&
      form.value.authMode === 'browser' &&
      !form.value.customClientId &&
      !form.value.oauthToken
    ) {
      form.value.authMode = 'token'
    }
  }
)

watch(
  () => remotesStore.selectedProvider,
  (p) => {
    if (p && remotesStore.wizardOpen) {
      selectProvider(p)
    }
  }
)

const canProceedToStep3 = computed(() => {
  if (!selectedProvider.value || !form.value.remoteName.trim()) return false
  if (form.value.encryptRemote && !form.value.cryptPassword.trim()) return false
  if (
    (form.value.encryptRemote || form.value.accelerateHasher) &&
    isBucketBasedProvider(selectedProvider.value) &&
    !form.value.remoteSubpath.trim()
  ) {
    return false
  }
  if (form.value.accelerateHasher && (!form.value.hasherHashes || form.value.hasherHashes.length === 0)) {
    return false
  }
  if (form.value.createProfile && isBisyncIncompatible(selectedProvider.value)) {
    return false
  }
  return true
})

function selectProvider(p: ProviderCatalogItem) {
  const prevDefaultName = selectedProvider.value ? `${selectedProvider.value.name}_remote` : ''
  selectedProvider.value = p
  if (!form.value.remoteName || form.value.remoteName === prevDefaultName) {
    form.value.remoteName = `${p.name}_remote`
  }
  form.value.authMode = remotesStore.isHeadless && isOAuthProvider(p) ? 'token' : 'browser'
  form.value.customClientId = ''
  form.value.customClientSecret = ''
  form.value.oauthToken = ''
  form.value.providerParams = {}
  form.value.encryptRemote = false
  form.value.cryptPassword = ''
  form.value.cryptPassword2 = ''
  form.value.cryptFilenameEncryption = 'standard'
  form.value.accelerateHasher = false
  form.value.hasherHashes = ['md5', 'sha1']
  if (isBisyncIncompatible(p)) {
    form.value.createProfile = false
  }
  step.value = 2
}

async function handleDeploy() {
  if (!selectedProvider.value || !form.value.remoteName.trim()) return
  submitting.value = true
  errorMsg.value = null
  infoMsg.value = null

  const cleanName = form.value.remoteName.trim()
  const params: Record<string, any> = {}

  let hasToken = false
  if (isOAuthProvider(selectedProvider.value)) {
    if (form.value.authMode === 'custom') {
      if (form.value.customClientId.trim()) params.client_id = form.value.customClientId.trim()
      if (form.value.customClientSecret.trim()) params.client_secret = form.value.customClientSecret.trim()
    } else if (form.value.authMode === 'token' && form.value.oauthToken.trim()) {
      params.token = form.value.oauthToken.trim()
      hasToken = true
    }
  } else {
    Object.entries(form.value.providerParams).forEach(([k, v]) => {
      if (v !== undefined && v !== '') params[k] = v
    })
  }

  const payload: CreateRemotePayload = {
    name: cleanName,
    type: selectedProvider.value.name,
    parameters: params,
    create_profile: form.value.createProfile,
    local_path: form.value.localPath.trim() || undefined,
    profile_name: `${cleanName}_sync`,
    schedule: form.value.schedule,
    remote_subpath: form.value.remoteSubpath.trim() || undefined,
    encrypt_remote: form.value.encryptRemote,
    crypt_password: form.value.encryptRemote ? form.value.cryptPassword.trim() : undefined,
    crypt_password2: form.value.encryptRemote && form.value.cryptPassword2.trim() ? form.value.cryptPassword2.trim() : undefined,
    crypt_filename_encryption: form.value.encryptRemote ? form.value.cryptFilenameEncryption : undefined,
    accelerate_hasher: form.value.accelerateHasher,
    hasher_hashes: form.value.accelerateHasher && form.value.hasherHashes.length > 0 ? form.value.hasherHashes : undefined,
  }

  try {
    const res = await remotesStore.createRemote(payload)
    clearSensitiveFields()
    await remotesStore.fetchRemotes(true)
    if (form.value.createProfile) {
      await profilesStore.fetchProfiles()
    }

    // Multi-step OAuth providers return non-empty config_state requiring follow-up.
    // Keep the wizard open and offer inline rclone authorize + token-paste completion.
    if (res && res.status === 'config_step_required') {
      pendingConfigFlow.start(cleanName, res.config_state || null, res.config_option || null)
      infoMsg.value =
        res.next_step ||
        `Additional configuration step required (${res.config_state || 'pending'}).`
      return
    }

    remotesStore.closeWizard()

    // Skip auto-reconnect when a token was already supplied during creation.
    if (isOAuthProvider(selectedProvider.value) && !hasToken) {
      await remotesStore.reconnectRemote(cleanName)
    }
  } catch (e: any) {
    errorMsg.value = e.message || 'Remote deployment failed'
  } finally {
    submitting.value = false
  }
}

defineExpose({
  form,
  step,
  selectedProvider,
  clearSensitiveFields,
  handleDeploy,
})
</script>
