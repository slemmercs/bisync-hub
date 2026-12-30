import type { DedupeScanCache } from '../types/dedupe'

const MAX_CACHED_OUTPUT_CHARS = 200000

export function getDedupeCacheKey(rem: string, p: string): string {
  const cleanRemote = (rem || '').replace(/:+$/, '').trim()
  const cleanPath = (p || '').replace(/^\/+|\/+$/g, '')
  return `rclone_dedupe_cache_${cleanRemote}_${cleanPath}`
}

export function getDedupeCache(rem: string, p: string): DedupeScanCache | null {
  if (typeof window === 'undefined' || !window.sessionStorage) return null
  const key = getDedupeCacheKey(rem, p)
  try {
    const raw = window.sessionStorage.getItem(key)
    if (raw) return JSON.parse(raw) as DedupeScanCache
  } catch (_) {}
  return null
}

export function setDedupeCache(rem: string, p: string, data: DedupeScanCache): void {
  if (typeof window === 'undefined' || !window.sessionStorage) return
  const key = getDedupeCacheKey(rem, p)
  try {
    let cachedData = data
    if (data.rawOutput && data.rawOutput.length > MAX_CACHED_OUTPUT_CHARS) {
      cachedData = {
        ...data,
        rawOutput: data.rawOutput.substring(0, MAX_CACHED_OUTPUT_CHARS) + '\n... [truncated cache]',
      }
    }
    window.sessionStorage.setItem(key, JSON.stringify(cachedData))
  } catch (_) {}
}

export function removeDedupeCache(rem: string, p: string): void {
  if (typeof window === 'undefined' || !window.sessionStorage) return
  const key = getDedupeCacheKey(rem, p)
  try {
    window.sessionStorage.removeItem(key)
  } catch (_) {}
}
