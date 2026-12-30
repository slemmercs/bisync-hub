<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ConfigOption } from '../../types/models.gen'

const props = defineProps<{
  remoteName: string
  configState: string
  configOption: ConfigOption | null
  stepNumber?: number
  loading?: boolean
  errorMsg?: string | null
  showFinishLater?: boolean
}>()

const emit = defineEmits<{
  (e: 'submit', result: string): void
  (e: 'cancel'): void
}>()

const STATE_LABELS: Record<string, string> = {
  choose_type: 'Choose Connection Type',
  choose_type_done: 'Choose Connection Type',
  choose_region: 'Choose Cloud Region',
  region: 'Choose Cloud Region',
  choose_drive: 'Select Drive',
  drive_ok: 'Confirm Drive Selection',
  choose_service: 'Choose Service',
  team_drive: 'Select Shared Drive',
  oauth_confirm: 'Confirm Authorization',
  oauth_done: 'Finish Authorization',
  url: 'Enter Endpoint URL',
  token: 'Authentication Token',
}

const friendlyStepTitle = computed(() => {
  const key = (props.configState || '').trim().toLowerCase()
  if (STATE_LABELS[key]) return STATE_LABELS[key]
  const cleaned = key.replace(/[_-]+/g, ' ').trim()
  if (!cleaned) return 'Configuration Step'
  return cleaned.replace(/\b\w/g, (c) => c.toUpperCase())
})

const selectedValue = ref('')
const useCustomInput = ref(false)

const hasExamples = computed(
  () => Boolean(props.configOption?.examples && props.configOption.examples.length > 0)
)
const useRadioCards = computed(
  () => hasExamples.value && (props.configOption?.examples?.length || 0) <= 8 && !useCustomInput.value
)
const isBoolOption = computed(
  () => !hasExamples.value && (props.configOption?.type || '').toLowerCase() === 'bool'
)
const allowCustomValue = computed(
  () => hasExamples.value && props.configOption?.exclusive !== true
)

function resetDefault() {
  useCustomInput.value = false
  if (props.configOption?.default !== undefined && props.configOption?.default !== '') {
    selectedValue.value = props.configOption.default
  } else if (props.configOption?.examples && props.configOption.examples.length > 0) {
    selectedValue.value = props.configOption.examples[0].value
  } else {
    selectedValue.value = ''
  }
}

watch(
  () => [props.configState, props.configOption],
  () => resetDefault(),
  { immediate: true }
)

const isSubmitDisabled = computed(
  () => Boolean(props.loading) || (Boolean(props.configOption?.required) && !selectedValue.value.trim())
)

function handleSubmit() {
  if (isSubmitDisabled.value) return
  emit('submit', selectedValue.value)
}

function toggleCustomInput() {
  useCustomInput.value = !useCustomInput.value
  if (!useCustomInput.value && props.configOption?.examples?.length) {
    const match = props.configOption.examples.find((ex) => ex.value === selectedValue.value)
    if (!match) {
      selectedValue.value = props.configOption.examples[0].value
    }
  }
}
</script>

<template>
  <div class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <span
          v-if="stepNumber && stepNumber > 0"
          class="px-1.5 py-0.5 rounded bg-amber-500/20 border border-amber-500/40 text-amber-200 text-[10px] font-bold font-mono uppercase tracking-wide"
        >
          Step {{ stepNumber }}
        </span>
        <span class="text-xs font-bold text-white">{{ friendlyStepTitle }}</span>
      </div>
      <div class="flex items-center gap-1.5 font-mono text-[10px]">
        <span
          v-if="configOption?.required"
          class="px-1.5 py-0.5 rounded bg-rose-500/20 border border-rose-500/40 text-rose-200 uppercase"
        >
          Required
        </span>
        <span
          v-if="configOption?.default && !configOption?.is_password"
          class="px-1.5 py-0.5 rounded bg-slate-700/60 border border-carbon-border text-slate-300"
        >
          Default: {{ configOption.default }}
        </span>
        <span
          class="px-1.5 py-0.5 rounded bg-carbon-canvas border border-carbon-border text-slate-400"
          :title="configOption?.name || configState"
        >
          {{ configState }}
        </span>
      </div>
    </div>

    <div
      v-if="configOption?.help"
      data-testid="config-option-help"
      class="text-[11px] leading-relaxed text-slate-200/95 bg-carbon-canvas/70 border border-carbon-border/80 rounded-lg px-3 py-2 whitespace-pre-line font-sans"
    >
      {{ configOption.help }}
    </div>

    <div v-if="useRadioCards && configOption?.examples" class="space-y-1.5">
      <div class="flex items-center justify-between gap-2">
        <label class="text-[11px] text-slate-300 font-semibold font-mono block">
          Choose an option for <strong class="text-white">{{ remoteName }}</strong>
        </label>
        <button
          v-if="allowCustomValue"
          type="button"
          @click="toggleCustomInput"
          class="text-[10px] font-mono text-electric-blue hover:underline cursor-pointer"
        >
          Enter custom value
        </button>
      </div>
      <div class="space-y-1.5" role="radiogroup" :aria-label="friendlyStepTitle">
        <label
          v-for="(ex, idx) in configOption.examples"
          :key="`${idx}:${ex.value}`"
          class="flex items-start gap-2.5 p-2.5 rounded-lg border cursor-pointer transition-colors"
          :class="
            selectedValue === ex.value
              ? 'bg-emerald-500/10 border-emerald-400/70 text-white'
              : 'bg-carbon-canvas border-carbon-border text-slate-300 hover:border-slate-500'
          "
        >
          <input
            type="radio"
            :name="`cfg-${configState}`"
            :value="ex.value"
            v-model="selectedValue"
            class="mt-0.5 accent-emerald-400 cursor-pointer shrink-0"
          />
          <div class="min-w-0 flex-1 space-y-0.5">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="text-[11px] font-semibold leading-snug">{{ ex.help || ex.value }}</span>
              <span
                v-if="configOption.default && ex.value === configOption.default"
                class="px-1.5 py-0.5 rounded bg-emerald-500/20 border border-emerald-500/40 text-emerald-200 text-[9px] font-mono uppercase"
              >
                Default
              </span>
            </div>
            <div v-if="ex.help" class="text-[10px] font-mono text-slate-400 break-all">{{ ex.value }}</div>
          </div>
        </label>
      </div>
    </div>

    <div v-else-if="hasExamples && !useCustomInput && configOption?.examples" class="space-y-1.5">
      <div class="flex items-center justify-between gap-2">
        <label class="text-[11px] text-slate-200 font-semibold font-mono block">
          Select an option for <strong>{{ remoteName }}</strong>
        </label>
        <button
          v-if="allowCustomValue"
          type="button"
          @click="toggleCustomInput"
          class="text-[10px] font-mono text-electric-blue hover:underline cursor-pointer"
        >
          Enter custom value
        </button>
      </div>
      <select
        v-model="selectedValue"
        class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-100 focus:outline-none focus:border-electric-blue font-mono"
      >
        <option v-for="(ex, idx) in configOption.examples" :key="`${idx}:${ex.value}`" :value="ex.value">
          {{ ex.help ? `${ex.help} (${ex.value})` : ex.value }}
        </option>
      </select>
    </div>

    <div v-else-if="isBoolOption" class="space-y-1.5">
      <label class="text-[11px] text-slate-300 font-semibold font-mono block">
        Confirm for <strong class="text-white">{{ remoteName }}</strong>
      </label>
      <div class="flex items-center gap-2">
        <button
          type="button"
          @click="selectedValue = 'true'"
          class="px-3 py-1.5 rounded-lg border text-[11px] font-mono cursor-pointer transition-colors"
          :class="
            selectedValue === 'true'
              ? 'bg-emerald-500/20 border-emerald-400 text-emerald-200 font-bold'
              : 'bg-carbon-canvas border-carbon-border text-slate-300 hover:border-slate-500'
          "
        >
          Yes (true)
        </button>
        <button
          type="button"
          @click="selectedValue = 'false'"
          class="px-3 py-1.5 rounded-lg border text-[11px] font-mono cursor-pointer transition-colors"
          :class="
            selectedValue === 'false'
              ? 'bg-rose-500/20 border-rose-400 text-rose-200 font-bold'
              : 'bg-carbon-canvas border-carbon-border text-slate-300 hover:border-slate-500'
          "
        >
          No (false)
        </button>
      </div>
    </div>

    <div v-else class="space-y-1.5">
      <div class="flex items-center justify-between gap-2">
        <label class="text-[11px] text-slate-200 font-semibold font-mono block">
          Value for <strong>{{ configOption?.name || configState }}</strong>
        </label>
        <button
          v-if="hasExamples && useCustomInput"
          type="button"
          @click="toggleCustomInput"
          class="text-[10px] font-mono text-electric-blue hover:underline cursor-pointer"
        >
          Back to choices
        </button>
      </div>
      <input
        v-model="selectedValue"
        :type="configOption?.is_password ? 'password' : 'text'"
        :placeholder="
          configOption?.is_password
            ? 'Enter secret value'
            : configOption?.default || 'Enter value (or leave blank for default)'
        "
        autocomplete="off"
        class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-100 focus:outline-none focus:border-electric-blue font-mono"
      />
    </div>

    <div v-if="errorMsg" class="text-[11px] text-rose-300 font-mono">
      {{ errorMsg }}
    </div>

    <div class="flex items-center justify-end gap-2 pt-1">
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
        :disabled="isSubmitDisabled"
        @click="handleSubmit"
        class="px-3.5 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-black font-bold text-[11px] font-mono cursor-pointer disabled:opacity-40 flex items-center gap-1.5"
      >
        <i class="pi" :class="loading ? 'pi-spin pi-spinner' : 'pi-arrow-right'"></i>
        <span>Continue</span>
      </button>
    </div>
  </div>
</template>
