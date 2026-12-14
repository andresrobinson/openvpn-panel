import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useSetupStore } from '../stores/setup'

const routes = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('../views/LoginView.vue'),
  },
  {
    path: '/setup',
    name: 'Setup',
    component: () => import('../views/SetupView.vue'),
  },
  {
    path: '/',
    name: 'Dashboard',
    component: () => import('../views/DashboardView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/users',
    name: 'Users',
    component: () => import('../views/UsersView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/users/:id',
    name: 'UserDetail',
    component: () => import('../views/UserDetailView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/certificates',
    name: 'Certificates',
    component: () => import('../views/CertificatesView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/connections',
    name: 'Connections',
    component: () => import('../views/ConnectionsView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/connections/history',
    name: 'ConnectionHistory',
    component: () => import('../views/ConnectionHistoryView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/usage',
    name: 'Usage',
    component: () => import('../views/UsageView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/server',
    name: 'Server',
    component: () => import('../views/ServerView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/logs',
    name: 'Logs',
    component: () => import('../views/LogsView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/settings',
    name: 'Settings',
    component: () => import('../views/SettingsView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/admin/users',
    name: 'AdminUsers',
    component: () => import('../views/AdminUsersView.vue'),
    meta: { requiresAuth: true, requiresSetup: true },
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach(async (to, from, next) => {
  const auth = useAuthStore()
  if (to.meta.requiresAuth && !auth.isLoggedIn) {
    next('/login')
    return
  }

  if (to.meta.requiresSetup) {
    const setup = useSetupStore()
    const st = await setup.checkStatus()
    if (st === 'unauthorized') {
      await auth.logout()
      next('/login')
      return
    }
    // Only an explicit "not finished" from the server leads to setup.
    if (st === 'ok' && !setup.finished) {
      next('/setup')
      return
    }
  }

  next()
})

export default router