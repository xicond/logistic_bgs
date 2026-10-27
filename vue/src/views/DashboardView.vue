<template>
  <div class="dashboard-layout">
    <!-- Left Sidebar Navigation (Desktop >= 768px / md) -->
    <aside v-if="!isMobile" class="dashboard-sidebar glass-panel" :class="{ 'is-collapsed': isCollapse }">
      <div class="sidebar-header">
        <div class="brand">
          <div class="logo-badge-small">
            <el-icon :size="20">
              <Van />
            </el-icon>
          </div>
          <span v-show="!isCollapse" class="brand-name">Logistic <span class="gradient-text">BGS</span></span>
        </div>
      </div>

      <el-menu :default-active="activeTab" class="sidebar-menu" :collapse="isCollapse" :collapse-transition="false"
        :default-openeds="['admin', 'master', 'transactions']" @select="handleMenuSelect">
        <el-menu-item index="dashboard">
          <el-icon>
            <HomeFilled />
          </el-icon>
          <template #title><span>Dashboard</span></template>
        </el-menu-item>

        <!-- Settings Group Submenu -->
        <el-sub-menu index="admin">
          <template #title>
            <el-icon class="sub-menu-main-icon">
              <Setting />
            </el-icon>
            <span>Settings</span>
          </template>
          <el-menu-item v-if="canAccessUserManagement" index="users">
            <el-icon>
              <User />
            </el-icon>
            <template #title><span>User Management</span></template>
          </el-menu-item>
          <el-menu-item v-if="canAccessRbac" index="rbac">
            <el-icon>
              <Key />
            </el-icon>
            <template #title><span>Role & Permissions</span></template>
          </el-menu-item>
          <el-menu-item index="profile">
            <el-icon>
              <Avatar />
            </el-icon>
            <template #title><span>Profile</span></template>
          </el-menu-item>

        </el-sub-menu>

        <!-- Master Data Group Submenu -->
        <el-sub-menu v-if="canAccessMaster" index="master">
          <template #title>
            <el-icon class="sub-menu-main-icon">
              <Management />
            </el-icon>
            <span>Master</span>
          </template>
          <el-menu-item v-if="canAccessClient" index="clients">
            <el-icon>
              <OfficeBuilding />
            </el-icon>
            <template #title><span>Client</span></template>
          </el-menu-item>
          <el-menu-item v-if="canAccessQuotation" index="quotations">
            <el-icon>
              <Memo />
            </el-icon>
            <template #title><span>Quotations</span></template>
          </el-menu-item>
        </el-sub-menu>

        <!-- Transactions Group Submenu -->
        <el-sub-menu v-if="canAccessTransactions" index="transactions">
          <template #title>
            <el-icon class="sub-menu-main-icon">
              <Operation />
            </el-icon>
            <span>Transactions</span>
          </template>
          <el-menu-item v-if="canAccessActivity" index="activities">
            <el-icon>
              <List />
            </el-icon>
            <template #title><span>Cargo Activities</span></template>
          </el-menu-item>
          <el-menu-item v-if="canAccessProforma" index="proforma">
            <el-icon>
              <DocumentChecked />
            </el-icon>
            <template #title><span>Proforma Invoice</span></template>
          </el-menu-item>
          <el-menu-item v-if="canAccessInvoice" index="invoices">
            <el-icon>
              <Tickets />
            </el-icon>
            <template #title><span>Invoices</span></template>
          </el-menu-item>
        </el-sub-menu>

        <el-menu-item v-if="isAdmin" index="diagnostics">
          <el-icon>
            <Odometer />
          </el-icon>
          <template #title><span>Diagnostics</span></template>
        </el-menu-item>

      </el-menu>
    </aside>

    <!-- Mobile Navigation Drawer (< 768px / md) -->
    <el-drawer v-if="isMobile" v-model="mobileDrawerOpen" direction="ltr" size="280px" :with-header="false"
      class="mobile-nav-drawer">
      <div class="mobile-drawer-content">
        <div class="sidebar-header">
          <div class="brand">
            <div class="logo-badge-small">
              <el-icon :size="20">
                <Van />
              </el-icon>
            </div>
            <span class="brand-name">Logistic <span class="gradient-text">BGS</span></span>
          </div>
          <el-button class="collapse-toggle-btn drawer-fold-btn" text title="Close navigation"
            @click="mobileDrawerOpen = false">
            <el-icon :size="18">
              <Fold />
            </el-icon>
          </el-button>
        </div>

        <el-menu :default-active="activeTab" class="sidebar-menu" :default-openeds="['admin', 'master', 'transactions']"
          @select="handleMenuSelect">
          <el-menu-item index="dashboard">
            <el-icon>
              <Odometer />
            </el-icon>
            <template #title><span>Dashboard</span></template>
          </el-menu-item>

          <el-sub-menu v-if="canAccessAdmin" index="admin">
            <template #title>
              <el-icon class="sub-menu-main-icon">
                <Setting />
              </el-icon>
              <span>Admin</span>
            </template>
            <el-menu-item v-if="canAccessUserManagement" index="users">
              <el-icon>
                <User />
              </el-icon>
              <template #title><span>User Management</span></template>
            </el-menu-item>
            <el-menu-item v-if="canAccessRbac" index="rbac">
              <el-icon>
                <Key />
              </el-icon>
              <template #title><span>Role & Permissions</span></template>
            </el-menu-item>
          </el-sub-menu>

          <el-sub-menu v-if="canAccessMaster" index="master">
            <template #title>
              <el-icon class="sub-menu-main-icon">
                <Management />
              </el-icon>
              <span>Master</span>
            </template>
            <el-menu-item v-if="canAccessClient" index="clients">
              <el-icon>
                <UserFilled />
              </el-icon>
              <template #title><span>Client</span></template>
            </el-menu-item>
            <el-menu-item v-if="canAccessQuotation" index="quotations">
              <el-icon>
                <Tickets />
              </el-icon>
              <template #title><span>Quotations</span></template>
            </el-menu-item>
          </el-sub-menu>

          <el-sub-menu v-if="canAccessTransactions" index="transactions">
            <template #title>
              <el-icon class="sub-menu-main-icon">
                <Operation />
              </el-icon>
              <span>Transactions</span>
            </template>
            <el-menu-item v-if="canAccessActivity" index="activities">
              <el-icon>
                <Document />
              </el-icon>
              <template #title><span>Cargo Activities</span></template>
            </el-menu-item>
            <el-menu-item v-if="canAccessProforma" index="proforma">
              <el-icon>
                <DocumentChecked />
              </el-icon>
              <template #title><span>Proforma Invoice</span></template>
            </el-menu-item>
            <el-menu-item v-if="canAccessInvoice" index="invoices">
              <el-icon>
                <Tickets />
              </el-icon>
              <template #title><span>Invoices</span></template>
            </el-menu-item>
          </el-sub-menu>

        <el-menu-item v-if="isAdmin" index="diagnostics">
            <el-icon>
              <Connection />
            </el-icon>
            <template #title><span>Diagnostics</span></template>
          </el-menu-item>

        </el-menu>
      </div>
    </el-drawer>

    <!-- Main Workspace Area -->
    <div class="dashboard-main">
      <!-- Top Header Bar -->
      <header class="top-nav glass-panel">
        <div class="header-left">
          <el-button class="collapse-toggle-btn" text @click="toggleSidebar">
            <el-icon :size="18">
              <Expand v-if="isMobile ? !mobileDrawerOpen : isCollapse" />
              <Fold v-else />
            </el-icon>
          </el-button>
          <el-breadcrumb separator="/" class="header-breadcrumb">
            <template v-if="activeTab === 'dashboard'">
              <el-breadcrumb-item>Dashboard</el-breadcrumb-item>
            </template>
            <template v-else>
              <el-breadcrumb-item
                v-if="!isSmallMobile && (activeTab === 'users' || activeTab === 'rbac')">Settings</el-breadcrumb-item>
              <el-breadcrumb-item
                v-else-if="!isSmallMobile && (activeTab === 'clients' || activeTab === 'quotations')">Master</el-breadcrumb-item>
              <el-breadcrumb-item
                v-else-if="!isSmallMobile && (activeTab === 'activities' || activeTab === 'proforma' || activeTab === 'invoices')">Transactions</el-breadcrumb-item>
              <el-breadcrumb-item>{{ activeTabLabel }}</el-breadcrumb-item>
            </template>
          </el-breadcrumb>
        </div>

        <div class="nav-right">
          <!-- Theme Mode Switcher -->
          <el-dropdown trigger="click" @command="handleThemeCommand">
            <el-button plain size="small" class="theme-btn">
              <el-icon v-if="themeStore.mode === 'light'">
                <Sunny />
              </el-icon>
              <el-icon v-else-if="themeStore.mode === 'dark'">
                <Moon />
              </el-icon>
              <el-icon v-else>
                <Monitor />
              </el-icon>
              <span v-if="!isSmallMobile" class="theme-text">{{ themeLabel }}</span>
            </el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="light">
                  <el-icon>
                    <Sunny />
                  </el-icon> Light Theme
                </el-dropdown-item>
                <el-dropdown-item command="dark">
                  <el-icon>
                    <Moon />
                  </el-icon> Dark Theme
                </el-dropdown-item>
                <el-dropdown-item command="auto">
                  <el-icon>
                    <Monitor />
                  </el-icon> System Default
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>

          <div class="user-pill">
            <el-avatar :size="isSmallMobile ? 28 : 32" class="user-avatar">
              {{ userInitials }}
            </el-avatar>
            <div v-if="!isSmallMobile" class="user-details">
              <span class="user-name">{{ authStore.user?.full_name || authStore.user?.username }}</span>
              <span class="user-role">{{ authStore.user?.role?.toUpperCase() }}</span>
            </div>
          </div>

          <el-button type="danger" plain size="small" class="logout-btn" @click="handleLogout">
            <el-icon>
              <SwitchButton />
            </el-icon>
            <span v-if="!isSmallMobile">Sign Out</span>
          </el-button>
        </div>
      </header>

      <!-- Main Content Container -->
      <main class="dashboard-content">
        <!-- Overview / Dashboard Tab -->
        <section v-if="activeTab === 'dashboard'" class="tab-section">
          <div class="welcome-card glass-panel">
            <div class="welcome-text">
              <h2>Welcome back, <span class="gradient-text">{{ authStore.user?.full_name || authStore.user?.username
              }}</span>!</h2>
            </div>
            <div class="welcome-badge">
              <el-tag type="success" effect="dark" round>
                <el-icon class="pulse-icon">
                  <CircleCheck />
                </el-icon>
                Authenticated & Active
              </el-tag>
            </div>
          </div>

          <div class="grid-cards">
            <!-- Profile Quick Card -->
            <div class="dashboard-card glass-panel">
              <div class="card-header">
                <div class="card-icon blue">
                  <el-icon :size="20">
                    <User />
                  </el-icon>
                </div>
                <h3>User Profile</h3>
              </div>
              <div class="card-body">
                <div class="info-row">
                  <span class="label">Username</span>
                  <span class="value font-mono">{{ authStore.user?.username }}</span>
                </div>
                <div class="info-row">
                  <span class="label">Role Access</span>
                  <span class="value">
                    <el-tag size="small" effect="plain">{{ authStore.user?.role }}</el-tag>
                  </span>
                </div>
              </div>
            </div>

            <!-- Health Status Card -->
            <div class="dashboard-card glass-panel">
              <div class="card-header">
                <div class="card-icon cyan">
                  <el-icon :size="20">
                    <Connection />
                  </el-icon>
                </div>
                <h3>Gateway Status</h3>
              </div>
              <div class="card-body">
                <div class="ping-status-box" :class="{ 'is-ok': pingStatus === 'pong' }">
                  <div class="ping-label">Server Response:</div>
                  <div class="ping-val font-mono">{{ pingStatus || 'Not tested yet' }}</div>
                  <div v-if="pingLatency !== null" class="ping-latency">
                    Latency: {{ pingLatency }}ms
                  </div>
                </div>
                <div class="token-actions">
                  <el-button type="success" plain :loading="pingLoading" @click="runPingTest">
                    <el-icon>
                      <Lightning />
                    </el-icon>
                    Trigger Ping Check
                  </el-button>
                </div>
              </div>
            </div>
          </div>
        </section>

        <!-- Users Tab -->
        <section v-else-if="activeTab === 'users' && canAccessUserManagement" class="tab-section">
          <UserManagement />
        </section>

        <!-- Clients Tab -->
        <section v-else-if="activeTab === 'clients' && canAccessClient" class="tab-section">
          <ClientManagement />
        </section>

        <!-- RBAC Tab -->
        <section v-else-if="activeTab === 'rbac' && canAccessRbac" class="tab-section">
          <RbacManagement />
        </section>

        <!-- Cargo Activities Tab -->
        <section v-else-if="activeTab === 'activities' && canAccessActivity" class="tab-section">
          <ActivityManagement />
        </section>

        <!-- Quotations Tab -->
        <section v-else-if="activeTab === 'quotations' && canAccessQuotation" class="tab-section">
          <QuotationManagement />
        </section>

        <!-- Proforma Invoice Tab -->
        <section v-else-if="activeTab === 'proforma' && canAccessProforma" class="tab-section">
          <ProformaInvoice :initial-client-id="proformaRouteQuery.clientId"
            :initial-client-name="proformaRouteQuery.clientName" :initial-start="proformaRouteQuery.start"
            :initial-due="proformaRouteQuery.due" />
        </section>

        <!-- Invoices Tab -->
        <section v-else-if="activeTab === 'invoices' && canAccessInvoice" class="tab-section">
          <InvoiceManagement />
        </section>


        <!-- Diagnostics Tab -->
        <section v-else-if="activeTab === 'diagnostics'" class="tab-section">
          <div class="grid-cards two-col">
            <div class="dashboard-card glass-panel">
              <div class="card-header">
                <div class="card-icon cyan">
                  <el-icon :size="20">
                    <Connection />
                  </el-icon>
                </div>
                <h3>Gateway Ping Latency Test</h3>
              </div>
              <div class="card-body">
                <p class="description-text">Tests roundtrip HTTP latency to <code class="success">/ping</code> Endpoint.
                </p>
                <div class="ping-status-box" :class="{ 'is-ok': pingStatus === 'pong' }">
                  <div class="ping-label">Server Response:</div>
                  <div class="ping-val font-mono">{{ pingStatus || 'Not tested' }}</div>
                  <div v-if="pingLatency !== null" class="ping-latency">
                    Roundtrip Latency: {{ pingLatency }}ms
                  </div>
                </div>
                <div class="token-actions">
                  <el-button type="success" :loading="pingLoading" @click="runPingTest">
                    <el-icon>
                      <Lightning />
                    </el-icon>
                    Run Ping Test
                  </el-button>
                </div>
              </div>
            </div>

            <div class="dashboard-card glass-panel">
              <div class="card-header">
                <div class="card-icon blue">
                  <el-icon :size="20">
                    <Monitor />
                  </el-icon>
                </div>
                <h3>Go Runtime & Profiling</h3>
              </div>
              <div class="card-body">
                <p class="description-text">
                  Built-in <code>net/http/pprof</code> development endpoints on Gin Gonic:
                </p>
                <ul class="pprof-list">
                  <li><a href="/api/debug/pprof/" target="_blank">/api/debug/pprof/ (Index)</a></li>
                  <li><a href="/api/debug/pprof/heap" target="_blank">/api/debug/pprof/heap (Heap Profile)</a></li>
                  <li><a href="/api/debug/pprof/goroutine" target="_blank">/api/debug/pprof/goroutine (Goroutines)</a></li>
                  <li><a href="/api/debug/pprof/allocs" target="_blank">/api/debug/pprof/allocs (Memory Allocations)</a></li>
                </ul>
              </div>
            </div>
          </div>
        </section>

        <!-- Profile Tab -->
        <section v-else-if="activeTab === 'profile'" class="tab-section">
          <div class="grid-cards two-col">
            <div class="dashboard-card glass-panel">
              <div class="card-header">
                <div class="card-icon blue">
                  <el-icon :size="20">
                    <User />
                  </el-icon>
                </div>
                <h3>Edit Account Details</h3>
              </div>
              <div class="card-body">
                <el-form label-position="top">
                  <el-form-item label="Username">
                    <el-input :model-value="authStore.user?.username" disabled />
                  </el-form-item>
                  <el-form-item label="Full Name">
                    <el-input v-model="editForm.fullName" placeholder="Enter full name" />
                  </el-form-item>
                  <div class="token-actions">
                    <el-button type="primary" :loading="updateLoading" @click="handleUpdateProfile">
                      Save Changes
                    </el-button>
                  </div>
                </el-form>
              </div>
            </div>

            <div class="dashboard-card glass-panel">
              <div class="card-header">
                <div class="card-icon purple">
                  <el-icon :size="20">
                    <Lock />
                  </el-icon>
                </div>
                <h3>Change Password</h3>
              </div>
              <div class="card-body">
                <el-form label-position="top">
                  <el-form-item label="Current Password">
                    <el-input v-model="passwordForm.oldPassword" type="password" show-password
                      placeholder="Enter current password" />
                  </el-form-item>
                  <el-form-item label="New Password">
                    <el-input v-model="passwordForm.newPassword" type="password" show-password
                      placeholder="Enter new password (min. 6 chars)" />
                  </el-form-item>
                  <el-form-item label="Confirm New Password">
                    <el-input v-model="passwordForm.confirmPassword" type="password" show-password
                      placeholder="Re-enter new password" />
                  </el-form-item>
                  <div class="token-actions">
                    <el-button type="warning" :loading="passwordLoading" @click="handleChangePassword">
                      <el-icon>
                        <Lock />
                      </el-icon>
                      Update Password
                    </el-button>
                  </div>
                </el-form>
              </div>
            </div>
          </div>
        </section>
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, reactive, onMounted, onUnmounted, watch, defineAsyncComponent } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useThemeStore, type ThemeMode } from '@/stores/theme'
import { authService, systemService } from '@/services'

const ClientManagement = defineAsyncComponent(() => import('@/components/ClientManagement.vue'))
const RbacManagement = defineAsyncComponent(() => import('@/components/RbacManagement.vue'))
const UserManagement = defineAsyncComponent(() => import('@/components/UserManagement.vue'))
const ActivityManagement = defineAsyncComponent(() => import('@/components/ActivityManagement.vue'))
const QuotationManagement = defineAsyncComponent(() => import('@/components/QuotationManagement.vue'))
const ProformaInvoice = defineAsyncComponent(() => import('@/components/ProformaInvoice.vue'))
const InvoiceManagement = defineAsyncComponent(() => import('@/components/InvoiceManagement.vue'))
import axios from 'axios'
import { useResponsive } from '@/composables/useResponsive'
import { usePermissions } from '@/composables/usePermissions'
import { ElMessage } from 'element-plus'
import {
  Van,
  User,
  List,
  Memo,
  Avatar,
  UserFilled,
  OfficeBuilding,
  Key,
  SwitchButton,
  CircleCheck,
  Connection,
  Lightning,
  Lock,
  Monitor,
  Sunny,
  Moon,
  Management,
  Operation,
  Expand,
  Fold,
  Document,
  HomeFilled,
  Tickets,
  Odometer,
  DocumentChecked,
  Setting,
} from '@element-plus/icons-vue'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const themeStore = useThemeStore()
const { isMobile, isSmallMobile } = useResponsive()
const {
  canAccessAdmin,
  canAccessMaster,
  canAccessTransactions,
  canAccessUserManagement,
  canAccessClient,
  canAccessRbac,
  canAccessActivity,
  canAccessQuotation,
  canAccessProforma,
  canAccessInvoice,
  isAdmin,
} = usePermissions()

const isCollapse = ref(false)
const mobileDrawerOpen = ref(false)

const toggleSidebar = () => {
  if (isMobile.value) {
    mobileDrawerOpen.value = !mobileDrawerOpen.value
  } else {
    isCollapse.value = !isCollapse.value
  }
}

watch(isMobile, (mobile) => {
  if (!mobile) {
    mobileDrawerOpen.value = false
  }
})

const validTabs = ['dashboard', 'users', 'clients', 'rbac', 'activities', 'quotations', 'proforma', 'invoices', 'diagnostics', 'profile'] as const
type DashboardTab = (typeof validTabs)[number]

const isTabAuthorized = (tab: string): boolean => {
  if (tab === 'users') return canAccessUserManagement.value
  if (tab === 'clients') return canAccessClient.value
  if (tab === 'rbac') return canAccessRbac.value
  if (tab === 'activities') return canAccessActivity.value
  if (tab === 'quotations') return canAccessQuotation.value
  if (tab === 'proforma') return canAccessProforma.value
  if (tab === 'invoices') return canAccessInvoice.value
  if (tab === 'diagnostics') return isAdmin.value
  return true
}

const proformaRouteQuery = computed(() => ({
  clientId: route.query.client_id ? Number(route.query.client_id) : null,
  clientName: (route.query.client as string) || (route.query.client_name as string) || '',
  start: (route.query.start as string) || (route.query.start_date as string) || '',
  due: (route.query.due as string) || (route.query.due_date as string) || '',
}))

const activeTab = computed<DashboardTab>(() => {
  const pathPart = route.path.replace(/^\//, '').split('/')[0]?.toLowerCase()
  if (pathPart && (validTabs as readonly string[]).includes(pathPart) && isTabAuthorized(pathPart)) {
    return pathPart as DashboardTab
  }
  return 'dashboard'
})

watch(
  () => route.path,
  (newPath) => {
    if (newPath) {
      const pathPart = newPath.replace(/^\//, '').split('/')[0]?.toLowerCase()
      if (pathPart && (!(validTabs as readonly string[]).includes(pathPart) || !isTabAuthorized(pathPart))) {
        router.replace('/dashboard')
      }
    }
  },
  { immediate: true }
)

const activeTabLabel = computed(() => {
  switch (activeTab.value) {
    case 'dashboard':
      return 'Dashboard'
    case 'users':
      return 'User Management'
    case 'clients':
      return 'Client'
    case 'rbac':
      return 'Role & Permissions'
    case 'activities':
      return 'Cargo Activities'
    case 'quotations':
      return 'Quotations'
    case 'proforma':
      return 'Proforma Invoice'
    case 'invoices':
      return 'Invoices'
    case 'diagnostics':
      return 'Diagnostics'
    case 'profile':
      return 'Profile'
    default:
      return activeTab.value
  }
})
const pingLoading = ref(false)
const updateLoading = ref(false)
const passwordLoading = ref(false)
const pingStatus = ref<string | null>(null)
const pingLatency = ref<number | null>(null)

const passwordForm = reactive({
  oldPassword: '',
  newPassword: '',
  confirmPassword: '',
})

const themeLabel = computed(() => {
  switch (themeStore.mode) {
    case 'light':
      return 'Light'
    case 'dark':
      return 'Dark'
    default:
      return 'Auto'
  }
})

function handleThemeCommand(command: string) {
  themeStore.setMode(command as ThemeMode)
  // ElMessage.info(`Theme set to ${command === 'auto' ? 'System Default' : command.toUpperCase()}`)
}

const editForm = reactive({
  fullName: '',
})

function handleMenuSelect(index: string) {
  if (isMobile.value) {
    mobileDrawerOpen.value = false
  }
  const targetPath = index === 'dashboard' ? '/dashboard' : `/${index}`
  if (route.path !== targetPath) {
    router.push(targetPath)
  }
}

const userInitials = computed(() => {
  const name = authStore.user?.full_name || authStore.user?.username || 'U'
  return name.slice(0, 2).toUpperCase()
})

async function handleLogout() {
  await authStore.logout()
  ElMessage.success('Signed out successfully')
  router.push('/login')
}

let pingAbortController: AbortController | null = null

async function runPingTest() {
  if (pingAbortController) {
    pingAbortController.abort()
  }
  pingAbortController = new AbortController()
  const controller = pingAbortController

  pingLoading.value = true
  const start = performance.now()
  try {
    const res = await systemService.ping(controller.signal)
    pingLatency.value = Math.round(performance.now() - start)
    pingStatus.value = res.message
    ElMessage.success(`Ping response: ${res.message} (${pingLatency.value}ms)`)
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    pingStatus.value = 'Failed'
    ElMessage.error('Ping check failed')
  } finally {
    if (pingAbortController === controller) {
      pingLoading.value = false
    }
  }
}

async function handleUpdateProfile() {
  updateLoading.value = true
  try {
    const res = await authService.updateProfile({
      full_name: editForm.fullName,
    })
    authStore.user = res.data || null
    ElMessage.success('Profile updated successfully')
  } catch (err: unknown) {
    const message = axios.isAxiosError(err) ? err.response?.data?.message : undefined
    ElMessage.error(message || 'Failed to update profile')
  } finally {
    updateLoading.value = false
  }
}

async function handleChangePassword() {
  if (!passwordForm.oldPassword) {
    ElMessage.warning('Please enter your current password')
    return
  }
  if (!passwordForm.newPassword || passwordForm.newPassword.length < 6) {
    ElMessage.warning('New password must be at least 6 characters')
    return
  }
  if (passwordForm.newPassword !== passwordForm.confirmPassword) {
    ElMessage.warning('New password and confirmation do not match')
    return
  }

  passwordLoading.value = true
  try {
    const res = await authService.changePassword({
      old_password: passwordForm.oldPassword,
      new_password: passwordForm.newPassword,
      confirm_password: passwordForm.confirmPassword,
    })
    ElMessage.success(res.message || 'Password changed successfully')
    passwordForm.oldPassword = ''
    passwordForm.newPassword = ''
    passwordForm.confirmPassword = ''
  } catch (err: unknown) {
    let msg = 'Failed to change password'
    if (axios.isAxiosError(err)) {
      const data = err.response?.data
      if (data?.errors && typeof data.errors === 'object') {
        const errorEntries = Object.entries(data.errors)
        if (errorEntries.length > 0) {
          const firstErr = errorEntries[0][1]
          msg = Array.isArray(firstErr) ? firstErr[0] : String(firstErr)
        }
      } else if (data?.message) {
        msg = data.message
      }
    }
    ElMessage.error(msg)
  } finally {
    passwordLoading.value = false
  }
}

onMounted(() => {
  if (!authStore.user) {
    authStore.fetchProfile().then(() => {
      if (authStore.user) {
        editForm.fullName = authStore.user.full_name || ''
      }
    })
  } else {
    editForm.fullName = authStore.user.full_name || ''
  }
  runPingTest()
})

onUnmounted(() => {
  if (pingAbortController) pingAbortController.abort()
})
</script>

<style scoped>
.dashboard-layout {
  min-height: 100vh;
  display: flex;
  flex-direction: row;
  background: var(--bg-primary);
  color: var(--text-primary);
}

.dashboard-sidebar {
  width: 240px;
  min-width: 240px;
  min-height: 100vh;
  height: 100vh;
  display: flex;
  flex-direction: column;
  border-radius: 0;
  border-left: none;
  border-top: none;
  border-bottom: none;
  border-right: 1px solid var(--border-color);
  position: sticky;
  top: 0;
  z-index: 60;
  transition: width 0.25s cubic-bezier(0.4, 0, 0.2, 1), min-width 0.25s cubic-bezier(0.4, 0, 0.2, 1);
  overflow: hidden;
  background: var(--bg-card);
}

.dashboard-sidebar.is-collapsed {
  width: 64px;
  min-width: 64px;
}

.dashboard-sidebar.is-collapsed .sidebar-header {
  padding: 0;
  justify-content: center;
}

.dashboard-sidebar.is-collapsed .brand {
  justify-content: center;
  gap: 0;
}

.sidebar-header {
  height: 64px;
  min-height: 64px;
  max-height: 64px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  padding: 0 16px;
  border-bottom: 1px solid var(--border-color);
  overflow: hidden;
  transition: padding 0.25s ease;
}

.sidebar-menu {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  border-right: none !important;
  background: transparent !important;
  padding: 12px 6px;
}

.sidebar-menu::-webkit-scrollbar {
  width: 4px;
}

.sidebar-menu::-webkit-scrollbar-track {
  background: transparent;
}

.sidebar-menu::-webkit-scrollbar-thumb {
  background: rgba(255, 255, 255, 0.12);
  border-radius: 4px;
}

html.light .sidebar-menu::-webkit-scrollbar-thumb,
[data-theme='light'] .sidebar-menu::-webkit-scrollbar-thumb {
  background: rgba(0, 0, 0, 0.12);
}

.dashboard-sidebar.is-collapsed .sidebar-menu,
.sidebar-menu.el-menu--collapse {
  --el-menu-base-level-padding: 0px !important;
  --el-menu-level-padding: 0px !important;
  --el-menu-icon-width: 20px !important;
  padding: 12px 0 !important;
  width: 100% !important;
}

.sidebar-menu :deep(.el-menu-item),
.sidebar-menu :deep(.el-sub-menu__title) {
  color: var(--text-secondary);
  border-radius: 10px;
  margin: 4px 6px;
  height: 44px;
  line-height: 44px;
  padding: 0 14px;
  display: flex;
  align-items: center;
  transition: var(--transition);
}

.sidebar-menu :deep(.el-menu-item .el-icon),
.sidebar-menu :deep(.sub-menu-main-icon) {
  margin-right: 12px;
  font-size: 18px;
  flex-shrink: 0;
}

/* Collapsed menu item balance and centering */
.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-menu-item),
.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-sub-menu__title),
.sidebar-menu.el-menu--collapse :deep(.el-menu-item),
.sidebar-menu.el-menu--collapse :deep(.el-sub-menu__title) {
  width: 44px !important;
  height: 44px !important;
  line-height: 44px !important;
  margin: 4px auto !important;
  padding: 0 !important;
  display: flex !important;
  align-items: center !important;
  justify-content: center !important;
  text-align: center !important;
  box-sizing: border-box !important;
  position: relative !important;
  border-radius: 10px;
}

/* Element Plus tooltip trigger resets: eliminates internal 20px padding offset */
.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-menu-tooltip__trigger),
.sidebar-menu.el-menu--collapse :deep(.el-menu-tooltip__trigger) {
  padding: 0 !important;
  display: flex !important;
  align-items: center !important;
  justify-content: center !important;
  width: 100% !important;
  height: 100% !important;
  box-sizing: border-box !important;
  position: absolute !important;
  top: 0 !important;
  left: 0 !important;
}

.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-menu-item .el-icon),
.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.sub-menu-main-icon),
.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-menu-tooltip__trigger .el-icon),
.sidebar-menu.el-menu--collapse :deep(.el-menu-item .el-icon),
.sidebar-menu.el-menu--collapse :deep(.sub-menu-main-icon),
.sidebar-menu.el-menu--collapse :deep(.el-menu-tooltip__trigger .el-icon) {
  margin: 0 !important;
  padding: 0 !important;
  font-size: 20px !important;
  width: 20px !important;
  height: 20px !important;
  display: flex !important;
  align-items: center !important;
  justify-content: center !important;
  text-align: center !important;
  flex-shrink: 0 !important;
}

/* Strictly hide submenu arrow in collapsed/folded state to prevent overlap */
.dashboard-sidebar.is-collapsed :deep(.el-sub-menu__icon-arrow),
.sidebar-menu.el-menu--collapse :deep(.el-sub-menu__icon-arrow),
:deep(.el-menu--collapse .el-sub-menu__icon-arrow) {
  display: none !important;
  visibility: hidden !important;
  opacity: 0 !important;
  width: 0 !important;
  height: 0 !important;
  font-size: 0 !important;
  line-height: 0 !important;
  margin: 0 !important;
  padding: 0 !important;
  position: absolute !important;
  pointer-events: none !important;
}

.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-menu-item span),
.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-sub-menu__title span),
.dashboard-sidebar.is-collapsed .sidebar-menu :deep(.el-menu-tooltip__trigger span),
.sidebar-menu.el-menu--collapse :deep(.el-menu-item span),
.sidebar-menu.el-menu--collapse :deep(.el-sub-menu__title span),
.sidebar-menu.el-menu--collapse :deep(.el-menu-tooltip__trigger span) {
  display: none !important;
  width: 0 !important;
  height: 0 !important;
  visibility: hidden !important;
  overflow: hidden !important;
}

@media (hover: hover) {

  .sidebar-menu :deep(.el-menu-item:hover),
  .sidebar-menu :deep(.el-sub-menu__title:hover) {
    color: var(--text-primary);
    background-color: var(--bg-pill);
  }
}

.sidebar-menu :deep(.el-menu-item.is-active) {
  color: var(--accent-primary);
  background: rgba(99, 102, 241, 0.12);
  font-weight: 600;
}

.sidebar-menu :deep(.el-sub-menu.is-active > .el-sub-menu__title) {
  color: var(--text-primary);
  font-weight: 600;
}

.dashboard-main {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 100vh;
}

.top-nav {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 28px;
  border-radius: 0;
  border-left: none;
  border-right: none;
  border-top: none;
  border-bottom: 1px solid var(--border-color);
  position: sticky;
  top: 0;
  z-index: 50;
  gap: 20px;
  background: var(--bg-card);
}

.header-left {
  display: flex;
  align-items: center;
  gap: 14px;
}

.collapse-toggle-btn {
  padding: 6px;
  border-radius: 8px;
  color: var(--text-primary);
  cursor: pointer;
}

.header-breadcrumb {
  font-size: 13px;
  font-weight: 500;
}

.brand {
  display: flex;
  align-items: center;
  gap: 12px;
}

.logo-badge-small {
  width: 36px;
  height: 36px;
  border-radius: 10px;
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.25), rgba(6, 182, 212, 0.25));
  border: 1px solid rgba(99, 102, 241, 0.4);
  display: flex;
  align-items: center;
  justify-content: center;
  color: #818cf8;
}

.brand-name {
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.3px;
  white-space: nowrap;
  color: var(--text-primary);
}

.nav-right {
  display: flex;
  align-items: center;
  gap: 16px;
  white-space: nowrap;
}

.theme-btn {
  display: flex;
  align-items: center;
  gap: 6px;
  border-radius: 20px;
  padding: 6px 12px;
  background: var(--bg-pill);
  border: 1px solid var(--border-color);
  color: var(--text-primary);
}

.theme-text {
  font-size: 12px;
  font-weight: 500;
}

.user-pill {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--bg-pill);
  padding: 4px 12px 4px 4px;
  border-radius: 30px;
  border: 1px solid var(--border-color);
}

.user-avatar {
  background: var(--accent-gradient);
  color: #ffffff;
  font-weight: 700;
  font-size: 12px;
}

.user-details {
  display: flex;
  flex-direction: column;
}

.user-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
}

.user-role {
  font-size: 10px;
  color: var(--accent-primary);
  font-weight: 700;
  letter-spacing: 0.5px;
}

.dashboard-content {
  flex: 1;
  padding: 32px;
  max-width: 1400px;
  margin: 0 auto;
  width: 100%;
}

.tab-section {
  display: flex;
  flex-direction: column;
  gap: 28px;
  animation: fadeIn 0.25s ease-out;
}

@keyframes fadeIn {
  from {
    opacity: 0;
    transform: translateY(4px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.welcome-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 24px 32px;
  background: var(--welcome-gradient);
  border: 1px solid var(--border-color);
  border-radius: var(--card-radius);
  box-shadow: var(--card-shadow);
}

.welcome-text h2 {
  font-size: 22px;
  font-weight: 700;
  margin-bottom: 6px;
  color: var(--text-primary);
}

.welcome-text p {
  color: var(--text-secondary);
  font-size: 14px;
}

.grid-cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(360px, 1fr));
  gap: 24px;
}

.grid-cards.two-col {
  grid-template-columns: repeat(auto-fit, minmax(480px, 1fr));
}

.dashboard-card {
  padding: 24px;
  display: flex;
  flex-direction: column;
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--card-radius);
  box-shadow: var(--card-shadow);
}

.dashboard-card.full-width {
  grid-column: 1 / -1;
}

.max-w-xl {
  max-width: 600px;
}

.card-header {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 20px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--border-color);
}

.card-header h3 {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-primary);
}

.card-header .subtitle {
  font-size: 13px;
  color: var(--text-muted);
}

.card-icon {
  width: 38px;
  height: 38px;
  min-width: 38px;
  min-height: 38px;
  border-radius: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  flex-shrink: 0;
}

.card-icon .el-icon,
.card-icon svg {
  width: 20px !important;
  height: 20px !important;
  font-size: 20px !important;
  display: block;
}

.card-icon.blue {
  background: rgba(59, 130, 246, 0.12);
  color: #3b82f6;
  border: 1px solid rgba(59, 130, 246, 0.25);
}

.card-icon.purple {
  background: rgba(168, 85, 247, 0.12);
  color: #a855f7;
  border: 1px solid rgba(168, 85, 247, 0.25);
}

.card-icon.cyan {
  background: rgba(6, 182, 212, 0.12);
  color: #0891b2;
  border: 1px solid rgba(6, 182, 212, 0.25);
}

.card-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.info-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 0;
  border-bottom: 1px solid var(--border-color);
}

.info-row:last-child {
  border-bottom: none;
}

.info-row .label {
  color: var(--text-muted);
  font-size: 13px;
}

.info-row .value {
  font-size: 13px;
  font-weight: 500;
  color: var(--text-primary);
}

.token-box {
  background: var(--bg-box);
  padding: 12px;
  border-radius: 8px;
  border: 1px solid var(--border-color);
}

.token-title {
  font-size: 12px;
  color: var(--text-muted);
  margin-bottom: 6px;
  font-weight: 500;
}

.token-preview {
  font-size: 12px;
  color: var(--token-preview-color);
  word-break: break-all;
}

.token-preview.full-mono {
  max-height: 140px;
  overflow-y: auto;
  white-space: pre-wrap;
  font-family: var(--font-mono);
  font-size: 11px;
}

.pem-box {
  color: var(--accent-secondary);
}

.permissions-container {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  padding: 8px 0;
}

.permission-pill {
  font-family: var(--font-mono);
  font-size: 13px;
  font-weight: 600;
  padding: 6px 14px;
}

.token-actions {
  display: flex;
  gap: 12px;
  margin-top: 10px;
}

.ping-status-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 16px;
  background: var(--bg-box);
  border-radius: 8px;
  border: 1px solid var(--border-color);
}

.ping-status-box.is-ok {
  border-color: rgba(16, 185, 129, 0.3);
  background: rgba(16, 185, 129, 0.08);
}

.ping-label {
  font-size: 12px;
  color: var(--text-muted);
}

.ping-val {
  font-size: 20px;
  font-weight: 700;
  color: var(--success);
}

.ping-latency {
  font-size: 12px;
  color: var(--text-secondary);
}

.description-text {
  font-size: 13px;
  color: var(--text-secondary);
  line-height: 1.5;
}

.pprof-list {
  padding-left: 20px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.pprof-list a {
  color: var(--accent-primary);
  text-decoration: none;
  font-family: var(--font-mono);
  font-size: 13px;
}

.pprof-list a:hover {
  text-decoration: underline;
}

.custom-table {
  background: transparent !important;
  --el-table-bg-color: transparent;
  --el-table-tr-bg-color: transparent;
  --el-table-header-bg-color: var(--bg-table-header);
  --el-table-border-color: var(--border-color);
  --el-table-text-color: var(--text-primary);
}

/* Mobile drawer styles */
:deep(.mobile-nav-drawer .el-drawer__body) {
  padding: 0;
  background: var(--bg-card);
  display: flex;
  flex-direction: column;
  height: 100%;
  max-height: 100%;
  overflow: hidden;
}

.mobile-drawer-content {
  display: flex;
  flex-direction: column;
  height: 100%;
  max-height: 100%;
  overflow: hidden;
  background: var(--bg-card);
}

.mobile-drawer-content .sidebar-header {
  justify-content: space-between;
  padding: 0 16px;
}

.drawer-fold-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border-radius: 8px;
  color: var(--text-secondary);
  transition: var(--transition);
}

.drawer-fold-btn:hover {
  color: var(--text-primary);
  background: var(--bg-card-hover);
}

/* Responsive Media Queries utilizing Tailwind Breakpoint sizes */
/* Tailwind md: 768px (Mobile < 768px) */
@media (max-width: 767px) {
  .dashboard-layout {
    flex-direction: column;
  }

  .dashboard-sidebar {
    display: none;
  }

  .dashboard-main {
    width: 100%;
    min-width: 100%;
  }

  .top-nav {
    padding: 10px 14px;
    gap: 12px;
  }

  .nav-right {
    gap: 8px;
  }

  .dashboard-content {
    padding: 14px 12px;
  }

  .welcome-card {
    flex-direction: column;
    align-items: flex-start;
    gap: 12px;
    padding: 16px;
  }

  .welcome-text h2 {
    font-size: 20px;
  }

  .grid-cards,
  .grid-cards.two-col {
    grid-template-columns: 1fr;
  }
}

/* Tailwind sm: 640px (Small Mobile < 640px) */
@media (max-width: 639px) {
  .top-nav {
    padding: 8px 10px;
  }

  .header-left {
    gap: 8px;
  }

  .header-breadcrumb {
    font-size: 12px;
  }

  .user-pill {
    padding: 2px 4px;
    gap: 0;
  }

  .logout-btn {
    padding: 6px 8px;
  }
}
</style>
