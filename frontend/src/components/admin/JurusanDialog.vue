<template>
  <q-dialog :model-value="modelValue" @update:model-value="$emit('update:modelValue', $event)" persistent>
    <q-card style="min-width: 500px; max-width: 90vw">
      <q-card-section class="row items-center q-pb-none">
        <div class="text-h6">Tambah / Edit Jurusan</div>
        <q-space />
        <q-btn icon="close" flat round dense v-close-popup />
      </q-card-section>

      <q-card-section class="q-pt-sm">
        <q-select v-model="selectedIds" :options="filteredOptions" label="Pilih Jurusan (Ketik untuk mencari)" outlined
          dense emit-value map-options option-label="label" option-value="value" use-input use-chips multiple
          input-debounce="200" :loading="loading" @filter="filterFn"
          hint="Ketik nama atau kode jurusan untuk memfilter">
          <template v-slot:no-option>
            <q-item>
              <q-item-section class="text-grey">
                Tidak ada jurusan yang cocok.
              </q-item-section>
            </q-item>
          </template>
        </q-select>
      </q-card-section>

      <q-card-actions align="right">
        <q-btn flat label="Batal" color="grey-7" v-close-popup />
        <q-btn label="Simpan" color="primary" :loading="saving" @click="onSave" />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<script setup>
import { ref, watch, computed } from 'vue'

const props = defineProps({
  modelValue: Boolean,
  options: { type: Array, default: () => [] },
  initialIds: { type: Array, default: () => [] },
  loading: Boolean,
  saving: Boolean,
})

const emit = defineEmits(['update:modelValue', 'save'])

const selectedIds = ref([])
const searchQuery = ref('')

// Filter opsi berdasarkan input user
const filteredOptions = computed(() => {
  if (!searchQuery.value) return props.options
  const q = searchQuery.value.toLowerCase()
  return props.options.filter(
    (o) => o.label.toLowerCase().includes(q) || o.nama.toLowerCase().includes(q)
  )
})

const filterFn = (val, update) => {
  searchQuery.value = val
  update(() => { })
}

watch(
  () => props.modelValue,
  (val) => {
    if (val) {
      selectedIds.value = [...props.initialIds]
      searchQuery.value = ''
    }
  },
  { immediate: true },
)

const onSave = () => {
  const selectedDetails = selectedIds.value
    .map((id) => props.options.find((o) => o.value === id))
    .filter(Boolean)
    .map((o) => ({
      id: o.value,
      kode: o.label,
      nama: o.nama,
      bidang_id: o.bidang_id,
      bidang_nama: o.bidang_nama,
    }))

  emit('save', selectedDetails)
  emit('update:modelValue', false)
}
</script>
