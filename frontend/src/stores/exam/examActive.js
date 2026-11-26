// src/stores/exam/examActive.js
// PHASE 3: rewrite — fix binding, add batching, server timer, retry, offline queue
import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { Notify } from 'quasar'
import { ActiveExamService } from '@/services/exam/ActiveExamService'
import { useAuthStore } from '@/stores/auth'
import { getQuestions, saveQuestions } from '@/utils/db'
import { initProctoring, cleanupProctoring, setLockOverlayActive } from '@/utils/proctoring'

const STORAGE_KEY = 'cbt_draft_answers'
const FLUSH_INTERVAL_MS = 15000 // 15 detik
const FLUSH_BATCH_THRESHOLD = 5 // atau saat 5 jawaban numpuk
const MAX_RETRY = 3
const RETRY_BACKOFF_MS = [1000, 2000, 4000]

export const useExamActiveStore = defineStore('examActive', () => {
  // ============ STATE ============
  const activeQuestions = ref([])
  const activeIndex = ref(0)
  const answers = ref(JSON.parse(localStorage.getItem(STORAGE_KEY)) || {})
  const secondsLeft = ref(0)
  const currentExamName = ref('')
  const fullscreenEnabled = ref(false)
  const isSubmitting = ref(false)
  const isFinished = ref(false)
  const serverStatus = ref(null) // NOT_STARTED | ACTIVE | EXPIRED | SUBMITTED

  // Proctoring
  // Proctoring
  const proctoringActive = ref(false)
  const totalWarnings = ref(0) // counter per lock cycle (0–3)
  const lockLevel = ref(0) // 0 = unlocked, 1 = L1 (proctor/admin), 2 = L2 (admin only)
  const lockCount = ref(0) // total berapa kali sudah lock sesi ini
  const violationLog = ref([]) // log pelanggaran
  const isLocked = computed(() => lockLevel.value > 0)
  // Alias untuk kompatibilitas layout lama
  const timeLeft = computed(() => secondsLeft.value)

  // Timer display helpers
  const timerHours = computed(() => Math.floor(secondsLeft.value / 3600))
  const timerMinutes = computed(() => Math.floor((secondsLeft.value % 3600) / 60))
  const timerSeconds = computed(() => secondsLeft.value % 60)
  // Autosave internal
  const pendingQueue = ref([]) // queue jawaban belum terkirim
  const inFlight = ref(false)
  const clientSeq = ref(0)

  let timerId = null
  let flushId = null
  let heartbeatId = null
  let lockPollingId = null

  // ============ GETTERS ============
  const currentQuestion = computed(() => activeQuestions.value[activeIndex.value] || null)
  const totalQuestions = computed(() => activeQuestions.value.length)
  const currentIndex = computed(() => activeIndex.value)
  const answeredCount = computed(() => Object.keys(answers.value).length)
  const progressPercentage = computed(() =>
    totalQuestions.value === 0 ? 0 : (answeredCount.value / totalQuestions.value) * 100,
  )
  const warnings = computed(() => totalWarnings.value)
  const questions = computed(() => activeQuestions.value)

  // ============ HELPERS ============
  const persistLocal = () => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(answers.value))
  }

  const enqueue = (questionId, answerText) => {
    clientSeq.value += 1
    pendingQueue.value.push({
      question_id: questionId,
      answer: answerText,
      client_seq: clientSeq.value,
    })
    if (pendingQueue.value.length >= FLUSH_BATCH_THRESHOLD) {
      flushPending()
    }
  }

  // ============ AUTOSAVE (BATCHING + RETRY) ============
  const flushPending = async (attempt = 0) => {
    if (inFlight.value) return
    if (pendingQueue.value.length === 0) return

    inFlight.value = true
    const snapshot = [...pendingQueue.value]
    const idempotencyKey = `${Date.now()}-${clientSeq.value}`

    try {
      await ActiveExamService.saveAnswersBatch(snapshot, idempotencyKey)
      // Sukses → hapus dari queue berdasarkan client_seq
      const sentSeqs = new Set(snapshot.map((x) => x.client_seq))
      pendingQueue.value = pendingQueue.value.filter((x) => !sentSeqs.has(x.client_seq))
    } catch (err) {
      const status = err.response?.status
      // 403 = timer expired → jangan retry
      if (status === 403) {
        serverStatus.value = 'EXPIRED'
        Notify.create({
          type: 'negative',
          message: 'Waktu ujian habis. Jawaban tidak dapat dikirim.',
        })
        return
      }
      // Retry dengan exponential backoff
      if (attempt < MAX_RETRY) {
        const delay = RETRY_BACKOFF_MS[attempt] || 4000
        setTimeout(() => flushPending(attempt + 1), delay)
      } else {
        Notify.create({
          type: 'warning',
          message: 'Koneksi tidak stabil. Jawaban disimpan lokal, akan dicoba lagi.',
        })
      }
    } finally {
      inFlight.value = false
    }
  }

  const startFlushLoop = () => {
    if (flushId) clearInterval(flushId)
    flushId = setInterval(() => flushPending(), FLUSH_INTERVAL_MS)
  }

  // ============ TIMER (SERVER AUTHORITATIVE) ============
  const syncTimer = async () => {
    try {
      const { data } = await ActiveExamService.getTimer()
      serverStatus.value = data.status
      secondsLeft.value = data.remaining_seconds || 0
      return data
    } catch (err) {
      if (err.response?.status === 403) {
        serverStatus.value = err.response.data?.status || 'EXPIRED'
        secondsLeft.value = err.response.data?.remaining_seconds || 0
      }
      return null
    }
  }

  const startCountdown = () => {
    if (timerId) clearInterval(timerId)
    timerId = setInterval(() => {
      if (secondsLeft.value > 0) secondsLeft.value -= 1
      if (secondsLeft.value <= 0) {
        submitExam(true)
      }
    }, 1000)
  }

  // ============ HEARTBEAT ============
  const startHeartbeat = () => {
    if (heartbeatId) clearInterval(heartbeatId)
    heartbeatId = setInterval(async () => {
      try {
        await ActiveExamService.heartbeat()
      } catch (e) {
        if (e.response?.status === 403) handleBanned()
      }
    }, 60000) // 60s (dari sebelumnya 10s)
  }

  // ============ ACTIONS ============
  const startExam = async () => {
    // 1. Cek timer dulu
    const t = await syncTimer()
    if (t?.status === 'NOT_STARTED') {
      throw new Error('Ujian belum dimulai.')
    }
    if (t?.status === 'EXPIRED') {
      throw new Error('Waktu ujian sudah habis.')
    }

    // 2. Fetch soal (Prioritas Lokal / IndexedDB untuk Offline Mode)
    const authStore = useAuthStore()
    const examId = authStore.examId
    
    let localData = null
    if (examId) {
      localData = await getQuestions(examId)
    }

    if (localData && localData.questions) {
      // Gunakan data lokal
      activeQuestions.value = localData.questions
      currentExamName.value = localData.exam_title || 'CBT Engine'
      secondsLeft.value = t?.remaining_seconds || 3600
    } else {
      // Fallback ke API jika data lokal tidak ditemukan
      const { data } = await ActiveExamService.startExam()
      activeQuestions.value = data.questions || []
      currentExamName.value = data.exam_title || 'CBT Engine'
      secondsLeft.value = t?.remaining_seconds || data.remaining_seconds || 3600
      
      // Simpan ke IndexedDB agar bisa offline selanjutnya
      if (examId) {
        await saveQuestions(examId, {
          questions: activeQuestions.value,
          exam_title: currentExamName.value
        })
      }
    }

    startCountdown()
    startFlushLoop()
    startHeartbeat()
    activateProctoring()
  }

  const saveAnswer = (questionId, answerText) => {
    answers.value[questionId] = answerText
    persistLocal()
    enqueue(questionId, answerText)
  }

  const activateProctoring = () => {
    if (proctoringActive.value) return
    proctoringActive.value = true
    initProctoring((eventType, reason) => registerViolation(eventType, reason))
  }

  const registerViolation = async (type, reason) => {
    // Log lokal
    violationLog.value.push({
      type,
      reason,
      at: new Date().toISOString(),
    })

    try {
      const { data } = await ActiveExamService.sendTelemetry(type, reason)

      // Update dari server (server = source of truth untuk counter)
      if (typeof data.warnings === 'number') totalWarnings.value = data.warnings

      if (data.action === 'LOCK') {
        lockCount.value += 1
        lockLevel.value = data.lockLevel || Math.min(lockCount.value, 2)
        setLockOverlayActive(true)
        startLockPolling()
        Notify.create({
          type: 'negative',
          icon: 'lock',
          message: `UJIAN TERKUNCI. ${reason}`,
          position: 'top',
          timeout: 6000,
        })
      } else if (data.action === 'FORCE_SUBMIT') {
        await submitExam(true)
      } else if (data.action === 'WARN') {
        Notify.create({
          type: 'warning',
          icon: 'warning',
          message: `Pelanggaran ${totalWarnings.value}/3: ${reason || type}`,
          position: 'top',
          timeout: 4000,
        })
      }
    } catch (err) {
      // fail-safe: increment lokal kalau server error
      totalWarnings.value += 1
      void err
    }
  }

  // ── Lock polling: cek apakah proctor/admin sudah unlock
  const checkLockStatus = async () => {
    try {
      const { data } = await ActiveExamService.getLockStatus()
      if (!data.locked && isLocked.value) {
        // Server sudah unlock
        lockLevel.value = 0
        totalWarnings.value = data.warnings ?? 1
        setLockOverlayActive(false)
        stopLockPolling()
        Notify.create({
          type: 'positive',
          icon: 'lock_open',
          message: 'Ujian telah dibuka kembali. Lanjutkan mengerjakan.',
          position: 'top',
          timeout: 5000,
        })
      }
    } catch (err) {
      void err
    }
  }

  const startLockPolling = () => {
    if (lockPollingId) return
    lockPollingId = setInterval(checkLockStatus, 5000)
  }

  const stopLockPolling = () => {
    if (lockPollingId) clearInterval(lockPollingId)
    lockPollingId = null
  }

  const handleBanned = () => {
    stopAllLoops()
    cleanupProctoring()
    Notify.create({ type: 'negative', message: 'Anda dikeluarkan dari ujian.' })
    setTimeout(() => (window.location.href = '/auth/participant'), 3000)
  }

  const stopAllLoops = () => {
    if (timerId) clearInterval(timerId)
    if (flushId) clearInterval(flushId)
    if (heartbeatId) clearInterval(heartbeatId)
    stopLockPolling()
    timerId = flushId = heartbeatId = null
  }

  const submitExam = async () => {
    if (isSubmitting.value || isFinished.value) return
    isSubmitting.value = true
    await flushPending()
    try {
      await ActiveExamService.submitExam()
      isFinished.value = true
      stopAllLoops()
      cleanupProctoring()
      localStorage.removeItem(STORAGE_KEY)
    } catch (err) {
      if (err.response?.status === 403) {
        isFinished.value = true
        stopAllLoops()
        cleanupProctoring()
      } else {
        Notify.create({ type: 'negative', message: 'Gagal submit. Coba lagi.' })
        throw err // ← PENTING: re-throw agar handleSubmit catch bisa handle
      }
    } finally {
      isSubmitting.value = false
    }
  }

  const reset = () => {
    stopAllLoops()
    activeQuestions.value = []
    activeIndex.value = 0
    answers.value = {}
    secondsLeft.value = 0
    pendingQueue.value = []
    isFinished.value = false
    isSubmitting.value = false
    totalWarnings.value = 0
    lockLevel.value = 0
    lockCount.value = 0
    violationLog.value = []
    setLockOverlayActive(false)
    localStorage.removeItem(STORAGE_KEY)
  }
  const enableFullscreen = async () => {
    try {
      if (document.documentElement.requestFullscreen) {
        await document.documentElement.requestFullscreen()
        fullscreenEnabled.value = true
      }
    } catch (e) {
      console.warn('Fullscreen failed:', e)
    }
  }

  const disableFullscreen = async () => {
    try {
      if (document.fullscreenElement && document.exitFullscreen) {
        await document.exitFullscreen()
        fullscreenEnabled.value = false
      }
    } catch (e) {
      console.warn('Exit fullscreen failed:', e)
    }
  }
  // ============ RETURN ============
  return {
    // state
    activeQuestions,
    activeIndex,
    answers,
    secondsLeft,
    isSubmitting,
    isFinished,
    serverStatus,
    proctoringActive,
    totalWarnings,
    lockLevel,
    lockCount,
    violationLog,
    // getters
    currentQuestion,
    currentIndex,
    totalQuestions,
    answeredCount,
    progressPercentage,
    warnings,
    questions,
    isLocked,
    // actions
    startExam,
    saveAnswer,
    submitExam,
    syncTimer,
    reset,
    flushPending,
    enableFullscreen,
    disableFullscreen,
    registerViolation,
    checkLockStatus,
    timerHours,
    timerMinutes,
    timerSeconds,
    timeLeft,
    currentExamName,
    fullscreenEnabled,
  }
})

export const useExamStore = useExamActiveStore
