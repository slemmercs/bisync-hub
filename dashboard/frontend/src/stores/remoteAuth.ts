import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '../api/client'
import type {
  ActionResponse,
  OAuthAuditEvent,
  AuditEventsResponse,
  ReconnectResponse,
} from '../types/models'
import type { ConfigOption } from '../types/models.gen'

export const useRemoteAuthStore = defineStore('remoteAuth', () => {
  const reconnecting = ref<Record<string, boolean>>({})

  // Reconnect Modal State
  const reconnectModal = ref({
    show: false,
    remote: '',
    loading: false,
    authUrl: null as string | null,
    headlessRequired: false,
    authorizeCommand: null as string | null,
    tokenInput: '',
    submittingToken: false,
    tokenError: null as string | null,
    configState: null as string | null,
    configOption: null as ConfigOption | null,
    submittingConfig: false,
    configError: null as string | null,
    msg: null as string | null,
    error: null as string | null,
  })

  // Migration / OAuth App Config Modal State
  const migrationModal = ref({
    show: false,
    remote: '',
    type: '',
    typeLabel: '',
    clientId: '',
    clientSecret: '',
    showSecret: false,
    loading: false,
    error: null as string | null,
    success: null as string | null,
  })

  // Auth Audit Modal State
  const auditModal = ref({
    show: false,
    loading: false,
    events: [] as OAuthAuditEvent[],
  })

  let migrationTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectSeq = 0

  function clearMigrationTimer() {
    if (migrationTimer) {
      clearTimeout(migrationTimer)
      migrationTimer = null
    }
  }

  async function viewAuthAudit() {
    auditModal.value = { show: true, loading: true, events: [] }
    try {
      const data = await api.get<AuditEventsResponse>('/api/remotes/auth/audit?limit=50')
      auditModal.value.events = data.events || []
    } catch (err) {
      console.error('Failed to fetch auth audit:', err)
    } finally {
      auditModal.value.loading = false
    }
  }

  async function reconnectRemote(name: string, onRefresh: () => Promise<void>) {
    const seq = ++reconnectSeq
    reconnecting.value = { ...reconnecting.value, [name]: true }
    reconnectModal.value = {
      show: true,
      remote: name,
      loading: true,
      authUrl: null,
      headlessRequired: false,
      authorizeCommand: null,
      tokenInput: '',
      submittingToken: false,
      tokenError: null,
      configState: null,
      configOption: null,
      submittingConfig: false,
      configError: null,
      msg: 'Initiating OAuth reconnect flow...',
      error: null,
    }

    try {
      // Allow up to 185s for interactive desktop browser authorization before timing out.
      const data = await api.post<ReconnectResponse>(
        `/api/remotes/${encodeURIComponent(name)}/reconnect`,
        undefined,
        { timeoutMs: 185000 }
      )
      if (seq !== reconnectSeq) return
      if (data && data.status === 'success') {
        reconnectModal.value.msg = data.msg || `Re-authenticated "${name}" successfully.`
        reconnectModal.value.authUrl = data.auth_url || null
        await onRefresh()
        if (seq !== reconnectSeq) return
        if (auditModal.value.show) await viewAuthAudit()
      } else if (data && data.status === 'headless_required') {
        reconnectModal.value.headlessRequired = true
        reconnectModal.value.authorizeCommand = data.authorize_command || null
        reconnectModal.value.msg =
          data.msg ||
          'Headless/Docker environment detected. Run the command below on a machine with a browser and paste the JSON token.'
        reconnectModal.value.error = null
      } else {
        reconnectModal.value.error = data?.error || data?.msg || 'Re-authentication failed.'
        reconnectModal.value.authUrl = data?.auth_url || null
      }
    } catch (err: any) {
      if (seq !== reconnectSeq) return
      reconnectModal.value.error = 'Network error: ' + (err.message || 'Unknown error')
    } finally {
      reconnecting.value = { ...reconnecting.value, [name]: false }
      if (seq === reconnectSeq) {
        reconnectModal.value.loading = false
      }
    }
  }

  async function submitRemoteToken(
    name: string,
    token: string,
    onRefresh: () => Promise<void>
  ): Promise<boolean> {
    const trimmed = token.trim()
    if (!trimmed) {
      reconnectModal.value.tokenError = 'Please paste the complete JSON token output from rclone authorize.'
      return false
    }
    reconnectModal.value.submittingToken = true
    reconnectModal.value.tokenError = null
    try {
      const data = await api.post<ReconnectResponse>(
        `/api/remotes/${encodeURIComponent(name)}/token`,
        { token: trimmed }
      )
      if (data && (data.status === 'success' || data.status === 'config_step_required')) {
        reconnectModal.value.tokenInput = ''
        reconnectModal.value.headlessRequired = false
        reconnectModal.value.authorizeCommand = null
        reconnectModal.value.error = null
        reconnectModal.value.configError = null
        reconnectModal.value.configState = data.status === 'config_step_required' ? data.config_state || null : null
        reconnectModal.value.configOption = data.status === 'config_step_required' ? data.config_option || null : null
        reconnectModal.value.msg = data.msg || `OAuth token updated for "${name}".`
        await onRefresh()
        if (auditModal.value.show) await viewAuthAudit()
        return true
      }
      reconnectModal.value.tokenError = data?.error || 'Failed to save OAuth token.'
      return false
    } catch (err: any) {
      reconnectModal.value.tokenError = err?.data?.error || err?.message || 'Failed to save OAuth token.'
      return false
    } finally {
      reconnectModal.value.submittingToken = false
    }
  }

  async function continueRemoteConfig(
    name: string,
    state: string,
    result: string,
    onRefresh: () => Promise<void>
  ): Promise<ReconnectResponse | null> {
    const seq = ++reconnectSeq
    reconnectModal.value.submittingConfig = true
    reconnectModal.value.configError = null
    try {
      const data = await api.post<ReconnectResponse>(
        `/api/remotes/${encodeURIComponent(name)}/config/continue`,
        { state, result }
      )
      if (seq !== reconnectSeq) return null
      if (data && data.status === 'config_step_required') {
        reconnectModal.value.configState = data.config_state || null
        reconnectModal.value.configOption = data.config_option || null
        reconnectModal.value.msg = data.msg || `Additional configuration step required (${data.config_state || 'pending'}).`
        await onRefresh()
        if (seq !== reconnectSeq) return null
        if (auditModal.value.show) await viewAuthAudit()
        return data
      }
      if (data && data.status === 'success') {
        reconnectModal.value.configState = null
        reconnectModal.value.configOption = null
        reconnectModal.value.configError = null
        reconnectModal.value.error = null
        reconnectModal.value.msg = data.msg || `Configuration completed for "${name}".`
        await onRefresh()
        if (seq !== reconnectSeq) return null
        if (auditModal.value.show) await viewAuthAudit()
        return data
      }
      reconnectModal.value.configError = data?.error || 'Failed to continue configuration.'
      return null
    } catch (err: any) {
      if (seq !== reconnectSeq) return null
      reconnectModal.value.configError =
        err?.data?.error || err?.message || 'Failed to continue configuration.'
      return null
    } finally {
      if (seq === reconnectSeq) {
        reconnectModal.value.submittingConfig = false
      }
    }
  }

  async function cancelReconnect(name: string, onRefresh: () => Promise<void>) {
    try {
      await api.post<ActionResponse>(`/api/remotes/${encodeURIComponent(name)}/reconnect/cancel`)
    } catch (e) {
      console.error(e)
    } finally {
      reconnecting.value = { ...reconnecting.value, [name]: false }
      if (reconnectModal.value.remote === name) {
        reconnectModal.value.show = false
        reconnectModal.value.loading = false
      }
      await onRefresh()
      if (auditModal.value.show) await viewAuthAudit()
    }
  }

  async function stopOAuth() {
    try {
      await api.post<ActionResponse>('/api/remotes/auth/oauth-stop')
      if (reconnectModal.value.show) {
        reconnectModal.value.loading = false
        reconnectModal.value.error = 'Process stopped by user.'
      }
    } catch (err: any) {
      console.error('Error stopping OAuth:', err)
    }
  }

  function openMigrationWizard(remote: any) {
    migrationModal.value = {
      show: true,
      remote: remote.name,
      type: remote.type || '',
      typeLabel: remote.type_label || remote.name,
      clientId: remote.auth?.client_id || '',
      clientSecret: '',
      showSecret: false,
      loading: false,
      error: null,
      success: null,
    }
  }

  function closeMigrationWizard() {
    clearMigrationTimer()
    migrationModal.value.show = false
    migrationModal.value.error = null
    migrationModal.value.success = null
  }

  async function saveMigrationCredentials(onRefresh: () => Promise<void>): Promise<boolean> {
    if (!migrationModal.value.clientId || !migrationModal.value.clientId.trim()) {
      migrationModal.value.error = 'Client ID is required.'
      return false
    }

    migrationModal.value.loading = true
    migrationModal.value.error = null
    migrationModal.value.success = null

    try {
      const data = await api.post<{ status: string; error?: string }>(
        `/api/remotes/${encodeURIComponent(migrationModal.value.remote)}/credentials`,
        {
          client_id: migrationModal.value.clientId.trim(),
          client_secret: migrationModal.value.clientSecret ? migrationModal.value.clientSecret.trim() : '',
        }
      )

      if (data && data.status === 'success') {
        migrationModal.value.success = 'OAuth credentials successfully saved!'
        await onRefresh()
        clearMigrationTimer()
        migrationTimer = setTimeout(() => {
          closeMigrationWizard()
          migrationTimer = null
        }, 1200)
        return true
      } else {
        migrationModal.value.error = data?.error || 'Failed to update OAuth credentials.'
        return false
      }
    } catch (err: any) {
      migrationModal.value.error = 'Network error: ' + (err.message || 'Unknown error')
      return false
    } finally {
      migrationModal.value.loading = false
    }
  }

  return {
    reconnecting,
    reconnectModal,
    migrationModal,
    auditModal,
    clearMigrationTimer,
    reconnectRemote,
    submitRemoteToken,
    continueRemoteConfig,
    cancelReconnect,
    stopOAuth,
    openMigrationWizard,
    closeMigrationWizard,
    saveMigrationCredentials,
    viewAuthAudit,
  }
})
