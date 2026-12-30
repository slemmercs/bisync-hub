import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '../api/client'
import type { ActionResponse } from '../types/models'
import type {
  HasherWrapRequest,
  HasherCommandResponse,
  CryptWrapRequest,
  CryptWrapResponse,
} from '../types'

export const useRemoteWrappersStore = defineStore('remoteWrappers', () => {
  // Hasher Management / Wrap Modal State
  const hasherModal = ref({
    show: false,
    mode: 'manager' as 'manager' | 'wrap',
    remote: '',
  })

  // Crypt Encryption Wrap Modal State
  const cryptModal = ref({
    show: false,
    remote: '',
  })

  function openHasherManager(remoteName: string = '', mode: 'manager' | 'wrap' = 'manager') {
    hasherModal.value = {
      show: true,
      mode,
      remote: remoteName,
    }
  }

  function closeHasherManager() {
    hasherModal.value.show = false
  }

  function openCryptWrap(remoteName: string = '') {
    cryptModal.value = {
      show: true,
      remote: remoteName,
    }
  }

  function closeCryptWrap() {
    cryptModal.value.show = false
  }

  async function wrapHasher(req: HasherWrapRequest) {
    return await api.post<ActionResponse>('/api/remotes/hasher/wrap', req)
  }

  async function executeHasherCommand(
    remote: string,
    command: string,
    args: string[] = []
  ): Promise<HasherCommandResponse> {
    return await api.post<HasherCommandResponse>('/api/remotes/hasher/command', {
      remote,
      command,
      args,
    })
  }

  async function wrapCrypt(req: CryptWrapRequest): Promise<CryptWrapResponse> {
    return await api.post<CryptWrapResponse>('/api/remotes/crypt/wrap', req)
  }

  return {
    hasherModal,
    cryptModal,
    openHasherManager,
    closeHasherManager,
    openCryptWrap,
    closeCryptWrap,
    wrapHasher,
    executeHasherCommand,
    wrapCrypt,
  }
})
