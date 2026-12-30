<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ConfigOption } from '../../types/models.gen'

const props = defineProps<{
  remoteName: string
  configState: string
  configOption: ConfigOption | null
  loading?: boolean
  errorMsg?: string | null
  showFinishLater?: boolean
}>()

const emit = defineEmits<{
  (e: 'submit', result: string): void
  (e: 'cancel'): void
}>()

const selectedValue = ref('')

function resetDefault() {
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
</script>

<template>
  <div class="space-y-2.5">
    <div class="flex items-center justify-between gap-2 text-[11px] font-mono text-slate-400">
      <span>Step: <strong class="text-amber-200">{{ configState }}</strong></span>
      <span v-if="configOption?.name" class="text-slate-500">{{ configOption.name }}</span>
    </div>

    <div v-if="configOption?.examples && configOption.examples.length > 0" class="space-y-1">
      <label class="text-[11px] text-slate-200 font-semibold font-mono block">
        Select an option for <strong>{{ remoteName }}</strong>
      </label>
      <select
        v-model="selectedValue"
        class="w-full bg-carbon-canvas border border-carbon-border rounded-lg px-2.5 py-1.5 text-[11px] text-slate-100 focus:outline-none focus:border-electric-blue font-mono"
      >
        <option
          v-for="ex in configOption.examples"
          :key="ex.value"
          :value="ex.value"
        >
          {{ ex.help ? `${ex.help} (${ex.value})` : ex.value }}
        </option>
      </select>
    </div>

    <div v-else class="space-y-1">
      <label class="text-[11px] text-slate-200 font-semibold font-mono block">
        Value for <strong>{{ configOption?.name || configState }}</strong>
      </label>
      <input
        v-model="selectedValue"
        :type="configOption?.is_password ? 'password' : 'text'"
        :placeholder="configOption?.default || 'Enter value (or leave blank for default)'"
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
