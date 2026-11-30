<template>
  <q-dialog v-model="isOpen" persistent maximized transition-show="slide-up" transition-hide="slide-down">
    <q-card>
      <q-bar class="bg-primary text-white">
        <div class="text-subtitle1">{{ title }}</div>
        <q-space />
        <q-btn dense flat icon="close" @click="onClose" />
      </q-bar>

      <q-card-section>
        <q-stepper v-model="step" color="primary" animated flat>
          <!-- STEP 1: UPLOAD FILE -->
          <q-step :name="1" title="Upload File" icon="upload_file" :done="step > 1">
            <!-- Banner Panduan (Bisa dikustomisasi lewat slot #instructions atau props) -->
            <q-banner dense rounded class="bg-blue-1 text-blue-9 q-mb-md">
              <template v-slot:avatar>
                <q-icon name="info" color="primary" />
              </template>
              <slot name="instructions">
                Format CSV: <code>{{ csvFormatHint }}</code>
                <div v-if="extraNote" class="q-mt-xs">{{ extraNote }}</div>
              </slot>
            </q-banner>
            <q-btn v-if="showTemplateButton" outline color="primary" icon="download" :label="templateButtonLabel"
              no-caps class="q-mb-md" :loading="downloadingTemplate" @click="onDownloadTemplate('csv')" />
            <q-form @submit.prevent="onUploadStep" class="q-gutter-md">
              <q-file v-model="fileRef" :label="fileLabel" :accept="accept" outlined
                :rules="[(v) => !!v || 'File wajib dipilih']">
                <template v-slot:prepend><q-icon name="attach_file" /></template>
              </q-file>

              <div class="row q-gutter-sm">
                <q-btn type="submit" color="primary" label="Lanjut ke Preview" :loading="importing" />
                <q-btn flat color="grey" label="Batal" @click="onClose" />
              </div>
            </q-form>
          </q-step>

          <!-- STEP 2: PREVIEW & VALIDASI -->
          <q-step :name="2" title="Preview & Validasi" icon="visibility">
            <q-table :rows="importPreview" :columns="computedColumns" :row-key="rowKey" flat bordered dense>
              <!-- Slot bawaan untuk kolom status error -->
              <template v-slot:body-cell-_error="cellProps">
                <q-td :props="cellProps">
                  <q-badge v-if="cellProps.row._error" color="negative" :label="cellProps.row._error" />
                  <q-icon v-else name="check_circle" color="positive" size="xs" />
                </q-td>
              </template>

              <!-- Meneruskan custom cell slots lainnya dari parent jika diperlukan -->
              <template v-for="(_, slotName) in $slots" :key="slotName" v-slot:[slotName]="slotProps">
                <slot :name="slotName" v-bind="slotProps" />
              </template>
            </q-table>

            <div class="row q-gutter-sm q-mt-md">
              <q-btn color="primary" flat label="Kembali" @click="step = 1" />
              <q-btn color="positive" :label="`Import ${importValidCount} Siswa`" :disable="importValidCount === 0"
                :loading="importing" @click="onConfirmImport" />
              <q-btn flat color="grey" label="Batal" @click="onClose" />
            </div>
          </q-step>
        </q-stepper>
      </q-card-section>
    </q-card>
  </q-dialog>
</template>

<script setup>
import { ref, watch, computed } from 'vue'

const props = defineProps({
  modelValue: Boolean,
  // Kustomisasi Teks & Konteks Data
  title: { type: String, default: 'Import Data' },
  entityLabel: { type: String, default: 'Data' }, // Contoh: 'Siswa', 'Guru', 'Mapel'
  csvFormatHint: { type: String, default: '' },
  extraNote: { type: String, default: '' },
  // Konfigurasi File & Template
  accept: { type: String, default: '.csv' },
  fileLabel: { type: String, default: 'File CSV' },
  showTemplateButton: { type: Boolean, default: true },
  templateButtonLabel: { type: String, default: 'Download Template CSV' },
  // Konfigurasi Tabel Preview
  columns: { type: Array, required: true },
  rowKey: { type: String, default: '_rowNumber' },
  autoAppendStatusColumn: { type: Boolean, default: true },
  // State Stepper & Loading (dari Composable seperti useStudents.js)
  importStep: { type: Number, default: 1 },
  importPreview: { type: Array, default: () => [] },
  importing: Boolean,
  downloadingTemplate: Boolean,
  importValidCount: { type: Number, default: 0 },
})

const emit = defineEmits([
  'update:modelValue',
  'update:importStep',
  'download-template',
  'parse-import',
  'confirm-import',
  'close',
])

const isOpen = ref(false)
const step = ref(1)
const fileRef = ref(null)

// Otomatis tambahkan kolom Baris & Status Error jika belum didefinisikan di props.columns
const computedColumns = computed(() => {
  const cols = [...props.columns]

  if (!cols.some((c) => c.name === '_rowNumber')) {
    cols.unshift({
      name: '_rowNumber',
      label: 'Baris',
      field: '_rowNumber',
      align: 'center',
      style: 'width: 70px',
    })
  }

  if (props.autoAppendStatusColumn && !cols.some((c) => c.name === '_error')) {
    cols.push({
      name: '_error',
      label: 'Status',
      field: '_error',
      align: 'center',
    })
  }

  return cols
})

watch(
  () => props.modelValue,
  (val) => {
    isOpen.value = val
    if (val) {
      step.value = props.importStep || 1
      fileRef.value = null
    }
  },
)

watch(
  () => props.importStep,
  (val) => {
    if (val) step.value = val
  },
)

watch(isOpen, (val) => emit('update:modelValue', val))
watch(step, (val) => emit('update:importStep', val))

const onDownloadTemplate = (f) => emit('download-template', f)
const onUploadStep = () => emit('parse-import', fileRef.value)
const onConfirmImport = () => emit('confirm-import')
const onClose = () => {
  isOpen.value = false
  emit('close')
}
</script>
