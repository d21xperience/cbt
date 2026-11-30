<template>
  <q-dialog v-model="isOpen" persistent>
    <q-card style="min-width: 520px; max-width: 90vw">
      <q-card-section class="row items-center q-pb-none">
        <div class="text-h6">{{ isEditing ? 'Edit Kelas' : 'Tambah Kelas' }}</div>
        <q-space />
        <q-btn icon="close" flat round dense v-close-popup />
      </q-card-section>

      <q-card-section class="q-pt-sm">
        <q-form @submit.prevent="onSubmit" class="q-gutter-sm">
          <q-input
            v-model="localForm.nama"
            label="Nama Kelas"
            outlined
            dense
            :rules="[(val) => !!val || 'Nama kelas wajib diisi']"
          />

          <div class="row q-col-gutter-sm">
            <div class="col-12 col-sm-4">
              <q-select
                v-model="localForm.tingkat"
                :options="tingkatOptions"
                label="Tingkat"
                outlined
                dense
                emit-value
                map-options
                :rules="[(val) => !!val || 'Tingkat wajib diisi']"
              />
            </div>
            <div class="col-12 col-sm-8">
              <q-input
                v-model="localForm.nama"
                label="Nama Lengkap Kelas"
                outlined
                dense
                readonly
                bg-color="grey-2"
                hint="Otomatis dari nama di atas"
              />
            </div>
          </div>

          <div class="row q-col-gutter-sm">
            <div class="col-12 col-sm-6">
              <q-select
                v-model="localForm.kurikulum"
                :options="kurikulumOptions"
                label="Kurikulum"
                outlined
                dense
                emit-value
                map-options
              />
            </div>
            <div class="col-12 col-sm-6">
              <q-select
                v-model="localForm.jenis_rombel"
                :options="jenisRombelOptions"
                label="Jenis Rombel"
                outlined
                dense
                emit-value
                map-options
              />
            </div>
          </div>

          <!-- ✅ DROPDOWN JURUSAN (Baru) -->
          <div v-if="showProgramKeahlian" class="col-12">
            <q-select
              v-model="localForm.jurusan_id"
              :options="jurusanOptions"
              label="Program Keahlian / Jurusan"
              outlined
              dense
              emit-value
              map-options
              option-label="label"
              option-value="value"
              clearable
              hint="Pilih jurusan yang sesuai dengan kelas ini"
            >
              <template v-slot:no-option>
                <q-item>
                  <q-item-section class="text-grey">
                    Tidak ada data jurusan.
                  </q-item-section>
                </q-item>
              </template>
            </q-select>
          </div>

          <q-select
            v-model="localForm.wali_kelas_id"
            :options="teacherOptions"
            label="Wali Kelas (opsional)"
            outlined
            dense
            emit-value
            map-options
            clearable
          >
            <template v-slot:prepend>
              <q-icon name="person" />
            </template>
          </q-select>

          <q-select
            v-model="localForm.ruang_id"
            :options="ruangOptions"
            label="Ruang Ujian (opsional)"
            outlined
            dense
            emit-value
            map-options
            clearable
          >
            <template v-slot:prepend>
              <q-icon name="meeting_room" />
            </template>
          </q-select>

          <q-banner
            v-if="ruangConflictInfo"
            dense
            rounded
            class="bg-orange-1 text-orange-9 q-mt-sm"
          >
            <template v-slot:avatar>
              <q-icon name="warning" color="orange" />
            </template>
            <div class="text-caption">{{ ruangConflictInfo }}</div>
          </q-banner>

          <q-card-actions align="right" class="q-mt-md q-pa-none">
            <q-btn flat label="Batal" color="grey-7" v-close-popup @click="onCancel" />
            <q-btn
              label="Simpan"
              color="primary"
              type="submit"
              :loading="submitting"
              icon="save"
            />
          </q-card-actions>
        </q-form>
      </q-card-section>
    </q-card>
  </q-dialog>
</template>

<script setup>
import { ref, watch, computed } from 'vue'

const props = defineProps({
  modelValue: Boolean,
  isEditing: Boolean,
  editingId: [String, Number],
  initialForm: Object,
  submitting: Boolean,
  tingkatOptions: Array,
  kurikulumOptions: Array,
  jenisRombelOptions: Array,
  teacherOptions: Array,
  showProgramKeahlian: Boolean,
  ruangOptions: Array,
  classList: Array,
  jurusanOptions: { type: Array, default: () => [] }, // ✅ Props Jurusan
})

const emit = defineEmits(['update:modelValue', 'submit'])

const isOpen = computed({
  get: () => props.modelValue,
  set: (val) => emit('update:modelValue', val),
})

const EMPTY_FORM = {
  nama: '',
  tingkat: '',
  kurikulum: 'K13',
  jenis_rombel: 'REGULER',
  jurusan_id: null, // ✅ Ganti dari program_keahlian_id
  wali_kelas_id: null,
  ruang_id: null,
}

const localForm = ref({ ...EMPTY_FORM })

watch(
  () => props.modelValue,
  (val) => {
    if (val) {
      localForm.value = { ...EMPTY_FORM, ...(props.initialForm || {}) }
    }
  },
  { immediate: true },
)

const ruangConflictInfo = computed(() => {
  if (!localForm.value.ruang_id || !localForm.value.tingkat) return null
  const t = Number(localForm.value.tingkat)
  const used = (props.classList || []).filter(
    (c) => c.ruang_id === localForm.value.ruang_id && c.tingkat === t && c.id !== props.editingId,
  )
  if (used.length === 0) return null
  return `Ruang sudah dipakai oleh ${used.length} kelas lain di tingkat ${t}.`
})

const onSubmit = () => {
  if (!localForm.value.nama || !localForm.value.tingkat) return
  emit('submit', { ...localForm.value })
}

const onCancel = () => {
  localForm.value = { ...EMPTY_FORM, ...(props.initialForm || {}) }
}
</script>
