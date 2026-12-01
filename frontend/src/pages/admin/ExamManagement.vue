<template>
  <q-page padding>
    <div class="row justify-between items-center q-mb-md">
      <div>
        <div class="text-h5 text-weight-bold">
          <q-icon name="calendar_month" color="primary" size="sm" class="q-mr-sm" />
          Manajemen Jadwal Ujian
        </div>
        <div class="text-caption text-grey-7">
          Pemetaan distribusi waktu ujian berdasarkan Pembelajaran.
        </div>
      </div>
      <!-- ✅ Tombol Sync Mapel -->
      <div class="row q-gutter-sm">
        <q-btn
          color="secondary"
          icon="sync"
          label="Sync Mata Pelajaran"
          no-caps
          :loading="loading"
          @click="confirmSync"
        />
      </div>
    </div>

    <!-- ✅ FITUR BARU: Filter Mata Pelajaran, Tingkat & Kelas -->
    <q-card flat bordered class="bg-white q-mb-md">
      <q-card-section class="row q-col-gutter-sm items-center">
        <div class="col-12 col-md-4">
          <q-select
            v-model="filterMapel"
            :options="subjectOptions"
            option-value="value"
            option-label="label"
            label="Filter Mata Pelajaran"
            outlined dense clearable emit-value map-options
          />
        </div>
        <div class="col-12 col-md-4">
          <q-select v-model="filterTingkat" :options="['10', '11', '12']" label="Filter Tingkat" outlined dense clearable />
        </div>
        <div class="col-12 col-md-4">
          <q-select v-model="filterKelas" :options="classOptions" option-value="value" option-label="label" label="Filter Kelas" outlined dense clearable emit-value map-options />
        </div>
      </q-card-section>
    </q-card>

    <q-card flat bordered class="bg-white">
      <q-table :rows="schedules" :columns="columns" row-key="id" flat :loading="loading"
        no-data-label="Belum ada jadwal ujian">
        <template v-slot:body-cell-subject_nama="props">
          <q-td :props="props">
            <div class="text-weight-medium">{{ props.row.subject_nama }}</div>
            <div class="text-caption text-grey-7">
              {{ props.row.jenis_ujian_kode ? props.row.jenis_ujian_kode : 'Belum dijadwalkan' }}
            </div>
          </q-td>
        </template>

        <template v-slot:body-cell-jurusan_id="props">
          <q-td :props="props">
            <!-- Jika mapel punya jurusan_id (Kejuruan) -->
            <q-badge v-if="props.row.jurusan_id" color="primary" class="text-caption">
              {{ props.row.jurusan_id }}
            </q-badge>
            <!-- Jika tidak, berarti mapel umum -->
            <q-badge v-else color="grey-7" class="text-caption">
              <q-icon name="groups" size="xs" class="q-mr-xs" />
              Semua Kelas
            </q-badge>
          </q-td>
        </template>

        <template v-slot:body-cell-tanggal="props">
          <q-td :props="props">
            <span v-if="props.row.tanggal">{{ props.row.tanggal }}</span>
            <span v-else class="text-grey">-</span>
          </q-td>
        </template>

        <template v-slot:body-cell-jam_mulai="props">
          <q-td :props="props">
            <span v-if="props.row.jam_mulai">{{ props.row.jam_mulai }}</span>
            <span v-else class="text-grey">-</span>
          </q-td>
        </template>

        <template v-slot:body-cell-status="props">
          <q-td :props="props" class="text-center">
            <q-badge :color="props.row.status === 'PUBLISHED' ? 'positive' : 'grey-5'"
              :label="props.row.status === 'PUBLISHED' ? 'Published' : 'Draft'" />
          </q-td>
        </template>

        <template v-slot:body-cell-pengawas="props">
          <q-td :props="props">
            <div v-if="props.row.pengawas1_nama">1. {{ props.row.pengawas1_nama }}</div>
            <div v-if="props.row.pengawas2_nama">2. {{ props.row.pengawas2_nama }}</div>
            <div v-if="!props.row.pengawas1_nama && !props.row.pengawas2_nama" class="text-grey">-</div>
          </q-td>
        </template>

        <template v-slot:body-cell-actions="props">
          <q-td :props="props" class="text-center" style="white-space: nowrap">
            <template v-if="!props.row.id">
              <q-btn flat round dense icon="add_circle" color="primary" @click="openCreateDialog(props.row)">
                <q-tooltip>Buat Jadwal</q-tooltip>
              </q-btn>
            </template>
            <template v-else>
              <q-btn v-if="props.row.status !== 'PUBLISHED'" flat round dense icon="publish" color="green"
                @click="confirmPublish(props.row)">
                <q-tooltip>Publish Jadwal</q-tooltip>
              </q-btn>

              <q-btn flat round dense icon="edit" color="primary" @click="openEditDialog(props.row)">
                <q-tooltip>Edit</q-tooltip>
              </q-btn>
              <q-btn flat round dense icon="delete" color="negative" @click="confirmDelete(props.row)">
                <q-tooltip>Hapus</q-tooltip>
              </q-btn>
            </template>
          </q-td>
        </template>
      </q-table>
    </q-card>

    <ExamScheduleFormDialog v-model="dialogOpen" :is-editing="isEditing" :initial-form="initialForm"
      :submitting="submitting" :lesson-options="lessonOptions" :teacher-options="teacherOptions"
      :room-options="roomOptions" @submit="submitForm" />
  </q-page>
</template>

<script setup>
import { useQuasar } from 'quasar'
import ExamScheduleFormDialog from '@/components/admin/ExamScheduleFormDialog.vue'
import { useExamSchedules } from '@/composables/admin/useExamSchedules'

const $q = useQuasar()
const {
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
  filterMapel,
  classOptions,
  subjectOptions
} = useExamSchedules()

const columns = [
  { name: 'subject_nama', label: 'Mata Pelajaran & Jenis', align: 'left' },
  { name: 'tingkat', label: 'Tingkat', field: 'tingkat', align: 'center', style: 'width: 80px' },
  { name: 'jurusan_id', label: 'Kelas/Jurusan', align: 'left' },
  { name: 'tanggal', label: 'Tanggal', field: 'tanggal', align: 'left', style: 'width: 120px' },
  { name: 'jam_mulai', label: 'Jam', field: 'jam_mulai', align: 'left', style: 'width: 80px' },
  { name: 'status', label: 'Status', field: 'status', align: 'center', style: 'width: 100px' },
  { name: 'pengawas', label: 'Pengawas', align: 'left' },
  { name: 'actions', label: 'Aksi', align: 'center', style: 'width: 140px' },
]

const confirmDelete = (row) => {
  $q.dialog({
    title: 'Konfirmasi Hapus',
    message: `Hapus jadwal ujian untuk <b>${row.subject_nama}</b>?`,
    html: true,
    cancel: true,
    persistent: true,
  }).onOk(() => deleteSchedule(row))
}

const confirmPublish = (row) => {
  $q.dialog({
    title: 'Publish Jadwal',
    message: `Publish jadwal untuk <b>${row.subject_nama}</b>? Siswa akan dapat melihat jadwal ini.`,
    html: true,
    cancel: true,
    persistent: true,
  }).onOk(() => publishSchedule(row))
}

const confirmSync = () => {
  $q.dialog({
    title: 'Sync Mata Pelajaran',
    message: 'Sistem akan mencari mata pelajaran yang belum memiliki jadwal dan menambahkannya. Data jadwal yang sudah ada <b>TIDAK AKAN TERHAPUS</b>. Lanjutkan?',
    html: true,
    cancel: true,
    persistent: true,
  }).onOk(() => syncSchedules())
}
</script>
