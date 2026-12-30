import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ExplorerTable from './ExplorerTable.vue'
import type { BrowseItem } from '../../types/models'

const sampleItems: BrowseItem[] = [
  { Name: 'docs', Path: 'docs', IsDir: true, Size: 0, ModTime: '2026-12-01T10:00:00Z' },
  { Name: 'notes.txt', Path: 'notes.txt', IsDir: false, Size: 128, ModTime: '2026-12-01T10:05:00Z' },
  { Name: 'RCLONE_TEST', Path: 'RCLONE_TEST', IsDir: false, Size: 16, ModTime: '2026-12-01T10:00:00Z' },
]

describe('ExplorerTable.vue - Row Height Alignment', () => {
  let pinia: ReturnType<typeof createPinia>

  beforeEach(() => {
    pinia = createPinia()
    setActivePinia(pinia)
  })

  function mountTable(isLocal: boolean) {
    return mount(ExplorerTable, {
      global: { plugins: [pinia] },
      props: {
        items: sampleItems,
        loading: false,
        selectedItem: null,
        isLocal,
        remote: isLocal ? 'local' : 'gdrive',
        currentPath: '',
        pane: isLocal ? 'left' : 'right',
      },
    })
  }

  it('reserves identical w-5 h-5 trailing slots on local and remote rows', () => {
    const localRows = mountTable(true).findAll('[data-filename]')
    const remoteRows = mountTable(false).findAll('[data-filename]')

    expect(localRows).toHaveLength(sampleItems.length)
    expect(remoteRows).toHaveLength(sampleItems.length)

    for (let i = 0; i < sampleItems.length; i++) {
      expect(localRows[i].find('.w-5.h-5').exists()).toBe(true)
      expect(remoteRows[i].find('.w-5.h-5').exists()).toBe(true)
    }

    // Remote file row renders the external-link button inside the fixed w-5 h-5 slot
    const remoteFileBtn = remoteRows[1].find('button[title="Open on remote in new tab"]')
    expect(remoteFileBtn.exists()).toBe(true)
    expect(remoteFileBtn.classes()).toContain('w-5')
    expect(remoteFileBtn.classes()).toContain('h-5')
    expect(remoteFileBtn.attributes('draggable')).toBe('false')
  })

  it('reserves w-3.5 h-3.5 placeholder slot on directories and canary rows', () => {
    const rows = mountTable(false).findAll('[data-filename]')
    // Directory row (docs) and canary row (RCLONE_TEST) omit checkbox and keep fixed placeholder
    expect(rows[0].find('span.w-3\\.5.h-3\\.5').exists()).toBe(true)
    expect(rows[2].find('span.w-3\\.5.h-3\\.5').exists()).toBe(true)
  })
})
