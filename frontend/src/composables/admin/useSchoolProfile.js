// src/composables/admin/useSchoolProfile.js
import { ref, computed } from 'vue'
import { useQuasar } from 'quasar'
import { SchoolProfileService } from '@/services/admin/SchoolProfileService'
import { ProgramKeahlianService } from '@/services/admin/ProgramKeahlianService'

const EMPTY_PROFILE = {
  nama_sekolah: '',
  jenjang: 'SMA',
  npsn: '',
  nss: '',
  alamat_jalan: '',
  alamat_desa: '',
  alamat_kecamatan: '',
  alamat_kabupaten: '',
  alamat_provinsi: '',
  alamat_kode_pos: '',
  telp: '',
  email: '',
  website: '',
  kepala_sekolah_nama: '',
  kepala_sekolah_nip: '',
  logo_url: '',
  kode_sekolah: '',
  program_duration_years: 3,
  jurusan: [],
}

export function useSchoolProfile() {
  const $q = useQuasar()

  // ── State
  const loading = ref(false)
  const saving = ref(false)
  const isEditing = ref(false)
  const errorState = ref(null)
  const profile = ref({ ...EMPTY_PROFILE })
  const form = ref({ ...EMPTY_PROFILE })
  const originalSnapshot = ref(null)

  // ✅ State untuk opsi jurusan
  const availableJurusanOptions = ref([])

  // ── Computed
  const isDirty = computed(() => {
    if (!originalSnapshot.value) return false
    return JSON.stringify(form.value) !== originalSnapshot.value
  })

  const canSubmit = computed(() => {
    if (!isDirty.value) return false
    return true
  })

  const jenjangLabel = computed(() => {
    const map = {
      SMP: 'SMP (Sekolah Menengah Pertama)',
      MTs: 'MTs (Madrasah Tsanawiyah)',
      SMA: 'SMA (Sekolah Menengah Atas)',
      MA: 'MA (Madrasah Aliyah)',
      SMK: 'SMK (Sekolah Menengah Kejuruan)',
      MAK: 'MAK (Madrasah Aliyah Kejuruan)',
    }
    return map[profile.value.jenjang] || profile.value.jenjang || '-'
  })

  // ── Fetch Jurusan dari Platform
  const fetchJurusanOptions = async () => {
    try {
      const res = await ProgramKeahlianService.getProgramKeahlian()
      const data = res?.data?.data || res?.data || []
      // Format untuk q-select: { label, value, bidang }
      availableJurusanOptions.value = data.map((p) => ({
        label: p.nama,
        value: p.id,
        bidang: p.bidang_nama,
      }))
    } catch (err) {
      console.warn('[useSchoolProfile] Gagal mengambil data jurusan:', err)
      availableJurusanOptions.value = []
    }
  }

  // ── Fetch Profile
  const loadProfile = async () => {
    loading.value = true
    await fetchJurusanOptions() // ✅ Panggil data jurusan terlebih dahulu
    try {
      const res = await SchoolProfileService.getProfile()
      const data = res?.data?.data ?? res?.data
      if (!data || typeof data !== 'object' || Array.isArray(data)) {
        errorState.value = 'contract_mismatch'
        return
      }
      profile.value = { ...EMPTY_PROFILE, ...data }
      form.value = { ...profile.value }
      originalSnapshot.value = JSON.stringify(form.value)
      errorState.value = null
    } catch (err) {
      const status = err?.response?.status
      if (status === 404) errorState.value = 'endpoint_not_ready'
      else if (!err.response) errorState.value = 'network_error'
      else errorState.value = 'server_error'
      console.warn('[useSchoolProfile] loadProfile failed:', status, err?.message)
    } finally {
      loading.value = false
    }
  }

  // ── Edit / Cancel
  const startEditing = () => {
    form.value = { ...profile.value }
    originalSnapshot.value = JSON.stringify(profile.value)
    isEditing.value = true
  }

  const cancelEditing = () => {
    form.value = { ...profile.value }
    originalSnapshot.value = JSON.stringify(profile.value)
    isEditing.value = false
  }

  // ── Save
  const saveProfile = async () => {
    if (!canSubmit.value) return { success: false }
    saving.value = true
    try {
      const res = await SchoolProfileService.updateProfile(form.value)
      const data = res?.data?.data ?? form.value
      profile.value = { ...profile.value, ...data }
      form.value = { ...profile.value }
      originalSnapshot.value = JSON.stringify(form.value)
      isEditing.value = false
      $q.notify({
        type: 'positive',
        message: 'Profil sekolah berhasil disimpan.',
      })
      return { success: true }
    } catch (err) {
      const status = err?.response?.status
      $q.notify({
        type: 'negative',
        message:
          err?.response?.data?.message ||
          err?.response?.data?.error ||
          (status === 403
            ? 'Anda tidak memiliki izin untuk mengubah profil sekolah.'
            : 'Gagal menyimpan profil sekolah.'),
      })
      return { success: false }
    } finally {
      saving.value = false
    }
  }

  // ── Logo helpers
  const LOGO_MAX_SIZE = 1 * 1024 * 1024 // 1 MB
  const LOGO_ACCEPTED_TYPES = ['image/png', 'image/jpeg', 'image/webp']

  const setLogoFromFile = async (file) => {
    if (!file) return { success: false, error: 'no_file' }
    if (file.size > LOGO_MAX_SIZE) {
      $q.notify({
        type: 'negative',
        message: `Ukuran logo max 1 MB. File Anda ${(file.size / 1024 / 1024).toFixed(2)} MB.`,
      })
      return { success: false, error: 'size_exceeded' }
    }
    if (!LOGO_ACCEPTED_TYPES.includes(file.type)) {
      $q.notify({
        type: 'negative',
        message: 'Format harus PNG, JPEG, atau WebP.',
      })
      return { success: false, error: 'invalid_type' }
    }
    return new Promise((resolve) => {
      const reader = new FileReader()
      reader.onload = () => {
        form.value.logo_url = reader.result
        resolve({ success: true })
      }
      reader.onerror = () => {
        $q.notify({ type: 'negative', message: 'Gagal membaca file.' })
        resolve({ success: false, error: 'read_error' })
      }
      reader.readAsDataURL(file)
    })
  }

  const clearLogo = () => {
    form.value.logo_url = ''
  }

  return {
    profile,
    form,
    loading,
    saving,
    isEditing,
    errorState,
    isDirty,
    canSubmit,
    jenjangLabel,
    availableJurusanOptions, // ✅ Sekarang tersedia untuk template
    loadProfile,
    startEditing,
    cancelEditing,
    saveProfile,
    setLogoFromFile,
    clearLogo,
  }
}
