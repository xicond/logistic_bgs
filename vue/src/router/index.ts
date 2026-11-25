import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import LoginView from '@/views/LoginView.vue'

// Route-level code-splitting for optimal LCP, FCP and memory usage
const DashboardView = () => import('@/views/DashboardView.vue')
const PingView = () => import('@/views/PingView.vue')

const routes = [
  {
    path: '/',
    redirect: '/dashboard',
  },
  {
    path: '/login',
    name: 'Login',
    component: LoginView,
    meta: { guestOnly: true },
  },
  {
    path: '/dashboard',
    name: 'Dashboard',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/users',
    name: 'Users',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/clients',
    name: 'Clients',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/rbac',
    name: 'Rbac',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/activities',
    name: 'Activities',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/quotations',
    name: 'Quotations',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/proforma',
    name: 'Proforma',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/invoices',
    name: 'Invoices',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  {
    path: '/diagnostics',
    name: 'Diagnostics',
    component: DashboardView,
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/profile',
    name: 'Profile',
    component: DashboardView,
    meta: { requiresAuth: true },
  },
  // Legacy redirects: remove dashboard/ prefix for sub-routes & map overview to /dashboard
  {
    path: '/dashboard/overview',
    redirect: '/dashboard',
  },
  {
    path: '/dashboard/master/users',
    redirect: '/users',
  },
  {
    path: '/dashboard/master/clients',
    redirect: '/clients',
  },
  {
    path: '/dashboard/master/rbac',
    redirect: '/rbac',
  },
  {
    path: '/dashboard/master/activities',
    redirect: '/activities',
  },
  {
    path: '/dashboard/:tab',
    redirect: (to: { params: { tab?: string | string[] } }) => {
      const tab = Array.isArray(to.params.tab) ? to.params.tab[0] : to.params.tab
      if (!tab || tab === 'overview') return '/dashboard'
      return `/${tab}`
    },
  },
  {
    path: '/probe',
    alias: '/ping',
    name: 'Probe',
    component: PingView,
    meta: { public: true },
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/dashboard',
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach((to, _from) => {
  const authStore = useAuthStore()

  if (to.meta.requiresAuth && !authStore.isAuthenticated) {
    return { name: 'Login', query: { redirect: to.fullPath } }
  } else if (to.meta.guestOnly && authStore.isAuthenticated) {
    return { path: '/dashboard' }
  } else if (to.meta.requiresAdmin && authStore.user?.role !== 'admin') {
    return { path: '/dashboard' }
  }
})

// Auto-recover from missing/outdated chunk hashes after new deployments
router.onError((error, to) => {
  const message = error?.message || ''
  if (
    message.includes('Failed to fetch dynamically imported module') ||
    message.includes('Importing a module script failed') ||
    message.includes('error loading dynamically imported module')
  ) {
    if (!sessionStorage.getItem('chunk_reload_lock')) {
      sessionStorage.setItem('chunk_reload_lock', '1')
      window.location.href = to.fullPath
    }
  }
})

router.afterEach(() => {
  sessionStorage.removeItem('chunk_reload_lock')
})

export default router
