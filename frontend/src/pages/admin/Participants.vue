<template>
  <q-page class="q-pa-md">
    <!-- Header -->
    <div class="row items-center justify-between q-mb-md">
      <div class="text-h5 text-weight-bold">
        <q-icon name="group" color="primary" size="md" class="q-mr-sm" />
        Data Peserta
      </div>
      <div class="row q-gutter-sm">
        <q-btn 
          color="secondary" 
          icon="edit_note" 
          label="Set Password Manual (UH/SIM)" 
          @click="showManualPwdDialog = true" 
          unelevated
        />
        <q-btn 
          color="primary" 
          icon="vpn_key" 
          label="Generate Password Kosong" 
          @click="confirmGenerateAll" 
          :loading="isGenerating"
          unelevated
        />
      </div>
    </div>

    <!-- Error banner -->
    <q-banner v-if="errorState === 'endpoint_not_ready'" dense rounded class="bg-blue-grey-2 text-blue-grey-9 q-mb-md">
      <template v-slot:avatar><q-icon name="construction" /></template>
      Endpoint data peserta belum tersedia di backend (Phase 6). Menampilkan data mock.
    </q-banner>
    <q-banner v-else-if="errorState === 'network_error'" dense rounded class="bg-orange-1 text-orange-9 q-mb-md">
      <template v-slot:avatar><q-icon name="wifi_off" color="orange" /></template>
      Koneksi terputus. Data terakhir tetap ditampilkan.
    </q-banner>
    <q-banner v-else-if="errorState === 'server_error'" dense rounded class="bg-red-1 text-red-9 q-mb-md">
      <template v-slot:avatar><q-icon name="error" color="red" /></template>
      Server error. Klik refresh untuk coba lagi.
    </q-banner>

    <!-- Filter -->
    <q-card class="q-mb-md">
      <q-card-section>
        <div class="row">
          <div class="col-12">
            <q-input v-model="filterSearch" label="Cari Nama / NIS / NISN" outlined dense clearable>
              <template v-slot:prepend><q-icon name="search" /></template>
            </q-input>
          </div>
        </div>
        <div class="text-caption text-grey-7 q-mt-sm">
          Menampilkan <b>{{ filteredParticipants.length }}</b> dari {{ participants.length }} peserta
        </div>
      </q-card-section>
    </q-card>

    <!-- Table -->
    <q-card>
      <q-table :rows="filteredParticipants" :columns="columns" row-key="id" flat bordered :loading="loading"
        no-data-label="Belum ada data peserta">
        <template v-slot:body-cell-nama="props">
          <q-td :props="props">
            <div class="text-weight-medium">{{ props.row.nama || '-' }}</div>
            <div class="text-caption text-grey-6">
              NISN: {{ props.row.nisn || '-' }}
              <span v-if="props.row.nis"> · NIS: {{ props.row.nis }}</span>
            </div>
          </q-td>
        </template>

        <template v-slot:body-cell-kelas_nama="props">
          <q-td :props="props">
            <q-chip dense outline color="blue" icon="school" size="sm">
              {{ props.row.kelas_nama || '-' }}
            </q-chip>
          </q-td>
        </template>

        <template v-slot:body-cell-exam_password="props">
          <q-td :props="props" class="text-center">
            <q-btn flat dense size="sm" color="primary" :icon="shownPwd[props.row.id] ? 'visibility_off' : 'visibility'"
              @click="togglePwd(props.row.id)">
              <q-tooltip>{{ shownPwd[props.row.id] ? 'Sembunyikan' : 'Tampilkan' }}</q-tooltip>
            </q-btn>
            <code v-if="shownPwd[props.row.id]" class="q-ml-sm text-primary">
              {{ props.row.exam_password || '-' }}
            </code>
            <code v-else class="q-ml-sm">••••••</code>
          </q-td>
        </template>

        <template v-slot:body-cell-actions="props">
          <q-td :props="props" class="text-center">
            <q-btn flat round dense icon="lock_reset" color="orange" @click="confirmReset(props.row)">
              <q-tooltip>Reset password</q-tooltip>
            </q-btn>
            <q-btn v-if="props.row.source === 'EXTERNAL'" flat round dense icon="delete" color="negative"
              @click="confirmDelete(props.row)">
              <q-tooltip>Hapus peserta</q-tooltip>
            </q-btn>
          </q-td>
        </template>
      </q-table>
    </q-card>

    <!-- Dialog Input Manual Password (UH/SIM) -->
    <q-dialog v-model="showManualPwdDialog" persistent>
      <q-card style="min-width: 400px">
        <q-card-section>
          <div class="text-h6">Set Password Manual (UH/SIM)</div>
        </q-card-section>

        <q-card-section class="q-pt-none">
          <q-select
            v-model="formManual.exam_mode"
            :options="[{label: 'Ulangan Harian (UH)', value: 'UH'}, {label: 'Simulasi (SIM)', value: 'SIM'}]"
            label="Pilih Mode Ujian"
            outlined dense emit-value map-options class="q-mb-md"
          />
          
          <q-select
            v-model="formManual.target"
            :options="[{label: 'Semua Peserta', value: 'semua'}, {label: 'Per Kelas', value: 'kelas'}, {label: 'Per Tingkat', value: 'tingkat'}]"
            label="Target Peserta"
            outlined dense emit-value map-options class="q-mb-md"
          />

          <q-select
            v-if="formManual.target === 'kelas'"
            v-model="formManual.kelas_id"
            :options="classes"
            option-value="id" option-label="nama"
            label="Pilih Kelas"
            outlined dense emit-value map-options class="q-mb-md"
          />

          <q-select
            v-if="formManual.target === 'tingkat'"
            v-model="formManual.tingkat"
            :options="['10', '11', '12']"
            label="Pilih Tingkat"
            outlined dense class="q-mb-md"
          />

          <q-input
            v-model="formManual.password"
            label="Password Baru"
            outlined dense
            :type="showManualPwd ? 'text' : 'password'"
            class="q-mb-sm"
          >
            <template v-slot:append>
              <q-icon :name="showManualPwd ? 'visibility_off' : 'visibility'" class="cursor-pointer" @click="showManualPwd = !showManualPwd" />
            </template>
          </q-input>
        </q-card-section>

        <q-card-actions align="right">
          <q-btn flat label="Batal" color="grey" v-close-popup />
          <q-btn label="Simpan" color="primary" :loading="isUpdating" @click="submitManualPassword" />
        </q-card-actions>
      </q-card>
    </q-dialog>
  </q-page>
</template>

<script setup>
import { ref, reactive } from 'vue'
import { useQuasar } from 'quasar'
import { useParticipants } from '@/composables/admin/useParticipants'

const $q = useQuasar()

const { 
  participants, classes, loading, isGenerating, isUpdating, errorState, filterSearch, filteredParticipants, 
  resetPassword, generateAllPasswords, bulkUpdatePassword 
} = useParticipants()

const shownPwd = ref({})
const togglePwd = (id) => {
  shownPwd.value = { ...shownPwd.value, [id]: !shownPwd.value[id] }
}

const columns = [
  { name: 'nama', label: 'Nama / NISN', field: 'nama', align: 'left', style: 'min-width: 200px' },
  { name: 'kelas_nama', label: 'Kelas', field: 'kelas_nama', align: 'left', style: 'width: 140px' },
  { name: 'exam_password', label: 'Password', field: 'exam_password', align: 'center', style: 'min-width: 160px' },
  { name: 'actions', label: 'Aksi', align: 'center', style: 'width: 110px' },
]

const confirmReset = (row) => {
  $q.dialog({
    title: 'Reset Password',
    message: `Reset password untuk <b>${row.nama}</b>? Password baru akan di-generate otomatis.`,
    html: true,
    cancel: { label: 'Batal', flat: true },
    ok: { label: 'Reset', color: 'orange', flat: true },
    persistent: true,
  }).onOk(async () => {
    const newPwd = await resetPassword(row)
    if (newPwd) {
      shownPwd.value = { ...shownPwd.value, [row.id]: true }
      $q.notify({
        type: 'positive',
        message: `Password baru: ${newPwd}`,
        timeout: 8000,
        actions: [{
          label: 'Copy',
          color: 'white',
          handler: () => {
            navigator.clipboard?.writeText(newPwd)
            $q.notify({ type: 'info', message: 'Password dicopy.' })
          },
        }],
      })
    }
  })
}

const confirmGenerateAll = () => {
  $q.dialog({
    title: 'Generate Password',
    message: 'Generate password UAS dan UTS otomatis untuk semua peserta yang <b>belum memiliki password</b>?',
    html: true,
    cancel: { label: 'Batal', flat: true },
    ok: { label: 'Generate', color: 'primary', flat: true },
    persistent: true,
  }).onOk(async () => {
    await generateAllPasswords()
  })
}

// 🛑 STATE UNTUK DIALOG MANUAL
const showManualPwdDialog = ref(false)
const showManualPwd = ref(false)
const formManual = reactive({
  exam_mode: 'UH',
  target: 'semua',
  kelas_id: null,
  tingkat: null,
  password: '',
})

const submitManualPassword = async () => {
  if (!formManual.password || formManual.password.trim() === '') {
    $q.notify({ type: 'warning', message: 'Password tidak boleh kosong.' })
    return
  }
  if (formManual.target === 'kelas' && !formManual.kelas_id) {
    $q.notify({ type: 'warning', message: 'Pilih kelas terlebih dahulu.' })
    return
  }
  if (formManual.target === 'tingkat' && !formManual.tingkat) {
    $q.notify({ type: 'warning', message: 'Pilih tingkat terlebih dahulu.' })
    return
  }

  const success = await bulkUpdatePassword(formManual)
  if (success) {
    showManualPwdDialog.value = false
    formManual.password = ''
  }
}
</script>
