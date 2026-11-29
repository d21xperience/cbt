import { defineStore } from 'pinia'
import { getCache, setCache } from '@/utils/adminCache'
import { LocalStorage } from 'quasar'
import { AcademicPeriodService } from '@/services/admin/AcademicPeriodService'
import { ExamModeService } from '@/services/admin/ExamModeService'

function derivePeriodId(ay, smt) {
  if (!ay || !smt) return ''
  const parts = String(ay).split('/')
  if (parts.length < 1) return ''
  const year = parts[0]
  const suffix = String(smt).toUpperCase() === 'GENAP' ? '2' : '1'
  return `${year}${suffix}`
}

const STORAGE_KEY = 'cbt_academic_context'
const EXAM_MODE_KEY = 'cbt_exam_mode'

export const useAcademicStore = defineStore('academic', {
  state: () => {
    const saved = LocalStorage.getItem(STORAGE_KEY)
    return {
      active_period_id: saved?.active_period_id || '',
      academic_year: saved?.academic_year || '',
      semester: saved?.semester || '',
      exam_mode: LocalStorage.getItem(EXAM_MODE_KEY) || '',
      periods: [],
      semesterOptions: [
        { label: 'Ganjil', value: 'GANJIL' },
        { label: 'Genap', value: 'GENAP' },
      ],
    }
  },
  getters: {
    currentPeriodLabel: (state) => `${state.academic_year} — ${state.semester}`,
    isExamModeActive: (state) => !!state.exam_mode,
    isMainExamMode: (state) => ['UTS', 'UAS'].includes(state.exam_mode),

    academicYearOptions: (state) => {
      const set = new Set()
      for (const p of state.periods || []) {
        if (p?.academic_year) set.add(String(p.academic_year))
      }
      if (state.academic_year) set.add(String(state.academic_year))
      return Array.from(set).sort()
    },

    periodsList: (state) => (Array.isArray(state.periods) ? state.periods : []),
  },
  actions: {
    setPeriod(academic_year, semester, period_id = null) {
      this.academic_year = academic_year
      this.semester = semester
      this.active_period_id = period_id || derivePeriodId(academic_year, semester)
      LocalStorage.set(STORAGE_KEY, {
        academic_year,
        semester,
        active_period_id: this.active_period_id,
      })
    },

    async fetchPeriods(forceRefresh = false) {
      const cacheKey = 'academic_periods'

      // 1. Coba baca dari cache
      if (!forceRefresh) {
        const cached = getCache(cacheKey)
        if (cached && Array.isArray(cached) && cached.length > 0) {
          this.periods = cached
          const active = this.periods.find((p) => p?.is_active === true)
          if (active) this.setPeriod(active.academic_year, active.semester, active.id)
          
          // Jika TTL belum habis, batalkan request API
          const raw = LocalStorage.getItem(`cbt_cache_${cacheKey}`)
          if (raw && (Date.now() - raw.timestamp < 5 * 60 * 1000)) {
            return { success: true, count: this.periods.length, fromCache: true }
          }
        }
      }

      // 2. Sinkronisasi ke API
      try {
        const res = await AcademicPeriodService.list()
        const data = res?.data?.data ?? res?.data
        this.periods = Array.isArray(data) ? data : []
        
        const active = this.periods.find((p) => p?.is_active === true)
        if (active) {
          this.setPeriod(active.academic_year, active.semester, active.id)
        }
        
        setCache(cacheKey, this.periods)
        return { success: true, count: this.periods.length }
      } catch (err) {
        console.warn('[AcademicStore] fetchPeriods failed:', err?.message)
        if (this.periods.length === 0) this.periods = []
        return {
          success: false,
          message: err?.response?.data?.error || 'Gagal memuat periode akademik',
        }
      }
    },

    async syncActivePeriod() {
      await this.fetchPeriods()
    },

    // ✅ PERBAIKAN: Tambahkan await dan pastikan selalu return object

    async fetchExamMode(forceRefresh = false) {
      const cacheKey = 'exam_mode'

      // 1. Coba baca dari cache
      if (!forceRefresh) {
        const cached = getCache(cacheKey)
        if (cached !== null && cached !== undefined) {
          this.exam_mode = cached
          if (cached) LocalStorage.set(EXAM_MODE_KEY, cached)
          else LocalStorage.remove(EXAM_MODE_KEY)
          
          const raw = LocalStorage.getItem(`cbt_cache_${cacheKey}`)
          if (raw && (Date.now() - raw.timestamp < 5 * 60 * 1000)) {
            return { success: true, fromCache: true }
          }
        }
      }

      // 2. Sinkronisasi ke API
      try {
        const res = await ExamModeService.getExamMode()
        const mode = res.data?.data?.mode || ''
        this.exam_mode = mode
        
        if (mode) {
          LocalStorage.set(EXAM_MODE_KEY, mode)
        } else {
          LocalStorage.remove(EXAM_MODE_KEY)
        }
        
        setCache(cacheKey, mode)
        return { success: true }
      } catch (err) {
        console.warn('[AcademicStore] fetchExamMode failed:', err?.message)
        return { success: false }
      }
    },

    async initAcademicState() {
      await this.fetchPeriods()
      await this.fetchExamMode()
    },
    async setExamMode(mode, reset = false) {
      try {
        const result = await this.resetParticipant(mode, reset)
        return result
      } catch (error) {
        console.error('[AcademicStore] Failed to toggle exam mode:', error)
        return {
          success: false,
          message: error.response?.data?.error || 'Gagal mengubah mode ujian',
        }
      }
    },

    // ✅ PERBAIKAN: Tambahkan try-catch agar error jaringan tertangkap rapi
    async resetParticipant(mode, reset = false) {
      try {
        const res = await ExamModeService.toggleExamMode(mode, this.active_period_id, reset)
        if (res.data.status === 'ok') {
          this.exam_mode = mode
          if (mode) {
            LocalStorage.set(EXAM_MODE_KEY, mode)
          } else {
            LocalStorage.remove(EXAM_MODE_KEY)
          }
          setCache('exam_mode', mode) // Update Cache
          return { success: true, message: res.data.message }
        } else {
          return { success: false, message: res.data.error || 'Gagal mereset data peserta' }
        }
      } catch (error) {
        return {
          success: false,
          message: error.response?.data?.error || 'Terjadi kesalahan jaringan saat mereset data',
        }
      }
    },

    // ✅ createExamSchedule DIHAPUS karena logika sudah ditangani backend

    setExamModeLocal(mode) {
      this.exam_mode = mode || ''
      if (mode) {
        LocalStorage.set(EXAM_MODE_KEY, mode)
      } else {
        LocalStorage.remove(EXAM_MODE_KEY)
      }
    },
  },
})
