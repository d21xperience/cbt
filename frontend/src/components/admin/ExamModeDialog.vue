<template>
  <div>
    <!-- Tombol Pemicu -->
    <q-btn flat dense no-caps :color="academicStore.exam_mode ? 'orange-4' : 'white'"
      :icon="academicStore.exam_mode ? 'assignment_turned_in' : 'assignment'" @click="openDialog" class="q-ml-sm">
      <div class="q-ml-xs text-caption text-weight-bold">
        {{ academicStore.exam_mode || 'Mode Ujian' }}
      </div>
    </q-btn>

    <!-- Dialog -->
    <q-dialog v-model="dialogOpen" persistent>
      <q-card style="min-width: 450px">
        <q-card-section class="text-h6 bg-primary text-white">Mode Ujian</q-card-section>
        <q-card-section class="q-gutter-md">
          <q-banner class="bg-red-1 text-red-9 q-mb-md" rounded dense>
            <template v-slot:avatar><q-icon name="warning" color="red" /></template>
            <strong>PERINGATAN:</strong> Mengaktifkan mode ujian adalah tindakan permanen. Ini akan mengunci konteks
            Tahun Ajaran + Semester + Tipe Ujian.
          </q-banner>

          <q-select v-model="tempExamMode" :options="filteredExamTypes" option-label="nama" option-value="kode"
            label="Pilih Tipe Ujian" outlined dense emit-value map-options :disable="isSavingMode"
            :loading="loadingTypes" />
        </q-card-section>
        <q-card-actions align="right">
          <q-btn flat label="Batal" color="grey-7" v-close-popup :disable="isSavingMode" />
          <q-btn flat label="Matikan Mode" color="negative" @click="clearMode" :loading="isSavingMode" />
          <q-btn flat label="Simpan Mode" color="primary" @click="executeSave(false)" :loading="isSavingMode" />
          <q-btn color="primary" label="Simpan & Reset Data" @click="confirmReset" :loading="isSavingMode" />
        </q-card-actions>
      </q-card>
    </q-dialog>
  </div>
</template>

<script setup>
import { ref, watch, onMounted } from 'vue'
import { useQuasar } from 'quasar'
import { useAcademicStore } from '@/stores/academic'
import { useExamTypes } from '@/composables/admin/useExamTypes'

const $q = useQuasar()
const academicStore = useAcademicStore()
const { filteredExamTypes, loadExamTypes, loading: loadingTypes } = useExamTypes({ autoLoad: false })

const dialogOpen = ref(false)
const isSavingMode = ref(false)
const tempExamMode = ref(null)

onMounted(() => {
  loadExamTypes()
})

const openDialog = () => {
  tempExamMode.value = academicStore.exam_mode || null
  dialogOpen.value = true
}

// Sinkronkan jika store berubah di luar komponen
watch(() => academicStore.exam_mode, (val) => {
  if (!dialogOpen.value) tempExamMode.value = val || null
})

const executeSave = async (reset = false) => {
  if (!tempExamMode.value) {
    $q.notify({ type: 'warning', message: 'Pilih tipe ujian terlebih dahulu' })
    return
  }

  isSavingMode.value = true
  try {
    const res = await academicStore.setExamMode(tempExamMode.value, reset)
    if (res.success) {
      $q.notify({ type: 'positive', message: 'Mode Ujian berhasil disimpan!' })
      dialogOpen.value = false
      await academicStore.fetchExamMode()
    } else {
      $q.notify({ type: 'negative', message: res.message || 'Gagal menyimpan mode ujian' })
    }
  } catch (err) {
    $q.notify({ type: 'negative', message: err?.message || 'Terjadi kesalahan jaringan' })
  } finally {
    isSavingMode.value = false
  }
}

const confirmReset = () => {
  if (!tempExamMode.value) return
  $q.dialog({
    title: 'Konfirmasi Reset Massal',
    message: `Anda akan mengaktifkan ujian <b>${tempExamMode.value}</b>.<br><br><b>PERINGATAN:</b> Tindakan ini akan <b>MERESET PASSWORD</b> siswa untuk mode ini. Pastikan Anda sudah mencetak kartu baru.<br><br>Ketik <b>RESET</b> untuk melanjutkan.`,
    html: true,
    prompt: { model: '', type: 'text' },
    cancel: true,
    persistent: true,
  }).onOk(async (val) => {
    if (String(val).toUpperCase() !== 'RESET') {
      $q.notify({ type: 'negative', message: 'Konfirmasi gagal. Ketik "RESET" dengan benar.' })
      return
    }
    await executeSave(true)
  })
}

const clearMode = () => {
  $q.dialog({
    title: 'Matikan Mode Ujian?',
    message: 'Data peserta dan kartu ujian yang sudah di-reset <b>TIDAK AKAN KEMBALI</b>.',
    html: true,
    cancel: true,
    persistent: true,
  }).onOk(async () => {
    isSavingMode.value = true
    const result = await academicStore.setExamMode(null, false)
    isSavingMode.value = false
    if (result.success) {
      tempExamMode.value = null
      dialogOpen.value = false
      $q.notify({ type: 'info', message: 'Mode Ujian dimatikan.' })
    } else {
      $q.notify({ type: 'negative', message: result.message })
    }
  })
}
</script>
