<!-- src/components/ui/AppHeader.vue -->
<template>
  <q-header :elevated="elevated" class="bg-primary text-white" role="banner">
    <q-toolbar class="q-py-sm">
      <q-btn v-if="showMenuToggle" flat dense round icon="menu" @click="$emit('toggle-drawer')"
        :aria-label="menuToggleAriaLabel" :aria-expanded="drawerOpen ? 'true' : 'false'" aria-controls="main-drawer" />
      <q-toolbar-title class="text-weight-medium">
        <div class="flex items-center">
          <q-icon name="school" class="q-mr-sm" aria-hidden="true" />
          <span class="text-h6" :class="{ 'text-h5': $q.screen.gt.sm }">{{ title }}</span>
          <q-badge v-if="badge" color="white" text-color="primary" class="q-ml-md q-px-sm" rounded aria-label="Role">{{
            badge }}</q-badge>
        </div>
      </q-toolbar-title>

      <div class="q-gutter-sm flex items-center" role="toolbar" aria-label="Header actions">
        <!-- ===== ADMIN: kontrol Mode Ujian & Tahun Ajaran (bisa buka dialog & reset) ===== -->
        <template v-if="isAdmin">
          <ExamModeDialog />
          <AcademicPeriodDialog />
        </template>

        <!-- ===== NON-ADMIN (siswa/proktor): chip status READ-ONLY, tidak bisa reset ===== -->
        <template v-else>
          <q-chip v-if="academicStore.exam_mode" color="yellow-5" text-color="black" dense icon="assignment_turned_in"
            class="q-ml-sm">
            {{ academicStore.exam_mode }} {{ academicStore.academic_year }} - {{ academicStore.semester }}
          </q-chip>
        </template>
        <q-btn v-if="showRefresh" flat round icon="refresh" @click="$emit('refresh')" :loading="isRefreshing"></q-btn>
        <q-btn flat round icon="logout" @click="$emit('logout')"></q-btn>
      </div>
    </q-toolbar>

    <slot name="secondary" />


  </q-header>
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { useQuasar } from 'quasar'
// import { useThemeStore } from '@/stores/theme'
import { useAcademicStore } from '@/stores/academic'
import { useAuthStore } from '@/stores/auth'
import ExamModeDialog from '@/components/admin/ExamModeDialog.vue'
import AcademicPeriodDialog from '@/components/admin/AcademicPeriodDialog.vue'

// const isSavingMode = ref(false)
defineProps({
  title: { type: String, required: true },
  badge: { type: String, default: '' },
  elevated: { type: Boolean, default: true },
  showMenuToggle: { type: Boolean, default: false },
  drawerOpen: { type: Boolean, default: false },
  menuToggleAriaLabel: { type: String, default: 'Toggle navigation menu' },
  enableDarkMode: { type: Boolean, default: true },
  showNotifications: { type: Boolean, default: false },
  notificationCount: { type: Number, default: 0 },
  showRefresh: { type: Boolean, default: false }, isRefreshing: { type: Boolean, default: false },
})

defineEmits(['toggle-drawer', 'notifications-click', 'refresh', 'logout'])

// const themeStore = useThemeStore()
const academicStore = useAcademicStore()

onMounted(() => {
  if (academicStore.initAcademicState) {
    academicStore.initAcademicState()
  }
})

const authStore = useAuthStore()

const $q = useQuasar()

// D.2: hanya ADMIN/SUPER_ADMIN yang boleh menyentuh API & kontrol admin
const isAdmin = computed(() => ['ADMIN', 'SUPER_ADMIN'].includes(authStore.role))

</script>
