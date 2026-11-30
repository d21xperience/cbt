<template>
  <div>
    <!-- Tombol Pemicu -->
    <q-btn flat dense no-caps text-color="white" icon="calendar_month" @click="openDialog"
      :disable="academicStore.exam_mode ? true : false">
      <div class="q-ml-xs text-caption text-weight-bold">
        {{ academicStore.academic_year }} - {{ academicStore.semester }}
      </div>
    </q-btn>

    <!-- Dialog -->
    <q-dialog v-model="dialogOpen" persistent>
      <q-card style="min-width: 350px">
        <q-card-section class="text-h6 bg-primary text-white">Ganti Tahun Ajaran</q-card-section>
        <q-card-section class="q-gutter-md" v-if="loading">
          <q-spinner color="primary" size="2em" />
          <div class="text-caption">Memuat periode...</div>
        </q-card-section>
        <q-card-section class="q-gutter-md" v-else>
          <q-select v-model="tempYear" :options="academicStore.academicYearOptions" label="Tahun Ajaran" outlined
            dense />
          <q-select v-model="tempSemester" :options="academicStore.semesterOptions" label="Semester" outlined dense
            emit-value map-options />
        </q-card-section>
        <q-card-actions align="right">
          <q-btn flat label="Batal" v-close-popup />
          <q-btn color="primary" label="Simpan" @click="savePeriod" :loading="isSaving" />
        </q-card-actions>
      </q-card>
    </q-dialog>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useQuasar } from 'quasar'
import { useAcademicStore } from '@/stores/academic'

const $q = useQuasar()
const academicStore = useAcademicStore()

const dialogOpen = ref(false)
const loading = ref(false)
const isSaving = ref(false)
const tempYear = ref('')
const tempSemester = ref('')

const openDialog = async () => {
  dialogOpen.value = true
  loading.value = true
  await academicStore.fetchPeriods()
  tempYear.value = academicStore.academic_year
  tempSemester.value = academicStore.semester
  loading.value = false
}

const savePeriod = async () => {
  isSaving.value = true
  try {
    // Cari period_id yang sesuai dari list periods
    const matched = academicStore.periods.find(
      (p) => p.academic_year === tempYear.value && p.semester === tempSemester.value
    )
    const periodId = matched ? matched.id : null

    academicStore.setPeriod(tempYear.value, tempSemester.value, periodId)

    $q.notify({
      type: 'positive',
      message: `Tahun ajaran diubah ke ${tempYear.value} - ${tempSemester.value}`,
    })
    dialogOpen.value = false
  } catch (err) {
    $q.notify({ type: 'negative', message: `Gagal menyimpan tahun ajaran ${err}` })
  } finally {
    isSaving.value = false
  }
}
</script>
