<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useAuthStore } from '../stores/auth'
import { useRouter } from 'vue-router'
import { useI18n } from '../composables/useI18n'
import { useTheme } from '../composables/useTheme'
import { useApi } from '../composables/useApi'
import LanguageSwitcher from './LanguageSwitcher.vue'

const auth = useAuthStore()
const router = useRouter()
const { t } = useI18n()
const { theme, toggle } = useTheme()
const { get } = useApi()
const menuOpen = ref(false)
const update = ref<any>(null)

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

// Shown on every page when a newer version was found by the (opt-in) update check.
onMounted(async () => {
  try {
    const u = await get('/update/')
    if (u && u.available) update.value = u
  } catch {}
})

function logout() {
  auth.logout()
  router.push('/login')
}
</script>

<template>
  <div class="flex h-screen">
    <div v-if="menuOpen" class="fixed inset-0 bg-black/50 z-30 md:hidden" @click="menuOpen = false" />
    <aside
      class="w-56 bg-slate-800 border-r border-slate-700 flex-col fixed inset-y-0 left-0 z-40 md:static md:flex"
      :class="menuOpen ? 'flex' : 'hidden'"
    >
      <div class="p-4 text-lg font-bold text-cyan-400 border-b border-slate-700 flex items-center justify-between">
        OVPN Panel
        <LanguageSwitcher />
      </div>
      <nav class="flex-1 p-2 space-y-1 overflow-auto">
        <router-link
          v-for="item in navItems"
          :key="item.path"
          :to="item.path"
          @click="menuOpen = false"
          class="block px-3 py-2 rounded text-sm text-slate-300 hover:bg-slate-700 hover:text-white transition-colors"
          active-class="bg-slate-700 text-cyan-300"
        >
          {{ t(item.key) }}
        </router-link>
      </nav>
      <div class="p-4 border-t border-slate-700">
        <div class="flex items-center justify-between mb-2">
          <div class="text-xs text-slate-400">{{ auth.username }}</div>
          <button @click="toggle" class="text-xs text-slate-400 hover:text-cyan-300" :title="t('theme.toggle')">
            {{ theme === 'dark' ? t('theme.light') : t('theme.dark') }}
          </button>
        </div>
        <button
          @click="logout"
          class="w-full px-3 py-1.5 text-xs rounded bg-slate-700 text-slate-300 hover:bg-red-800 hover:text-white transition-colors"
        >
          {{ t('nav.logout') }}
        </button>
      </div>
    </aside>
    <div class="flex-1 flex flex-col min-w-0">
      <header class="md:hidden flex items-center gap-3 px-4 py-3 bg-slate-800 border-b border-slate-700">
        <button @click="menuOpen = true" class="text-slate-300 text-xl leading-none" :aria-label="t('nav.menu')">&#9776;</button>
        <span class="font-bold text-cyan-400">OVPN Panel</span>
      </header>
      <router-link
        v-if="update"
        to="/settings"
        class="block px-4 py-2 text-sm bg-cyan-900/60 text-cyan-100 border-b border-cyan-800"
      >
        {{ t('update.banner') }} {{ update.latest }}
      </router-link>
      <main class="flex-1 overflow-auto p-4 md:p-6">
        <slot />
      </main>
    </div>
  </div>
</template>
