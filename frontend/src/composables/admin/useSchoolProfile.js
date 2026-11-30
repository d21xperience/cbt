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
  const loading = ref(false)
  const saving = ref(false)
  const isEditing = ref(false)
  const errorState = ref(null)
  const profile = ref({ ...EMPTY_PROFILE })
  const form = ref({ ...EMPTY_PROFILE })
  const originalSnapshot = ref(null)
  const availableJurusanOptions = ref([])

  const isDirty = computed(() => {
    if (!originalSnapshot.value) return false
    return JSON.stringify(form.value) !== originalSnapshot.value
  })

  const canSubmit = computed(() => isDirty.value)

  const jenjangLabel = computed(() => {
    const map = { SMP: 'SMP', MTs: 'MTs', SMA: 'SMA', MA: 'MA', SMK: 'SMK', MAK: 'MAK' }
    return map[profile.value.jenjang] || profile.value.jenjang || '-'
  })

  const fetchJurusanOptions = async () => {
    try {
      const res = await ProgramKeahlianService.getProgramKeahlian()
      const data = res?.data?.data || res?.data || []
      availableJurusanOptions.value = data.map((p) => ({
        label: p.kode || p.nama,
        value: p.id,
        nama: p.nama,
        bidang_id: p.bidang_id,
        bidang_nama: p.bidang_nama,
      }))
    } catch (err) {
      console.warn('[useSchoolProfile] Gagal ambil jurusan:', err)
      availableJurusanOptions.value = []
    }
  }

  const loadProfile = async () => {
    loading.value = true
    await fetchJurusanOptions()
    try {
      const res = await SchoolProfileService.getProfile()
      const data = res?.data?.data ?? res?.data
      if (!data || typeof data !== 'object') {
        errorState.value = 'contract_mismatch'
        return
      }
      profile.value = { ...EMPTY_PROFILE, ...data }
      form.value = { ...profile.value }
      originalSnapshot.value = JSON.stringify(form.value)
      errorState.value = null
    } catch (err) {
      errorState.value = `server_error ${err}`
    } finally {
      loading.value = false
    }
  }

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

  const saveProfile = async () => {
    if (!canSubmit.value) return { success: false }
    saving.value = true
    try {
      // ✅ Kumpulkan data lengkap jurusan sebelum dikirim
      const jurusanLengkap = (form.value.jurusan || []).map((id) => {
        const opt = availableJurusanOptions.value.find((o) => o.value === id)
        return opt
          ? {
              id: opt.value,
              kode: opt.label,
              nama: opt.nama,
              bidang_id: opt.bidang_id,
              bidang_nama: opt.bidang_nama,
            }
          : { id }
      })

      const payload = { ...form.value, jurusan_lengkap: jurusanLengkap }
      const res = await SchoolProfileService.updateProfile(payload)
      const data = res?.data?.data ?? payload
      profile.value = { ...profile.value, ...data }
      form.value = { ...profile.value }
      originalSnapshot.value = JSON.stringify(form.value)
      isEditing.value = false
      $q.notify({ type: 'positive', message: 'Profil berhasil disimpan.' })
      return { success: true }
    } catch (err) {
      $q.notify({ type: 'negative', message: `Gagal menyimpan profil. ${err}` })
      return { success: false }
    } finally {
      saving.value = false
    }
  }

  const setLogoFromFile = async (file) => {
    if (!file) return { success: false }
    return new Promise((resolve) => {
      const reader = new FileReader()
      reader.onload = () => {
        form.value.logo_url = reader.result
        resolve({ success: true })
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
    availableJurusanOptions,
    loadProfile,
    startEditing,
    cancelEditing,
    saveProfile,
    setLogoFromFile,
    clearLogo,
  }
}
