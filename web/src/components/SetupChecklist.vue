<script setup lang="ts">
// Shows the few things worth doing after installation, until they are done or dismissed.
import { ref, computed, onMounted } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get } = useApi()
const { t } = useI18n()
const items = ref<{ key: string; done: boolean }[]>([])
const dismissed = ref(localStorage.getItem('checklist_dismissed') === '1')

const links: Record<string, string> = { host: '/settings', totp: '/settings', certs: '/settings', users: '/users', backup: '/settings' }

onMounted(async () => {
  try { items.value = (await get('/health/summary')).checklist || [] } catch {}
})
const pending = computed(() => items.value.filter(i => !i.done))
const show = computed(() => !dismissed.value && pending.value.length > 0)
function dismiss() { dismissed.value = true; localStorage.setItem('checklist_dismissed', '1') }
</script>

<template>
  <div v-if="show" class="mb-6 rounded-lg border border-cyan-800 bg-cyan-900/20 p-4">
    <div class="flex items-start justify-between gap-4">
      <div>
        <h2 class="text-sm font-semibold text-cyan-200">{{ t('checklist.title') }}</h2>
        <p class="text-xs text-slate-400 mt-1">{{ t('checklist.help') }}</p>
      </div>
      <button @click="dismiss" class="text-xs text-slate-400 hover:text-white whitespace-nowrap">{{ t('checklist.dismiss') }}</button>
    </div>
    <ul class="mt-3 space-y-1 text-sm">
      <li v-for="i in items" :key="i.key" class="flex items-center gap-2">
        <span :class="i.done ? 'text-green-400' : 'text-slate-500'">{{ i.done ? '✓' : '○' }}</span>
        <router-link v-if="!i.done" :to="links[i.key]" class="text-cyan-300 hover:underline">{{ t('checklist.' + i.key) }}</router-link>
        <span v-else class="text-slate-500 line-through">{{ t('checklist.' + i.key) }}</span>
      </li>
    </ul>
  </div>
</template>
