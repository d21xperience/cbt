// src/utils/adminCache.js
import { LocalStorage } from 'quasar'

const PREFIX = 'cbt_cache_'
const DEFAULT_TTL_MS = 5 * 60 * 1000 // 5 Menit

export function getCache(key, maxAgeMs = DEFAULT_TTL_MS) {
  try {
    const raw = LocalStorage.getItem(`${PREFIX}${key}`)
    if (!raw || !raw.data) return null

    // Jika TTL diset 0, abaikan pengecekan umur (selalu anggap valid)
    if (maxAgeMs > 0) {
      const age = Date.now() - (raw.timestamp || 0)
      if (age > maxAgeMs) {
        return null // Cache kadaluarsa
      }
    }
    return raw.data
  } catch (e) {
    console.warn('[Cache] Read error:', e)
    return null
  }
}

export function setCache(key, data) {
  try {
    LocalStorage.set(`${PREFIX}${key}`, {
      data,
      timestamp: Date.now()
    })
  } catch (e) {
    console.warn('[Cache] Write error:', e)
  }
}

export function removeCache(key) {
  LocalStorage.remove(`${PREFIX}${key}`)
}

export function clearAllCache() {
  if (typeof window !== 'undefined' && window.localStorage) {
    const keysToRemove = []
    for (let i = 0; i < window.localStorage.length; i++) {
      const key = window.localStorage.key(i)
      if (key && key.startsWith(PREFIX)) {
        keysToRemove.push(key)
      }
    }
    keysToRemove.forEach(k => window.localStorage.removeItem(k))
  }
}
