<!-- eslint-disable no-unused-vars -->
<!-- src/layouts/AdminLayout.vue -->
<template>
  <q-layout view="hHh lpR fFf" class="admin-layout">
    <!-- Skip Link for Accessibility -->
    <SkipLink />
    <AppHeader
      :title="panelTitle"
      :badge="authStore.user?.role"
      :show-menu-toggle="true"
      :drawer-open="leftDrawerOpen"
      :show-notifications="true"
      :notification-count="3"
      :show-refresh="true"
      :is-refreshing="isRefreshing"
      @toggle-drawer="toggleDrawer"
      @notifications-click="showNotifications = true"
      @refresh="refreshData"
      @logout="confirmLogout"
    />

    <!-- Enhanced Drawer -->
    <q-drawer
      v-model="leftDrawerOpen"
      show-if-above
      bordered
      class="bg-grey-1"
      :width="280"
      :breakpoint="1024"
      id="admin-drawer"
      role="navigation"
      aria-label="Main navigation"
    >
      <!-- Drawer Header -->
      <q-scroll-area style="height: calc(100% - 80px)">
        <q-list padding>
          <!-- Quick Stats -->
          <div
            v-if="!isProctor"
            class="q-px-md q-py-sm"
            role="complementary"
            aria-label="Quick statistics"
          >
            <q-item-label header class="text-uppercase text-grey-7">
              <q-icon name="trending_up" class="q-mr-xs" size="xs" aria-hidden="true" />
              Quick Stats
            </q-item-label>
            <div class="row q-col-gutter-xs q-mt-sm">
              <div class="col-6">
                <q-card flat bordered class="bg-blue-1">
                  <q-card-section class="q-py-xs q-px-sm text-center">
                    <div class="text-caption text-grey-7">Total Soal</div>
                    <div class="text-h6 text-weight-bold" aria-live="polite">
                      {{ stats.totalQuestions }}
                    </div>
                  </q-card-section>
                </q-card>
              </div>
              <div class="col-6">
                <q-card flat bordered class="bg-green-1">
                  <q-card-section class="q-py-xs q-px-sm text-center">
                    <div class="text-caption text-grey-7">Peserta</div>
                    <div class="text-h6 text-weight-bold" aria-live="polite">
                      {{ stats.totalParticipants }}
                    </div>
                  </q-card-section>
                </q-card>
              </div>
            </div>
          </div>
          <!-- Main Navigation -->
          <q-item-label header class="text-uppercase text-grey-7 q-mt-sm">
            <q-icon name="apps" class="q-mr-xs" size="xs" aria-hidden="true" />
            Main Navigation
          </q-item-label>

          <q-item
            v-for="item in mainNavItems"
            :key="item.name"
            clickable
            v-ripple
            :to="item.to"
            active-class="bg-blue-1 text-primary"
            exact
            :aria-current="isActiveRoute(item.to) ? 'page' : undefined"
          >
            <q-item-section avatar>
              <q-icon
                :name="item.icon"
                :color="isActiveRoute(item.to) ? 'primary' : 'grey-7'"
                aria-hidden="true"
              />
            </q-item-section>
            <q-item-section>
              {{ item.label }}
            </q-item-section>
            <q-item-section side v-if="item.badge">
              <q-badge :color="item.badgeColor || 'red'" rounded>
                {{ item.badge }}
              </q-badge>
            </q-item-section>
          </q-item>

          <!-- ═══ DATA REFERENSI ═══ -->
          <template v-if="referensiNavItems.length > 0">
            <q-separator class="q-my-sm" />
            <q-expansion-item
              group="admin-nav-group"
              icon="storage"
              label="DATA REFERENSI"
              header-class="text-uppercase text-grey-7 text-weight-medium"
              expand-icon-class="text-grey-7"
              :default-opened="isGroupActive(referensiNavItems)"
            >
              <q-list>
                <q-item
                  v-for="item in referensiNavItems"
                  :key="item.name"
                  clickable
                  v-ripple
                  :to="item.to"
                  :inset-level="0.3"
                  active-class="bg-blue-1 text-primary"
                  exact
                  :aria-current="isActiveRoute(item.to) ? 'page' : undefined"
                >
                  <q-item-section avatar>
                    <q-icon
                      :name="item.icon"
                      :color="isActiveRoute(item.to) ? 'primary' : 'grey-7'"
                      aria-hidden="true"
                    />
                  </q-item-section>
                  <q-item-section>{{ item.label }}</q-item-section>
                </q-item>
              </q-list>
            </q-expansion-item>
          </template>

          <!-- ═══ MANAJEMEN ujian ═══ -->
          <template v-if="managementNavItems.length > 0">
            <q-separator class="q-my-sm" />
            <!-- <q-expansion-item :key="'mgmt-' + (academicStore.exam_mode || 'off')" group="admin-nav-group" icon="tune"
              label="MANAJEMEN ujian" :disable="!academicStore.isExamModeActive"
              header-class="text-uppercase text-grey-7 text-weight-medium" expand-icon-class="text-grey-7"
              :default-opened="academicStore.isExamModeActive && isGroupActive(managementNavItems)">
              <q-list>
                <q-item v-for="item in managementNavItems" :key="item.name" clickable v-ripple :to="item.to"
                  :inset-level="0.3" active-class="bg-blue-1 text-primary" exact
                  :aria-current="isActiveRoute(item.to) ? 'page' : undefined">
                  <q-item-section avatar>
                    <q-icon :name="item.icon" :color="isActiveRoute(item.to) ? 'primary' : 'grey-7'"
                      aria-hidden="true" />
                  </q-item-section>
                  <q-item-section>{{ item.label }}</q-item-section>
                </q-item>
              </q-list>
            </q-expansion-item> -->
            <div class="relative-position">
              <q-tooltip
                v-if="!academicStore.isExamModeActive"
                anchor="center right"
                self="center left"
                :offset="[10, 10]"
              >
                Aktifkan Mode Ujian terlebih dahulu
              </q-tooltip>
              <q-expansion-item
                :key="'mgmt-' + (academicStore.exam_mode || 'off')"
                group="admin-nav-group"
                icon="tune"
                label="MANAJEMEN ujian"
                :disable="!academicStore.isExamModeActive"
                header-class="text-uppercase text-grey-7 text-weight-medium"
                expand-icon-class="text-grey-7"
                :default-opened="
                  academicStore.isExamModeActive && isGroupActive(managementNavItems)
                "
              >
                <q-list>
                  <q-item
                    v-for="item in managementNavItems"
                    :key="item.name"
                    clickable
                    v-ripple
                    :to="item.to"
                    :inset-level="0.3"
                    active-class="bg-blue-1 text-primary"
                    exact
                    :aria-current="isActiveRoute(item.to) ? 'page' : undefined"
                  >
                    <q-item-section avatar>
                      <q-icon
                        :name="item.icon"
                        :color="isActiveRoute(item.to) ? 'primary' : 'grey-7'"
                        aria-hidden="true"
                      />
                    </q-item-section>
                    <q-item-section>{{ item.label }}</q-item-section>
                  </q-item>
                </q-list>
              </q-expansion-item>
            </div>
          </template>
          <!-- ═══ MONITORING ═══ -->
          <template v-if="monitoringNavItems.length > 0">
            <q-separator class="q-my-sm" />
            <!-- <q-expansion-item :key="'mon-' + (academicStore.exam_mode || 'off')" group="admin-nav-group"
              icon="visibility" label="MONITORING" :disable="!academicStore.isExamModeActive"
              header-class="text-uppercase text-grey-7 text-weight-medium" expand-icon-class="text-grey-7"
              :default-opened="academicStore.isExamModeActive && isGroupActive(monitoringNavItems)">
              <q-list>
                <q-item v-for="item in monitoringNavItems" :key="item.name" clickable v-ripple :to="item.to"
                  :inset-level="0.3" active-class="bg-blue-1 text-primary" exact
                  :aria-current="isActiveRoute(item.to) ? 'page' : undefined">
                  <q-item-section avatar>
                    <q-icon :name="item.icon" :color="isActiveRoute(item.to) ? 'primary' : 'grey-7'"
                      aria-hidden="true" />
                  </q-item-section>
                  <q-item-section>{{ item.label }}</q-item-section>
                </q-item>
              </q-list>
            </q-expansion-item> -->
            <div class="relative-position">
              <q-tooltip
                v-if="!academicStore.isExamModeActive"
                anchor="center right"
                self="center left"
                :offset="[10, 10]"
              >
                Aktifkan Mode Ujian terlebih dahulu
              </q-tooltip>
              <q-expansion-item
                :key="'mon-' + (academicStore.exam_mode || 'off')"
                group="admin-nav-group"
                icon="visibility"
                label="MONITORING"
                :disable="!academicStore.isExamModeActive"
                header-class="text-uppercase text-grey-7 text-weight-medium"
                expand-icon-class="text-grey-7"
                :default-opened="
                  academicStore.isExamModeActive && isGroupActive(monitoringNavItems)
                "
              >
                <q-list>
                  <q-item
                    v-for="item in monitoringNavItems"
                    :key="item.name"
                    clickable
                    v-ripple
                    :to="item.to"
                    :inset-level="0.3"
                    active-class="bg-blue-1 text-primary"
                    exact
                    :aria-current="isActiveRoute(item.to) ? 'page' : undefined"
                  >
                    <q-item-section avatar>
                      <q-icon
                        :name="item.icon"
                        :color="isActiveRoute(item.to) ? 'primary' : 'grey-7'"
                        aria-hidden="true"
                      />
                    </q-item-section>
                    <q-item-section>{{ item.label }}</q-item-section>
                  </q-item>
                </q-list>
              </q-expansion-item>
            </div>
          </template>
        </q-list>
      </q-scroll-area>
    </q-drawer>

    <!-- Page Content -->
    <q-page-container>
      <q-page class="bg-grey-2" id="main-content" role="main">
        <!-- Breadcrumb -->
        <q-toolbar
          class="q-py-xs bg-primary-dark"
          v-if="currentRoute"
          role="navigation"
          aria-label="Breadcrumb"
        >
          <div class="text-caption q-px-md">
            <q-breadcrumbs>
              <q-breadcrumbs-el label="Home" icon="home" :to="{ name: 'admin-dashboard' }" />
              <q-breadcrumbs-el :label="getBreadcrumbLabel" />
            </q-breadcrumbs>
          </div>
          <div class="absolute-bottom q-pa-md">
            <q-btn
              flat
              color="grey-7"
              icon="help"
              label="Bantuan"
              size="sm"
              class="full-width q-mb-xs"
              @click="showHelp"
              aria-label="Help"
            />
          </div>
        </q-toolbar>
        <router-view v-slot="{ Component }">
          <transition
            enter-active-class="animated fadeIn"
            leave-active-class="animated fadeOut"
            mode="out-in"
          >
            <component :is="Component" :key="$route.fullPath" />
          </transition>
        </router-view>
      </q-page>
    </q-page-container>

    <!-- Notification Dialog -->
    <q-dialog v-model="showNotifications" :aria-label="'Notifications'">
      <q-card style="min-width: 350px; max-width: 500px">
        <q-card-section class="row items-center q-pb-none">
          <div class="text-h6">Notifikasi</div>
          <q-space />
          <q-btn icon="close" flat round dense v-close-popup aria-label="Close notifications" />
        </q-card-section>

        <q-list separator>
          <q-item v-for="n in notifications" :key="n.id" clickable>
            <q-item-section avatar>
              <q-icon :name="n.icon" :color="n.color" aria-hidden="true" />
            </q-item-section>
            <q-item-section>
              <q-item-label>{{ n.title }}</q-item-label>
              <q-item-label caption>{{ n.message }}</q-item-label>
            </q-item-section>
            <q-item-section side>
              <q-badge>{{ n.time }}</q-badge>
            </q-item-section>
          </q-item>
        </q-list>
      </q-card>
    </q-dialog>

    <!-- Logout Confirmation Dialog -->
    <q-dialog v-model="showLogoutDialog" :aria-label="'Konfirmasi keluar'">
      <q-card>
        <q-card-section class="row items-center">
          <q-avatar icon="logout" color="primary" text-color="white" aria-hidden="true" />
          <span class="q-ml-sm text-h6">Konfirmasi Keluar</span>
        </q-card-section>

        <q-card-section> Apakah Anda yakin ingin keluar dari panel admin? </q-card-section>

        <q-card-actions align="right">
          <q-btn flat label="Batal" color="grey" v-close-popup aria-label="Batal" />
          <q-btn flat label="Keluar" color="primary" @click="logout" aria-label="Keluar" />
        </q-card-actions>
      </q-card>
    </q-dialog>

    <!-- Footer Global -->
    <q-footer elevated class="bg-grey-2 text-grey-7 q-pa-sm">
      <div class="row items-center justify-between full-width q-px-md text-caption">
        <div><q-icon name="copyright" size="xs" /> 2026 CBT Engine - ujian.pw</div>
        <div>
          <q-icon name="schedule" size="xs" class="q-mr-xs" />
          {{ currentDateTime }}
        </div>
      </div>
    </q-footer>
  </q-layout>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useThemeStore } from '@/stores/theme'
import { useAdminStore } from '@/stores/admin/dashboard'
import { useAcademicStore } from '@/stores/academic'
import { AcademicPeriodService } from '@/services/admin/AcademicPeriodService'
import { useQuasar } from 'quasar'
import SkipLink from '@/components/ui/SkipLink.vue'
import { useKeyboardShortcuts } from '@/composables/ui/useKeyboardShortcuts'
import AppHeader from '@/components/ui/AppHeader.vue'
import { useLayout } from '@/composables/ui/useLayout'
import { useProctorProfile } from '@/composables/proctor/useProctorProfile'

const isGroupActive = (items) => {
  return items.some((item) => isActiveRoute(item.to))
}
// Use layout composable for common logic
const { leftDrawerOpen, toggleDrawer, confirmLogout } = useLayout()
const showLogoutDialog = ref(false)
const showNotifications = ref(false)
const isRefreshing = ref(false)
const currentDateTime = ref('')

const router = useRouter()
const route = useRoute()
const $q = useQuasar()
const authStore = useAuthStore()
const themeStore = useThemeStore()

// Keyboard shortcuts
useKeyboardShortcuts({
  'ctrl+d': () => themeStore.toggleDark(),
  'ctrl+/': () => {
    // Open help
    showHelp()
  },
  'ctrl+1': () => router.push({ name: 'admin-dashboard' }),
  'ctrl+2': () => router.push({ name: 'admin-questions' }),
  'ctrl+q': () => confirmLogout(),
})

// ============================================
// ROLE-AWARE NAVIGATION
// ============================================
const userRole = computed(() => authStore.role || authStore.user?.role || 'ADMIN')
const isProctor = computed(() => userRole.value === 'PROCTOR' || userRole.value === 'TEACHER')
const { fetchProfile, isHomeroomTeacher } = useProctorProfile()
const panelTitle = computed(() => (isProctor.value ? 'CBT Proctor Panel' : 'CBT Admin Panel'))

// Semua item menu dengan metadata roles — item tanpa `roles` = semua bisa akses
// ══════════════════════════════════════════════════════════
// MENU ARRAYS (Reorganisasi — 4 section)
// ══════════════════════════════════════════════════════════

const ALL_MAIN_NAV = [
  {
    name: 'dashboard',
    label: 'Dashboard',
    icon: 'dashboard',
    to: { name: 'admin-dashboard' },
    roles: ['ADMIN', 'SUPER_ADMIN'],
  },
  {
    name: 'proctor-dashboard',
    label: 'Dashboard Proktor',
    icon: 'shield',
    to: { name: 'proctor-dashboard' },
    roles: ['PROCTOR', 'TEACHER'],
  },
]

// ── DATA REFERENSI (setup master data)
const ALL_REFERENSI_NAV = [
  {
    name: 'school-profile',
    label: 'Profil Sekolah',
    icon: 'school',
    to: { name: 'admin-school-profile' },
    roles: ['ADMIN'],
  },
  {
    name: 'academic-periods',
    label: 'Tahun Ajaran',
    icon: 'calendar_month',
    to: { name: 'admin-academic-periods' },
    roles: ['ADMIN'],
  },
  {
    name: 'subjects',
    label: 'Mata Pelajaran',
    icon: 'menu_book',
    to: { name: 'admin-subjects' },
    roles: ['ADMIN'],
  },
  {
    name: 'rooms',
    label: 'Ruang',
    icon: 'meeting_room',
    to: { name: 'admin-rooms' },
    roles: ['ADMIN'],
  },
  {
    name: 'classes',
    label: 'Kelas / Rombel',
    icon: 'class',
    to: { name: 'admin-classes' },
    roles: ['ADMIN'],
  },

  {
    name: 'teachers',
    label: 'Guru & Proctor',
    icon: 'supervisor_account',
    to: { name: 'admin-teachers' },
    roles: ['ADMIN'],
  },

  {
    name: 'students',
    label: 'Siswa',
    icon: 'groups',
    to: { name: 'admin-students' },
    roles: ['ADMIN'],
  },

  {
    name: 'examTypes',
    label: 'Jenis ujian',
    icon: 'assignment',
    to: { name: 'admin-exam-types' },
    roles: ['ADMIN'],
  },
  {
    name: 'lessons',
    label: 'Pembelajaran',
    icon: 'school',
    to: { name: 'admin-lessons' },
    roles: ['ADMIN'],
  },
]

// ── MANAJEMEN ujian (persiapan pelaksanaan ujian)
const ALL_MANAGEMENT_NAV = [
  {
    name: 'buatJadwal',
    label: 'Jadwal ujian',
    icon: 'schedule',
    to: { name: 'admin-exam-management' },
    roles: ['ADMIN', 'SUPER_ADMIN'],
  },
  {
    name: 'participants',
    label: 'Data Peserta',
    icon: 'group',
    to: { name: 'admin-participants' },
    roles: ['ADMIN', 'SUPER_ADMIN'],
  },
  {
    name: 'kelolaSoal',
    label: 'Kelola Soal',
    icon: 'quiz',
    to: { name: 'admin-questions' },
    roles: ['ADMIN', 'SUPER_ADMIN', 'PROCTOR', 'TEACHER'],
  },

  {
    name: 'paymentGates',
    label: 'Payment Gate',
    icon: 'payments',
    to: { name: 'admin-payment-gates' },
    roles: ['ADMIN', 'SUPER_ADMIN'],
  },
  //{ name: 'examCard', label: 'Kartu ujian', icon: 'card_membership', to: { name: 'admin-exam-card' }, roles: ['ADMIN', 'SUPER_ADMIN'] },
  {
    name: 'cetakDokumen',
    label: 'Cetak Dokumen ujian',
    icon: 'print',
    to: { name: 'admin-cetak-dokumen' },
    roles: ['ADMIN', 'SUPER_ADMIN'],
  },
]

// ── MONITORING (runtime pelaksanaan ujian + proctor tools)
const ALL_MONITORING_NAV = [
  {
    name: 'sessions',
    label: 'Sesi ujian',
    icon: 'event',
    to: { name: 'admin-sessions' },
    roles: ['ADMIN', 'SUPER_ADMIN', 'PROCTOR', 'TEACHER'],
  },
  {
    name: 'tokenujian',
    label: 'Token ujian',
    icon: 'vpn_key',
    to: { name: 'admin-token-display' },
    roles: ['ADMIN', 'SUPER_ADMIN', 'PROCTOR', 'TEACHER'],
  },
  {
    name: 'makeup',
    label: 'ujian Susulan',
    icon: 'event_repeat',
    to: { name: 'admin-makeup' },
    roles: ['ADMIN', 'SUPER_ADMIN'],
  },
  {
    name: 'proctor-unlock',
    label: 'Buka Blok ujian',
    icon: 'lock_open',
    to: { name: 'proctor-unlock' },
    roles: ['ADMIN', 'SUPER_ADMIN', 'PROCTOR', 'TEACHER'],
  },
  {
    name: 'proctor-tunggakan',
    label: 'Tunggakan',
    icon: 'payments',
    to: { name: 'proctor-tunggakan' },
    roles: ['ADMIN', 'SUPER_ADMIN', 'PROCTOR', 'TEACHER'],
    onlyHomeroomForRoles: ['PROCTOR', 'TEACHER'],
  },
  {
    name: 'proctor-peserta-kelas',
    label: 'Peserta ujian Kelas',
    icon: 'groups',
    to: { name: 'proctor-peserta-kelas' },
    roles: ['ADMIN', 'SUPER_ADMIN', 'PROCTOR', 'TEACHER'],
    onlyHomeroomForRoles: ['PROCTOR', 'TEACHER'],
  },
]

const filterItems = (items) =>
  items.filter((i) => {
    if (i.roles && !i.roles.includes(userRole.value)) return false
    if (i.onlyHomeroomForRoles && i.onlyHomeroomForRoles.includes(userRole.value)) {
      if (!isHomeroomTeacher.value) return false
    }
    return true
  })

const mainNavItems = computed(() => filterItems(ALL_MAIN_NAV))
const referensiNavItems = computed(() => filterItems(ALL_REFERENSI_NAV))
const managementNavItems = computed(() => filterItems(ALL_MANAGEMENT_NAV))
const monitoringNavItems = computed(() => {
  let items = filterItems(ALL_MONITORING_NAV)
  // 'makeup' (ujian Susulan) hanya muncul di mode UTS/UAS
  if (!academicStore.isMainExamMode) {
    items = items.filter((i) => i.name !== 'makeup')
  }
  return items
})

// ── Stats dari admin dashboard store (reactive)
const adminStore = useAdminStore()
const academicStore = useAcademicStore()

// ── Guard: Tendang user ke Dashboard jika Mode ujian dimatikan
watch(
  () => academicStore.exam_mode,
  (newMode) => {
    if (!newMode) {
      const path = route.path
      // Daftar prefix path yang dilarang saat mode ujian mati
      const restrictedPrefixes = [
        '/admin/participants',
        '/admin/kartu-ujian',
        '/admin/cetak-dokumen',
        '/admin/manajemen-ujian',
        '/admin/questions',
        '/admin/payment-gates',
        '/admin/sessions',
        '/admin/token-ujian',
        '/admin/makeup',
        '/proctor',
      ]
      if (restrictedPrefixes.some((p) => path.startsWith(p))) {
        router.push({ name: 'admin-dashboard' })
        $q.notify({
          type: 'warning',
          message: 'Mode ujian dimatikan. Anda dialihkan ke Dashboard.',
        })
      }
    }
  },
  { immediate: true },
)

const stats = computed(() => {
  if (isProctor.value) {
    return { totalQuestions: 0, totalParticipants: 0 }
  }
  // Fallback ke 0 kalau field belum ada di store
  return {
    totalQuestions: adminStore.stats?.totalQuestions ?? 0,
    totalParticipants: adminStore.stats?.totalParticipants ?? 0,
  }
})

const currentRoute = computed(() => route)
const getBreadcrumbLabel = computed(() => {
  const meta = route.meta
  if (meta && meta.breadcrumb) return meta.breadcrumb
  const nameMap = {
    'admin-dashboard': 'Dashboard',
    'admin-sync': 'Sync SIAKAD',
    'admin-sessions': 'Sesi ujian',
    'admin-questions': 'Kelola Soal',
    'admin-participants': 'Data Peserta',
    'admin-archive': 'Archive Semester',
    'admin-cetak-dokumen': 'Cetak Dokumen ujian',
    'admin-cetak-kartu-ujian': 'Kartu ujian',
    'admin-rooms': 'Ruang ujian',
  }
  return nameMap[route.name] || route.name || 'Page'
})

const isActiveRoute = (to) => {
  if (!to || !to.name) return false
  return route.name === to.name
}

const notifications = ref([
  {
    id: 1,
    icon: 'warning',
    color: 'orange',
    title: 'ujian Akan Berakhir',
    message: 'Sesi ujian akan berakhir dalam 30 menit',
    time: '5m ago',
  },
  {
    id: 2,
    icon: 'check_circle',
    color: 'green',
    title: 'Sinkronisasi Berhasil',
    message: 'Data mahasiswa berhasil disinkronkan',
    time: '1h ago',
  },
  {
    id: 3,
    icon: 'error',
    color: 'red',
    title: 'Gagal Mengupload Soal',
    message: 'Terjadi kesalahan pada file soal',
    time: '2h ago',
  },
])

// const toggleLeftDrawer = () => {
//   leftDrawerOpen.value = !leftDrawerOpen.value
// }

const logout = () => {
  showLogoutDialog.value = false
  authStore.logout()
  router.push({ name: 'admin-login' })
}

const refreshData = async () => {
  isRefreshing.value = true
  try {
    await adminStore.fetchDashboardStats()
    $q.notify({
      type: 'positive',
      message: 'Data berhasil di-refresh',
      position: 'top-right',
      timeout: 3000,
    })
  } catch (error) {
    $q.notify({
      type: 'negative',
      message: 'Gagal refresh data: ' + (error.message || 'Unknown error'),
      position: 'top-right',
      timeout: 3000,
    })
  } finally {
    isRefreshing.value = false
  }
}

const showHelp = () => {
  $q.dialog({
    title: 'Bantuan',
    message:
      'Untuk bantuan lebih lanjut, hubungi administrator sistem.\n\nShortcuts:\nCtrl+D: Toggle Dark Mode\nCtrl+1: Dashboard\nCtrl+2: Kelola Soal\nCtrl+Q: Logout',
    persistent: true,
    ok: 'OK',
  })
}

let intervalId = null
const updateDateTime = () => {
  const now = new Date()
  currentDateTime.value = now.toLocaleString('id-ID', {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

const loadStats = async () => {
  if (isProctor.value) return
  try {
    await adminStore.fetchDashboardStats()
  } catch (error) {
    console.warn('[AdminLayout] load stats failed:', error.message)
  }
}
const isManagementExpanded = ref(false)
const isMonitoringExpanded = ref(false)

// ✅ Sinkronisasi Academic Context — Watch user + retry
const _syncAcademicFromDB = async () => {
  const role = authStore.user?.role
  if (!['ADMIN', 'SUPER_ADMIN'].includes(role)) {
    // console.log('[Academic Sync] Skip — role:', role)
    return
  }
  try {
    const res = await AcademicPeriodService.list()
    const list = res?.data?.data || []
    const active = list.find((p) => p.is_active === true)
    // console.log('[Academic Sync] DB active:', active, '| Store:', academicStore.academic_year, academicStore.semester)
    // SOFT SYNC: Hanya paksa update jika di UI belum ada tahun ajaran yang dipilih,
    // atau jika tahun ajaran yang dipilih di UI ternyata sudah dihapus dari DB.
    const isValidChoice = list.some(
      (p) =>
        p.academic_year === academicStore.academic_year && p.semester === academicStore.semester,
    )

    if (active && !isValidChoice) {
      academicStore.setPeriod(active.academic_year, active.semester, active.id)
      // console.log('[Academic Sync] Forced to DB active (UI choice was invalid):', active.academic_year)
    } else {
      console.log('[Academic Sync] UI choice is valid, respecting user selection.')
    }
  } catch (err) {
    console.warn('[Academic Sync] Failed:', err.message)
  }
}

watch(
  () => authStore.user?.role,
  (role) => {
    if (role) _syncAcademicFromDB()
  },
  { immediate: true },
)

// Fallback timer — kalau auth belum siap saat mount
setTimeout(_syncAcademicFromDB, 1500)

onMounted(async () => {
  // Buka menu jika route saat ini ada di dalamnya
  isManagementExpanded.value = isGroupActive(managementNavItems.value)
  isMonitoringExpanded.value = isGroupActive(monitoringNavItems.value)

  // ✅ Sinkronisasi Academic Context dari DB (jika role ADMIN)
  const role = authStore.user?.role
  if (['ADMIN', 'SUPER_ADMIN'].includes(role)) {
    try {
      const res = await AcademicPeriodService.list()
      const active = (res?.data?.data || []).find((p) => p.is_active)
      if (
        active &&
        (academicStore.academic_year !== active.academic_year ||
          academicStore.semester !== active.semester)
      ) {
        academicStore.setPeriod(active.academic_year, active.semester)
      }
    } catch (e) {
      /* silent — jangan ganggu UX kalau endpoint belum siap */
      console.log(`AdminLayout...,${e}`)
    }
  }

  updateDateTime()
  intervalId = setInterval(updateDateTime, 60000)
  loadStats()
  // Initialize theme
  themeStore.initTheme()
  // Focus management: after route change, focus main content
  if (route.meta && route.meta.focusOnMount) {
    const main = document.getElementById('main-content')
    if (main) setTimeout(() => main.focus(), 100)
  }
  if (isProctor.value) {
    fetchProfile()
  }
})

onUnmounted(() => {
  if (intervalId) clearInterval(intervalId)
})
</script>

<style lang="scss" scoped>
.admin-layout {
  .bg-primary-dark {
    background: rgba(0, 0, 0, 0.1);
  }

  .q-drawer {
    .q-item {
      border-radius: 4px;
      margin: 2px 8px;

      &--active {
        background: rgba(25, 118, 210, 0.08);

        .q-item__section--avatar .q-icon {
          color: $primary;
        }
      }

      &:hover {
        background: rgba(0, 0, 0, 0.03);
      }
    }
  }

  .q-drawer__content {
    display: flex;
    flex-direction: column;
  }

  // Responsive: adjust padding and font sizes on mobile
  @media (max-width: 600px) {
    .q-toolbar-title {
      font-size: 16px;

      .text-h6 {
        font-size: 16px;
      }
    }

    .q-drawer {
      width: 280px !important;
    }

    .q-page {
      padding: 12px !important;
    }

    .q-toolbar {
      padding: 0 8px;
    }
  }

  // Touch targets for mobile
  .q-btn {
    min-height: 44px;
    min-width: 44px;
  }
}

// Dark mode overrides (will be applied via body class)
body.dark-mode {
  .admin-layout {
    .bg-primary {
      background-color: #1e1e1e !important;
    }

    .bg-primary-dark {
      background-color: #2a2a2a !important;
    }

    .bg-grey-1 {
      background-color: #2d2d2d !important;
    }

    .bg-grey-2 {
      background-color: #1a1a1a !important;
    }

    .text-white {
      color: #e0e0e0 !important;
    }

    .text-grey-7 {
      color: #b0b0b0 !important;
    }

    .bg-blue-1 {
      background-color: #1a3a5c !important;
    }

    .bg-green-1 {
      background-color: #1a4a3a !important;
    }

    .q-item {
      color: #e0e0e0;
    }

    .q-item--active {
      background: rgba(66, 165, 245, 0.15) !important;
    }

    .q-card {
      background-color: #2d2d2d;
      border-color: #444;
    }

    .q-drawer {
      border-right: 1px solid #444;
    }

    .q-separator {
      background: #444;
    }
  }
}

// Animation
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.3s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

// Focus styles for accessibility
:focus-visible {
  outline: 2px solid var(--q-primary);
  outline-offset: 2px;
}

// Skip link hidden by default
.skip-link {
  position: fixed;
  top: -999px;
  left: 50%;
  transform: translateX(-50%);
  background: var(--q-primary);
  color: white;
  padding: 8px 16px;
  z-index: 9999;
  border-radius: 0 0 4px 4px;
  opacity: 0;
  transition:
    top 0.2s,
    opacity 0.2s;

  &:focus {
    top: 0;
    opacity: 1;
  }
}
</style>
