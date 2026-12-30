import { defineStore, storeToRefs } from 'pinia'
import { ref } from 'vue'
import { api } from '../api/client'
import { useRemoteAuthStore } from './remoteAuth'
import { useRemoteWrappersStore } from './remoteWrappers'
import type {
  RemotesResponse,
  AuthStatusResponse,
  RemoteAuthInfo,
  AuthHealthSummary,
  ValidateResponse,
  DiagnosticsResponse,
} from '../types/models'
import type { CreateRemoteResult } from '../types/models.gen'
import type {
  HasherWrapRequest,
  HasherCommandResponse,
  CryptWrapRequest,
  CryptWrapResponse,
  ProviderCatalogItem,
  ProviderCatalogResponse,
  CreateRemotePayload,
} from '../types'

export const useRemotesStore = defineStore('remotes', () => {
  const authStore = useRemoteAuthStore()
  const wrappersStore = useRemoteWrappersStore()

  const { reconnecting, reconnectModal, migrationModal, auditModal } = storeToRefs(authStore)
  const { hasherModal, cryptModal } = storeToRefs(wrappersStore)

  const remotes = ref<Array<Record<string, any>>>([])
  const summary = ref<Record<string, any>>({})
  const count = ref<number>(0)
  const authSummary = ref<AuthHealthSummary | null>(null)
  const loading = ref<boolean>(false)
  const error = ref<string | null>(null)

  // Per-remote action states
  const validating = ref<Record<string, boolean>>({})
  const validated = ref<Record<string, boolean>>({})

  // Runtime environment capability (populated via GET /api/diagnostics)
  const isHeadless = ref<boolean>(false)
  let headlessFetched = false

  async function fetchHeadlessStatus(force = false): Promise<boolean> {
    if (headlessFetched && !force) return isHeadless.value
    try {
      const diag = await api.get<DiagnosticsResponse>('/api/diagnostics')
      isHeadless.value = Boolean(diag?.system_info?.is_headless)
      headlessFetched = true
    } catch {
      // Keep default false on transient diagnostic errors
    }
    return isHeadless.value
  }

  // Timers for feedback cleanup (FINDING-FE-14)
  const validationTimers = new Map<string, ReturnType<typeof setTimeout>>()

  function clearValidationTimers() {
    validationTimers.forEach((timer) => clearTimeout(timer))
    validationTimers.clear()
    authStore.clearMigrationTimer()
  }

  // Remote creation wizard state
  const wizardOpen = ref<boolean>(false)
  const providers = ref<ProviderCatalogItem[]>([])
  const providersLoading = ref<boolean>(false)
  const selectedProvider = ref<ProviderCatalogItem | null>(null)

  async function fetchRemotes(refresh: boolean = false) {
    loading.value = true
    error.value = null
    try {
      const remotesUrl = refresh ? '/api/remotes?refresh=true' : '/api/remotes'
      const authUrl = refresh ? '/api/remotes/auth?refresh=true' : '/api/remotes/auth'

      const [remotesRes, authRes] = await Promise.allSettled([
        api.get<RemotesResponse>(remotesUrl),
        api.get<AuthStatusResponse>(authUrl),
      ])

      let rawRemotes: Array<Record<string, any>> = []
      if (remotesRes.status === 'fulfilled') {
        rawRemotes = remotesRes.value.remotes || []
        summary.value = remotesRes.value.summary || {}
        count.value = remotesRes.value.count || rawRemotes.length
      }

      const authMap: Record<string, RemoteAuthInfo> = {}
      if (authRes.status === 'fulfilled' && authRes.value.remotes) {
        authSummary.value = authRes.value.summary || null
        for (const a of authRes.value.remotes) {
          authMap[a.name] = a
        }
      }

      remotes.value = rawRemotes.map((r) => ({
        ...r,
        auth: authMap[r.name] || r.auth || null,
      }))
    } catch (e: any) {
      error.value = e.message || 'Error fetching remotes'
    } finally {
      loading.value = false
    }
  }

  async function checkAuth(remoteName?: string) {
    loading.value = true
    try {
      const url = remoteName
        ? `/api/remotes/auth/check?remote=${encodeURIComponent(remoteName)}`
        : '/api/remotes/auth/check'
      const res = await api.post<AuthStatusResponse>(url)
      await fetchRemotes(false)
      return res
    } finally {
      loading.value = false
    }
  }

  async function validateRemote(name: string): Promise<ValidateResponse | null> {
    if (!name || validating.value[name]) return null

    validating.value = { ...validating.value, [name]: true }
    validated.value = { ...validated.value, [name]: false }
    const startTime = Date.now()

    try {
      const res = await api.post<ValidateResponse>(`/api/remotes/${encodeURIComponent(name)}/validate`)

      const elapsed = Date.now() - startTime
      if (elapsed < 600) {
        await new Promise((resolve) => setTimeout(resolve, 600 - elapsed))
      }

      if (res && res.valid) {
        validated.value = { ...validated.value, [name]: true }
        const prevTimer = validationTimers.get(name)
        if (prevTimer) clearTimeout(prevTimer)

        const timer = setTimeout(() => {
          validated.value = { ...validated.value, [name]: false }
          validationTimers.delete(name)
        }, 4000)
        validationTimers.set(name, timer)
      }

      await fetchRemotes(false)
      return res
    } catch (err: any) {
      return {
        status: 'error',
        remote: name,
        valid: false,
        error: err.message || 'Validation request failed',
      }
    } finally {
      validating.value = { ...validating.value, [name]: false }
    }
  }

  // Delegated OAuth & Audit Actions
  const refreshRemotesSilent = () => fetchRemotes(false)
  const reconnectRemote = (name: string) => authStore.reconnectRemote(name, refreshRemotesSilent)
  const submitRemoteToken = (name: string, token: string) =>
    authStore.submitRemoteToken(name, token, refreshRemotesSilent)
  const continueRemoteConfig = (name: string, state: string, result: string) =>
    authStore.continueRemoteConfig(name, state, result, refreshRemotesSilent)
  const cancelReconnect = (name: string) => authStore.cancelReconnect(name, refreshRemotesSilent)
  const stopOAuth = () => authStore.stopOAuth()
  const openMigrationWizard = (remote: any) => authStore.openMigrationWizard(remote)
  const closeMigrationWizard = () => authStore.closeMigrationWizard()
  const saveMigrationCredentials = () => authStore.saveMigrationCredentials(refreshRemotesSilent)
  const viewAuthAudit = () => authStore.viewAuthAudit()

  // Provider Catalog & Remote Creation Wizard
  async function fetchProviders(force = false) {
    if (providers.value.length > 0 && !force) return
    providersLoading.value = true
    try {
      const data = await api.get<ProviderCatalogResponse>('/api/remotes/providers')
      providers.value = (data.providers || []) as ProviderCatalogItem[]
    } catch (e: any) {
      console.error('Failed to load provider catalog:', e)
    } finally {
      providersLoading.value = false
    }
  }

  function openWizard(defaultProvider?: string) {
    wizardOpen.value = true
    void fetchHeadlessStatus()
    fetchProviders().then(() => {
      if (defaultProvider && providers.value.length > 0) {
        const found = providers.value.find((p) => p.name === defaultProvider || p.prefix === defaultProvider)
        if (found) selectedProvider.value = found
      }
    })
  }

  function closeWizard() {
    wizardOpen.value = false
    selectedProvider.value = null
  }

  async function createRemote(payload: CreateRemotePayload): Promise<CreateRemoteResult> {
    loading.value = true
    try {
      const res = await api.post<CreateRemoteResult>('/api/remotes/create', payload)
      await fetchRemotes(true)
      return res
    } finally {
      loading.value = false
    }
  }

  async function deleteRemote(name: string, force: boolean = false) {
    loading.value = true
    try {
      const query = force ? '?force=true' : ''
      const res = await api.delete<{ status?: string; success?: boolean; confirmation_required?: boolean; ticket_id?: string; token?: string }>(`/api/remotes/${name}${query}`)
      const confirmationToken = res?.ticket_id || res?.token
      if (res && (res.confirmation_required || res.status === 'confirmation_required') && confirmationToken) {
        const sep = force ? '&' : '?'
        await api.delete(`/api/remotes/${name}${query}${sep}confirmation_token=${encodeURIComponent(confirmationToken)}`)
      }
      await fetchRemotes(true)
    } finally {
      loading.value = false
    }
  }

  // Delegated Wrapper Overlay Actions
  const openHasherManager = (remoteName: string = '', mode: 'manager' | 'wrap' = 'manager') =>
    wrappersStore.openHasherManager(remoteName, mode)
  const closeHasherManager = () => wrappersStore.closeHasherManager()
  const openCryptWrap = (remoteName: string = '') => wrappersStore.openCryptWrap(remoteName)
  const closeCryptWrap = () => wrappersStore.closeCryptWrap()

  async function wrapHasher(req: HasherWrapRequest) {
    loading.value = true
    try {
      const res = await wrappersStore.wrapHasher(req)
      await fetchRemotes(true)
      return res
    } finally {
      loading.value = false
    }
  }

  function executeHasherCommand(
    remote: string,
    command: string,
    args: string[] = []
  ): Promise<HasherCommandResponse> {
    return wrappersStore.executeHasherCommand(remote, command, args)
  }

  async function wrapCrypt(req: CryptWrapRequest): Promise<CryptWrapResponse> {
    loading.value = true
    try {
      const res = await wrappersStore.wrapCrypt(req)
      await fetchRemotes(true)
      return res
    } finally {
      loading.value = false
    }
  }

  return {
    remotes,
    summary,
    count,
    authSummary,
    loading,
    error,
    reconnecting,
    validating,
    validated,
    reconnectModal,
    migrationModal,
    auditModal,
    hasherModal,
    cryptModal,
    wizardOpen,
    providers,
    providersLoading,
    selectedProvider,
    openHasherManager,
    closeHasherManager,
    openCryptWrap,
    closeCryptWrap,
    fetchProviders,
    openWizard,
    closeWizard,
    fetchRemotes,
    checkAuth,
    validateRemote,
    clearValidationTimers,
    isHeadless,
    fetchHeadlessStatus,
    reconnectRemote,
    submitRemoteToken,
    continueRemoteConfig,
    cancelReconnect,
    stopOAuth,
    openMigrationWizard,
    closeMigrationWizard,
    saveMigrationCredentials,
    viewAuthAudit,
    createRemote,
    deleteRemote,
    wrapHasher,
    executeHasherCommand,
    wrapCrypt,
  }
})
