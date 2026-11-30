// src/composables/useExamDeviceGuard.js
import { ref, onMounted, onUnmounted } from 'vue'

const isDev = import.meta.env.DEV
const log = (...args) => {
  if (isDev) console.log('[DeviceGuard]', ...args)
}

export function useExamDeviceGuard(options = {}) {
  const { lockOrientation = true, keepAwake = true, onViolation } = options

  const wakeLockActive = ref(false)
  const orientationLocked = ref(false)
  let wakeLockRef = null

  // ── WAKE LOCK
  const acquireWakeLock = async () => {
    if (!keepAwake) return
    if (typeof navigator === 'undefined' || !('wakeLock' in navigator)) return
    if (wakeLockRef) return
    try {
      wakeLockRef = await navigator.wakeLock.request('screen')
      wakeLockActive.value = true
      log('wakeLock: acquired ✅')
      wakeLockRef.addEventListener('release', () => {
        wakeLockActive.value = false
        wakeLockRef = null
      })
    } catch (err) {
      log('wakeLock: request failed —', err?.message || err)
      wakeLockRef = null
    }
  }

  const releaseWakeLock = async () => {
    if (!wakeLockRef) return
    try {
      await wakeLockRef.release()
    } catch (err) {
      console.log(err)
    }
    wakeLockRef = null
    wakeLockActive.value = false
  }

  // ── ORIENTATION LOCK
  const tryLockOrientation = async () => {
    if (!lockOrientation) return
    if (typeof screen === 'undefined' || !screen.orientation?.lock) return
    try {
      await screen.orientation.lock('portrait')
      orientationLocked.value = true
    } catch (err) {
      console.log(err)
      orientationLocked.value = false
    }
  }

  const unlockOrientation = () => {
    if (typeof screen === 'undefined' || !screen.orientation?.unlock) return
    try {
      screen.orientation.unlock()
    } catch (e) {
      console.log(e)
    }
  }

  // ── HANDLERS (ANTI-CHEAT)
  const handleVisibility = () => {
    if (document.visibilityState === 'visible') {
      acquireWakeLock()
    } else {
      if (onViolation) onViolation('TAB_SWITCH', 'Siswa berpindah tab atau meninggalkan aplikasi')
    }
  }

  const handleBlur = () => {
    if (onViolation)
      onViolation('WINDOW_BLUR', 'Aplikasi kehilangan fokus (split-screen / notifikasi)')
  }

  const handleContextMenu = (e) => {
    e.preventDefault()
    if (onViolation) onViolation('CONTEXT_MENU', 'Mencoba membuka menu klik kanan')
  }

  const handleCopy = (e) => {
    e.preventDefault()
    if (onViolation) onViolation('COPY_PASTE', 'Mencoba menyalin teks soal')
  }

  const handleFullscreenChange = () => {
    if (document.fullscreenElement && !orientationLocked.value) {
      tryLockOrientation()
    }
  }

  onMounted(() => {
    document.addEventListener('visibilitychange', handleVisibility)
    window.addEventListener('blur', handleBlur)
    document.addEventListener('contextmenu', handleContextMenu)
    document.addEventListener('copy', handleCopy)
    document.addEventListener('fullscreenchange', handleFullscreenChange)
    acquireWakeLock()
    tryLockOrientation()
  })

  onUnmounted(() => {
    document.removeEventListener('visibilitychange', handleVisibility)
    window.removeEventListener('blur', handleBlur)
    document.removeEventListener('contextmenu', handleContextMenu)
    document.removeEventListener('copy', handleCopy)
    document.removeEventListener('fullscreenchange', handleFullscreenChange)
    releaseWakeLock()
    unlockOrientation()
  })

  return {
    wakeLockActive,
    orientationLocked,
    acquireWakeLock,
    releaseWakeLock,
  }
}
