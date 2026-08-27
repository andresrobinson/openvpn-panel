import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const routes = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('../views/LoginView.vue'),
  },
  {
    path: '/',
    name: 'Dashboard',
    component: () => import('../views/DashboardView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/users',
    name: 'Users',
    component: () => import('../views/UsersView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/users/:id',
    name: 'UserDetail',
    component: () => import('../views/UserDetailView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/certificates',
    name: 'Certificates',
    component: () => import('../views/CertificatesView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/connections',
    name: 'Connections',
    component: () => import('../views/ConnectionsView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/connections/history',
    name: 'ConnectionHistory',
    component: () => import('../views/ConnectionHistoryView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/server',
    name: 'Server',
    component: () => import('../views/ServerView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/logs',
    name: 'Logs',
    component: () => import('../views/LogsView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/settings',
    name: 'Settings',
    component: () => import('../views/SettingsView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/admin/users',
    name: 'AdminUsers',
    component: () => import('../views/AdminUsersView.vue'),
    meta: { requiresAuth: true },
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

router.beforeEach((to, from, next) => {
  const auth = useAuthStore()
  if (to.meta.requiresAuth && !auth.isLoggedIn) {
    next('/login')
  } else {
    next()
  }
})

export default router