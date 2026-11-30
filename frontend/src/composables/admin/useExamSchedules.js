import { ref, computed, onMounted, watch } from 'vue'
import { useQuasar } from 'quasar'
import { ExamScheduleService } from '@/services/admin/ExamScheduleService'
import { LessonService } from '@/services/admin/LessonService'
import { ExamTypeService } from '@/services/admin/ExamTypeService'
import { TeacherService } from '@/services/admin/TeacherService'
import { RoomService } from '@/services/admin/RoomService'
import { ClassService } from '@/services/admin/ClassService'
import { useAcademicStore } from '@/stores/academic'

export function useExamSchedules() {
  const $q = useQuasar()
  const academicStore = useAcademicStore()

  const schedulesRaw = ref([])
  const lessons = ref([])
  const examTypes = ref([])
  const teachers = ref([])
  const rooms = ref([])
  const classes = ref([])
  const loading = ref(false)

  // State untuk Filter
  const filterTingkat = ref(null)
  const filterKelas = ref(null)

  const teacherOptions = computed(() => teachers.value.map((t) => ({ label: t.nama, value: t.id })))
  const roomOptions = computed(() => rooms.value.map((r) => ({ label: r.nama, value: r.id })))

  const lessonOptions = computed(() =>
    lessons.value.map((l) => ({
      label: `${l.subject_nama} - ${l.class_nama} (Guru: ${l.teacher_nama})`,
      value: l.id,
    })),
  )

  // Dropdown Kelas bergantung pada Tingkat yang dipilih
  const classOptions = computed(() => {
    let list = classes.value
    if (filterTingkat.value) {
      list = list.filter((c) => String(c.tingkat) === String(filterTingkat.value))
    }
    return list.map((c) => ({ label: c.nama, value: c.id }))
  })

  // ── GROUPING & FILTERING TABLE ──
  const schedules = computed(() => {
    if (!schedulesRaw.value.length) return []

    // 1. Filter berdasarkan Exam Mode (UAS, SIM, UTS, dll)
    const activeType = examTypes.value.find((t) => t.kode === academicStore.exam_mode)
    let filteredRaw = schedulesRaw.value
    if (activeType) {
      filteredRaw = filteredRaw.filter((s) => s.jenis_ujian_id === activeType.id)
    }

    // 2. Filter berdasarkan Tingkat
    if (filterTingkat.value) {
      filteredRaw = filteredRaw.filter((s) => String(s.tingkat) === String(filterTingkat.value))
    }

    // 3. Filter berdasarkan Kelas (Jika kelas dipilih, filter jadwal berdasarkan tingkat dari kelas tsb)
    if (filterKelas.value) {
      const selectedClass = classes.value.find((c) => c.id === filterKelas.value)
      if (selectedClass) {
        filteredRaw = filteredRaw.filter((s) => String(s.tingkat) === String(selectedClass.tingkat))
      }
    }

    if (!filteredRaw.length) return []

    // Peta kelas per tingkat untuk cek label "Semua Kelas"
    const classesByTingkat = {}
    classes.value.forEach((c) => {
      const t = String(c.tingkat || '-')
      if (!classesByTingkat[t]) classesByTingkat[t] = new Set()
      classesByTingkat[t].add(c.id)
    })

    const groups = {}
    filteredRaw.forEach((sch) => {
      const subject_id = sch.subject_id || ''
      const subject_nama = sch.subject_nama || 'Mapel'
      const tingkat = String(sch.tingkat || '-')
      const jenis_ujian_id = sch.jenis_ujian_id || ''

      const key = `${subject_id}-${tingkat}-${jenis_ujian_id}`

      if (!groups[key]) {
        groups[key] = {
          id: key,
          subject_id: subject_id,
          subject_nama: subject_nama,
          tingkat: tingkat,
          jenis_ujian_kode: sch.jenis_ujian_kode || '-',
          jenis_ujian_id: jenis_ujian_id,
          class_ids: new Set(),
          schedules_list: [],
          tanggal: sch.tanggal,
          jam_mulai: sch.jam_mulai,
          durasi_menit: sch.durasi_menit,
          pengawas1_nama: sch.pengawas1_nama,
          pengawas2_nama: sch.pengawas2_nama,
          status: sch.status,
        }
      }

      // Karena exam_schedules hanya menyimpan tingkat, asumsikan berlaku untuk semua kelas di tingkat tersebut
      const classesInTingkat = classes.value.filter((c) => String(c.tingkat) === tingkat).map((c) => c.id)
      classesInTingkat.forEach((id) => groups[key].class_ids.add(id))

      groups[key].schedules_list.push(sch)
    })

    return Object.values(groups)
      .map((group) => {
        const totalKelasTingkat = (classesByTingkat[group.tingkat] || new Set()).size
        const kelasDipakai = group.class_ids.size
        let classLabel = '-'

        if (kelasDipakai > 0) {
          if (totalKelasTingkat > 0 && kelasDipakai === totalKelasTingkat) {
            classLabel = 'Semua Kelas'
          } else {
            const names = Array.from(group.class_ids)
              .map((id) => (classes.value.find((c) => c.id === id) || {}).nama || '-')
              .filter((n) => n !== '-')
              .sort((a, b) => a.localeCompare(b))
            classLabel = names.join(', ')
          }
        }

        return {
          ...group,
          class_nama: classLabel,
        }
      })
      .sort((a, b) => {
        // 🛑 Urutkan berdasarkan Tingkat terlebih dahulu, baru Nama Mapel
        const ta = String(a.tingkat || '')
        const tb = String(b.tingkat || '')
        if (ta !== tb) return ta.localeCompare(tb)
        return (a.subject_nama || '').localeCompare(b.subject_nama || '')
      })
  })

  const dialogOpen = ref(false)
  const isEditing = ref(false)
  const initialForm = ref({})
  const submitting = ref(false)

  const loadData = async () => {
    loading.value = true
    try {
      const [schRes, lsRes, etRes, tchRes, rmRes, clsRes] = await Promise.all([
        ExamScheduleService.list({ academic_period_id: academicStore.active_period_id }),
        LessonService.list({ academic_period_id: academicStore.active_period_id }),
        ExamTypeService.list(),
        TeacherService.list(),
        RoomService.list(),
        ClassService.list(),
      ])
      schedulesRaw.value = schRes.data?.data || []
      lessons.value = lsRes.data?.data || []
      examTypes.value = etRes.data?.data || []
      teachers.value = tchRes.data?.data || []
      rooms.value = rmRes.data?.data || []
      classes.value = clsRes.data?.data || []
    } catch (err) {
      $q.notify({ type: 'negative', message: `Gagal memuat data referensi ${err}` })
    } finally {
      loading.value = false
    }
  }

  // Watch perubahan Academic Period (Mode Ujian ditangani oleh computed filter)
  watch(
    () => [academicStore.active_period_id, academicStore.exam_mode],
    () => {
      loadData()
    },
  )

  const openCreateDialog = (row = null) => {
    if (!academicStore.exam_mode) {
      $q.notify({
        type: 'warning',
        message: 'Aktifkan Mode Ujian (UTS/UAS/SIM) di Header terlebih dahulu.',
      })
      return
    }
    isEditing.value = false
    if (row) {
      initialForm.value = { lesson_id: row.lesson_id, status: 'DRAFT', durasi_menit: 90 }
    } else {
      initialForm.value = { status: 'DRAFT', durasi_menit: 90 }
    }
    dialogOpen.value = true
  }

  const openEditDialog = (row) => {
    isEditing.value = true
    const firstSchedule =
      row.schedules_list && row.schedules_list.length > 0 ? row.schedules_list[0] : row

    const anchorLessonId = firstSchedule.lesson_id || row.lesson_id

    initialForm.value = {
      ...row,
      id: firstSchedule.id || row.id,
      lesson_id: anchorLessonId,
      tanggal: firstSchedule.tanggal || row.tanggal,
      jam_mulai: firstSchedule.jam_mulai || row.jam_mulai,
      durasi_menit: firstSchedule.durasi_menit || row.durasi_menit,
      pengawas1_id: firstSchedule.pengawas1_id || '',
      pengawas2_id: firstSchedule.pengawas2_id || '',
      ruang_id: firstSchedule.ruang_id || '',
      status: firstSchedule.status || 'DRAFT',
    }
    dialogOpen.value = true
  }

  const closeDialog = () => {
    dialogOpen.value = false
  }

  const submitForm = async (payload) => {
    submitting.value = true
    try {
      const type = examTypes.value.find((t) => t.kode === academicStore.exam_mode)
      if (!type) {
        $q.notify({
          type: 'negative',
          message: `Jenis ujian '${academicStore.exam_mode}' tidak ditemukan.`,
        })
        return { success: false }
      }

      const finalPayload = {
        ...payload,
        jenis_ujian_id: type.id,
        academic_period_id: payload.academic_period_id || academicStore.active_period_id,
      }

      if (isEditing.value) {
        await ExamScheduleService.update(finalPayload.id, finalPayload)
        $q.notify({ type: 'positive', message: 'Jadwal diperbarui.' })
      } else {
        await ExamScheduleService.create(finalPayload)
        $q.notify({ type: 'positive', message: 'Jadwal dibuat.' })
      }
      await loadData()
      closeDialog()
      return { success: true }
    } catch (err) {
      $q.notify({
        type: 'negative',
        message: err.response?.data?.error || 'Gagal menyimpan jadwal.',
      })
      return { success: false }
    } finally {
      submitting.value = false
    }
  }

  const deleteSchedule = async (row) => {
    try {
      const idsToDelete = row.schedules_list ? row.schedules_list.map((s) => s.id) : [row.id]
      for (const id of idsToDelete) {
        await ExamScheduleService.remove(id)
      }
      $q.notify({ type: 'positive', message: 'Jadwal dihapus.' })
      await loadData()
    } catch (err) {
      $q.notify({ type: 'negative', message: `Gagal menghapus jadwal. ${err}` })
    }
  }

  const publishSchedule = async (row) => {
    try {
      const idsToPublish = row.schedules_list ? row.schedules_list.map((s) => s.id) : [row.id]
      for (const id of idsToPublish) {
        await ExamScheduleService.publish(id)
      }
      $q.notify({ type: 'positive', message: 'Jadwal berhasil di-publish!' })
      await loadData()
    } catch (err) {
      $q.notify({
        type: 'negative',
        message: `Gagal publish: ${err.response?.data?.error || err.message}`,
      })
    }
  }

  const syncSchedules = async () => {
    if (!academicStore.exam_mode) {
      $q.notify({
        type: 'warning',
        message: 'Aktifkan Mode Ujian (UTS/UAS) di Header terlebih dahulu.',
      })
      return
    }
    loading.value = true
    try {
      const res = await ExamScheduleService.sync(
        academicStore.active_period_id,
        academicStore.exam_mode,
      )
      $q.notify({ type: 'positive', message: res.data.message })
      await loadData()
    } catch (err) {
      $q.notify({
        type: 'negative',
        message: err.response?.data?.detail || 'Gagal sinkronisasi mapel.',
      })
    } finally {
      loading.value = false
    }
  }

  onMounted(loadData)

  return {
    schedules,
    loading,
    lessonOptions,
    teacherOptions,
    roomOptions,
    dialogOpen,
    isEditing,
    initialForm,
    submitting,
    openCreateDialog,
    openEditDialog,
    submitForm,
    deleteSchedule,
    publishSchedule,
    syncSchedules,
    filterTingkat,
    filterKelas,
    classOptions,
  }
}
