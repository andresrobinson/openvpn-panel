<script setup lang="ts">
import { useAuthStore } from '../stores/auth'
import { useRouter } from 'vue-router'
import { useI18n } from '../composables/useI18n'
import LanguageSwitcher from './LanguageSwitcher.vue'

const auth = useAuthStore()
const router = useRouter()
const { t } = useI18n()

const navItems = [
  { key: 'nav.dashboard', path: '/' },
  { key: 'nav.users', path: '/users' },
  { key: 'nav.certificates', path: '/certificates' },
  { key: 'nav.connections', path: '/connections' },
  { key: 'nav.usage', path: '/usage' },
  { key: 'nav.server', path: '/server' },
  { key: 'nav.logs', path: '/logs' },
  { key: 'nav.settings', path: '/settings' },
  { key: 'nav.admins', path: '/admin/users' },
]

function logout() {
  auth.logout()
  router.push('/login')
}
</script>

<template>
  <div class="flex h-screen">
    <aside class="w-56 bg-slate-800 border-r border-slate-700 flex flex-col">
      <div class="p-4 text-lg font-bold text-cyan-400 border-b border-slate-700 flex items-center justify-between">
        OVPN Panel
        <LanguageSwitcher />
      </div>
      <nav class="flex-1 p-2 space-y-1">
        <router-link
          v-for="item in navItems"
          :key="item.path"
          :to="item.path"
          class="block px-3 py-2 rounded text-sm text-slate-300 hover:bg-slate-700 hover:text-white transition-colors"
          active-class="bg-slate-700 text-cyan-300"
        >
          {{ t(item.key) }}
        </router-link>
      </nav>
      <div class="p-4 border-t border-slate-700">
        <div class="text-xs text-slate-400 mb-2">{{ auth.username }}</div>
        <button
          @click="logout"
          class="w-full px-3 py-1.5 text-xs rounded bg-slate-700 text-slate-300 hover:bg-red-800 hover:text-white transition-colors"
        >
          {{ t('nav.logout') }}
        </button>
      </div>
    </aside>
    <main class="flex-1 overflow-auto p-6">
      <slot />
    </main>
  </div>
</template>