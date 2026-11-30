import { ref, computed, onMounted, watch } from 'vue'
import { useQuasar, LocalStorage } from 'quasar'
import { ParticipantService } from '@/services/admin/ParticipantService'
import { useAcademicStore } from '@/stores/academic'
import { getCache, setCache } from '@/utils/adminCache'
import { ClassService } from '@/services/admin/ClassService' // Tambahkan ClassService

export function useParticipants() {
  const $q = useQuasar()
  const academicStore = useAcademicStore()

  const getCacheKey = () =>
    `admin_participants_${academicStore.exam_mode || 'UAS'}_${academicStore.active_period_id || 'default'}`

  const participants = ref([])
  const classes = ref([]) // Untuk dropdown dialog manual
  const loading = ref(false)
  const isGenerating = ref(false)
  const isUpdating = ref(false)
  const errorState = ref(null)
  const isFetching = ref(false)

  const filterSource = ref(null)
  const filterSearch = ref('')

  const filteredParticipants = computed(() => {
    const list = Array.isArray(participants.value) ? participants.value : []
    const q = String(filterSearch.value || '').trim().toLowerCase()
    return list.filter((p) => {
      if (filterSource.value && p.source !== filterSource.value) return false
      if (!q) return true
      return String(p.nama || '').toLowerCase().includes(q) ||
             String(p.nisn || '').toLowerCase().includes(q) ||
             String(p.nis || '').toLowerCase().includes(q)
    })
  })

  const fetchParticipants = async (forceRefresh = false) => {
    if (isFetching.value) return
    isFetching.value = true

    const cacheKey = getCacheKey()
    if (!forceRefresh) {
      const cached = getCache(cacheKey)
      if (cached && Array.isArray(cached) && cached.length > 0) {
        participants.value = cached
        loading.value = false
        const raw = LocalStorage.getItem(`cbt_cache_${cacheKey}`)
        if (raw && Date.now() - raw.timestamp < 5 * 60 * 1000) {
          isFetching.value = false
          return
        }
      } else {
        loading.value = true
      }
    } else {
      loading.value = true
    }

    try {
      const res = await ParticipantService.getParticipants()
      const data = res?.data?.data
      if (!Array.isArray(data)) {
        errorState.value = 'contract_mismatch'
        if (participants.value.length === 0) participants.value = []
        return
      }
      participants.value = data
      setCache(cacheKey, data)
      errorState.value = null
    } catch (err) {
      const status = err?.response?.status
      if (status === 404) errorState.value = 'endpoint_not_ready'
      else if (!err.response) errorState.value = 'network_error'
      else errorState.value = 'server_error'
      if (participants.value.length === 0) participants.value = []
      console.warn('[useParticipants] fetch failed:', err?.message)
    } finally {
      loading.value = false
      isFetching.value = false
    }
  }

  const loadClasses = async () => {
    try {
      const res = await ClassService.list({ academic_period_id: academicStore.active_period_id })
      classes.value = Array.isArray(res?.data?.data) ? res.data.data : []
    } catch (err) {
      console.warn('[useParticipants] loadClasses failed:', err?.message)
    }
  }

  const resetPassword = async (row) => {
    if (!row?.id) return null
    try {
      const res = await ParticipantService.resetPassword(row.id)
      const newPwd = res?.data?.data?.exam_password
      const idx = participants.value.findIndex((p) => p.id === row.id)
      if (idx !== -1 && newPwd) {
        participants.value[idx] = { ...participants.value[idx], exam_password: newPwd }
        setCache(getCacheKey(), participants.value)
      }
      return newPwd
    } catch (err) {
      $q.notify({ type: 'negative', message: err?.response?.data?.message || 'Gagal reset password.' })
      return null
    }
  }

  const generateAllPasswords = async () => {
    isGenerating.value = true
    try {
      const res = await ParticipantService.generatePasswords()
      const count = res?.data?.generated_count || 0
      $q.notify({ type: 'positive', message: `${count} password berhasil di-generate.` })
      await fetchParticipants(true)
    } catch (err) {
      $q.notify({ type: 'negative', message: err?.response?.data?.message || 'Gagal generate password.' })
    } finally {
      isGenerating.value = false
    }
  }

  const bulkUpdatePassword = async (payload) => {
    isUpdating.value = true
    try {
      const res = await ParticipantService.bulkUpdatePassword(payload)
      const count = res?.data?.updated_count || 0
      $q.notify({ type: 'positive', message: `${count} password berhasil diperbarui.` })
      await fetchParticipants(true)
      return true
    } catch (err) {
      $q.notify({ type: 'negative', message: err?.response?.data?.message || 'Gagal update password.' })
      return false
    } finally {
      isUpdating.value = false
    }
  }

  // 🛑 REAKTIVITAS: Fetch ulang saat Exam Mode atau Academic Period berubah
  watch(
    () => [academicStore.exam_mode, academicStore.active_period_id],
    () => {
      fetchParticipants(true)
      loadClasses()
    }
  )

  onMounted(() => {
    fetchParticipants()
    loadClasses()
  })

  return {
    participants, classes, loading, isGenerating, isUpdating, errorState, filterSearch, filteredParticipants,
    fetchParticipants, resetPassword, generateAllPasswords, bulkUpdatePassword,
  }
}
