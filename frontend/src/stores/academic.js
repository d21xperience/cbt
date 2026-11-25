import { defineStore } from 'pinia'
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

    async fetchPeriods() {
      try {
        const res = await AcademicPeriodService.list()
        const data = res?.data?.data ?? res?.data
        this.periods = Array.isArray(data) ? data : []
        const active = this.periods.find((p) => p?.is_active === true)
        if (active) {
          this.setPeriod(active.academic_year, active.semester, active.id)
        }
        return { success: true, count: this.periods.length }
      } catch (err) {
        console.warn('[AcademicStore] fetchPeriods failed:', err?.message)
        this.periods = []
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
    async setExamMode(mode) {
      try {
        const result = await this.resetParticipant(mode)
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
    async resetParticipant(mode) {
      try {
        const res = await ExamModeService.toggleExamMode(mode, this.active_period_id)
        if (res.data.status === 'ok') {
          this.exam_mode = mode
          if (mode) {
            LocalStorage.set(EXAM_MODE_KEY, mode)
          } else {
            LocalStorage.remove(EXAM_MODE_KEY)
          }
          return { success: true, message: res.data.message }
        } else {
          return { success: false, message: res.data.error || 'Gagal mereset data peserta' }
        }
      } catch (error) {
        return { 
          success: false, 
          message: error.response?.data?.error || 'Terjadi kesalahan jaringan saat mereset data' 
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
