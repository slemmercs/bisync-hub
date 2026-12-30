<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useProfilesStore } from '../../stores/profiles'
import { useFSMStore } from '../../stores/fsm'
import { useTelemetryStore } from '../../stores/telemetry'
import { useReviewStore } from '../../stores/review'

const profilesStore = useProfilesStore()
const fsmStore = useFSMStore()
const telemetryStore = useTelemetryStore()
const reviewStore = useReviewStore()

const safetyMenuOpen = ref(false)
const safetyMenuRef = ref<HTMLElement | null>(null)

interface SafetyAlertItem {
  key: string
  profileId?: string
  profileName: string
  isOtherProfile: boolean
  tab: 'conflicts' | 'deletions' | 'resync'
  label: string
  badgeLabel: string
  count: number
  badgeClass: string
  icon: string
  title: string
}

function resolveProfileName(profileId?: string): string {
  if (!profileId) return 'Active Profile'
  return profilesStore.profiles.find((p) => p.id === profileId)?.name || profileId
}

const safetyAlerts = computed<SafetyAlertItem[]>(() => {
  const alerts: SafetyAlertItem[] = []
  const selectedId = profilesStore.selectedProfileId || fsmStore.activeProfileId || ''

  const hasActiveReviewSession =
    reviewStore.hasActiveReview || telemetryStore.hasReview || fsmStore.pendingReview
  if (hasActiveReviewSession) {
    const profileId =
      reviewStore.session?.profile_id ||
      telemetryStore.telemetry?.review_profile_id ||
      selectedId ||
      undefined
    const pd = telemetryStore.pendingDeletions
    const isResync =
      pd?.condition === 'RESYNC_BASELINE' &&
      (pd?.profile_id || undefined) === profileId
    const count = reviewStore.pendingConflictsCount || 0
    const isOtherProfile = !!profileId && !!selectedId && profileId !== selectedId
    alerts.push({
      key: `review:${profileId || 'default'}:${isResync ? 'resync' : 'conflicts'}`,
      profileId,
      profileName: resolveProfileName(profileId),
      isOtherProfile,
      tab: isResync ? 'resync' : 'conflicts',
      label: isResync
        ? 'Resync Review'
        : count > 0
          ? `Safety Review (${count})`
          : 'Review Required',
      badgeLabel: isResync ? 'Resync Baseline' : 'Conflict Review',
      count,
      badgeClass: isResync
        ? 'bg-cyan-950 border-cyan-600 text-cyan-300 hover:bg-cyan-900'
        : 'bg-amber-950 border-amber-600 text-amber-300 hover:bg-amber-900',
      icon: isResync ? 'pi pi-shield' : 'pi pi-exclamation-triangle',
      title: isResync
        ? 'Resync baseline review barrier active'
        : 'Open Safety & Conflict Review Modal',
    })
  }

  if (telemetryStore.hasPendingDeletions) {
    const pd = telemetryStore.pendingDeletions
    const profileId = pd?.profile_id || undefined
    const isResync = pd?.condition === 'RESYNC_BASELINE'
    const count = pd?.total_count || pd?.files?.length || 0
    const isOtherProfile = !!profileId && !!selectedId && profileId !== selectedId
    const key = `deletions:${profileId || 'default'}:${isResync ? 'resync' : 'deletions'}`
    // Avoid duplicating an identical resync alert already emitted from the active review session
    const dupResync =
      isResync && alerts.some((a) => a.tab === 'resync' && a.profileId === profileId)
    if (!dupResync) {
      alerts.push({
        key,
        profileId,
        profileName: resolveProfileName(profileId),
        isOtherProfile,
        tab: isResync ? 'resync' : 'deletions',
        label: isResync ? 'Resync Review' : `Review Deletions (${count})`,
        badgeLabel: isResync ? 'Resync Baseline' : 'Mass Deletions',
        count,
        badgeClass: isResync
          ? 'bg-cyan-950 border-cyan-600 text-cyan-300 hover:bg-cyan-900'
          : 'bg-rose-950 border-rose-600 text-rose-300 hover:bg-rose-900',
        icon: 'pi pi-shield',
        title: isResync
          ? 'Resync baseline review barrier active'
          : 'Inspect and authorize pending mass deletions',
      })
    }
  }

  return alerts
})


const hasSafetyAlert = computed(() => safetyAlerts.value.length > 0)

const safetyAlertDetails = computed(() => {
  const alerts = safetyAlerts.value
  if (alerts.length === 0) {
    return {
      tab: 'conflicts' as const,
      label: 'Review Required',
      badgeClass: 'bg-amber-950 border-amber-600 text-amber-300 hover:bg-amber-900',
      icon: 'pi pi-exclamation-triangle',
      title: 'Open Safety & Conflict Review Modal',
    }
  }
  if (alerts.length === 1) {
    const a = alerts[0]
    return {
      tab: a.tab,
      label: a.isOtherProfile ? `${a.label} · ${a.profileName}` : a.label,
      badgeClass: a.badgeClass,
      icon: a.icon,
      title: a.isOtherProfile
        ? `${a.title} (profile: ${a.profileName})`
        : a.title,
    }
  }
  return {
    tab: alerts[0].tab,
    label: `Safety Reviews (${alerts.length})`,
    badgeClass: 'bg-amber-950 border-amber-600 text-amber-300 hover:bg-amber-900',
    icon: 'pi pi-exclamation-triangle',
    title: 'Multiple profiles have pending safety reviews — click to select one',
  }
})

function openSafetyAlert(alert: SafetyAlertItem) {
  safetyMenuOpen.value = false
  reviewStore.openModal(alert.profileId, alert.tab)
}

function handleOpenSafetyReview() {
  if (safetyAlerts.value.length === 1) {
    openSafetyAlert(safetyAlerts.value[0])
    return
  }
  if (safetyAlerts.value.length > 1) {
    safetyMenuOpen.value = !safetyMenuOpen.value
    return
  }
  reviewStore.openModal(undefined, 'conflicts')
}

function handleSafetyClickOutside(event: MouseEvent) {
  if (!safetyMenuOpen.value) return
  if (safetyMenuRef.value && !safetyMenuRef.value.contains(event.target as Node)) {
    safetyMenuOpen.value = false
  }
}

function handleSafetyKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && safetyMenuOpen.value) {
    safetyMenuOpen.value = false
  }
}

onMounted(() => {
  document.addEventListener('mousedown', handleSafetyClickOutside)
  document.addEventListener('keydown', handleSafetyKeydown)
})

onUnmounted(() => {
  document.removeEventListener('mousedown', handleSafetyClickOutside)
  document.removeEventListener('keydown', handleSafetyKeydown)
})
</script>

<template>
  <!-- Unified Safety & Review Alert Trigger (Direct or Multi-Profile Dropdown) -->
  <div v-if="hasSafetyAlert" ref="safetyMenuRef" class="relative">
    <button
      type="button"
      @click="handleOpenSafetyReview"
      class="flex items-center gap-1.5 px-2.5 py-1 rounded-md border text-xs font-semibold transition-colors animate-pulse cursor-pointer"
      :class="safetyAlertDetails.badgeClass"
      :title="safetyAlertDetails.title"
      :aria-haspopup="safetyAlerts.length > 1 ? 'menu' : undefined"
      :aria-expanded="safetyAlerts.length > 1 ? safetyMenuOpen : undefined"
    >
      <i :class="safetyAlertDetails.icon"></i>
      <span class="max-w-[200px] truncate">{{ safetyAlertDetails.label }}</span>
      <i
        v-if="safetyAlerts.length > 1"
        class="pi pi-chevron-down text-[10px] transition-transform duration-200"
        :class="safetyMenuOpen ? 'rotate-180' : ''"
      ></i>
    </button>

    <!-- Pending Safety CTAs Dropdown -->
    <div
      v-if="safetyMenuOpen && safetyAlerts.length > 1"
      class="absolute right-0 mt-2 w-72 bg-carbon-900 border border-carbon-700 rounded-xl shadow-2xl z-50 overflow-hidden text-xs py-1"
    >
      <div class="px-3 py-1.5 text-[10px] uppercase font-bold text-carbon-400 border-b border-carbon-800 tracking-wider flex items-center justify-between">
        <span>Pending Safety Reviews</span>
        <span class="text-carbon-500 font-mono">{{ safetyAlerts.length }}</span>
      </div>
      <button
        v-for="alert in safetyAlerts"
        :key="alert.key"
        type="button"
        @click="openSafetyAlert(alert)"
        class="w-full px-3 py-2 text-left hover:bg-carbon-800 text-carbon-100 flex items-center justify-between gap-2 cursor-pointer transition-colors"
      >
        <div class="flex items-start gap-2 min-w-0">
          <i
            :class="[
              alert.icon,
              'text-xs mt-0.5 shrink-0',
              alert.tab === 'resync'
                ? 'text-cyan-400'
                : alert.tab === 'deletions'
                  ? 'text-rose-400'
                  : 'text-amber-400',
            ]"
          ></i>
          <div class="min-w-0">
            <div class="font-semibold text-carbon-100 truncate">
              {{ alert.profileName }}
            </div>
            <div class="text-[10px] text-carbon-400 flex items-center gap-1.5">
              <span>{{ alert.badgeLabel }}</span>
              <span v-if="alert.isOtherProfile" class="px-1 py-0.2 rounded bg-carbon-800 border border-carbon-700 text-carbon-300 font-mono">
                other profile
              </span>
            </div>
          </div>
        </div>
        <span
          v-if="alert.count > 0"
          class="px-1.5 py-0.5 rounded bg-carbon-950 border border-carbon-700 text-[10px] font-mono text-carbon-300 shrink-0"
        >
          {{ alert.count }}
        </span>
      </button>
    </div>
  </div>
</template>
