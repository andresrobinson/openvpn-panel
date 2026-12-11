<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get } = useApi()
const { t } = useI18n()
const logs = ref<any[]>([])
const actions = ref<string[]>([])
const autoRefresh = ref(false)
const f = ref({ q: '', action: '', result: '', from: '', to: '' })
let interval: number | null = null

function query() {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(f.value)) if (v) p.set(k, v)
  return p.toString()
}

async function fetchLogs() {
  try {
    logs.value = (await get('/audit/?' + query())) || []
  } catch {}
}

async function exportCsv() {
  const res = await fetch('/api/audit/export?' + query(), { headers: { Authorization: `Bearer ${localStorage.getItem('token')}` } })
  if (!res.ok) return
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = 'ovpn-panel-audit.csv'
  a.click()
  URL.revokeObjectURL(url)
}

let debounce: number | undefined
watch(f, () => {
  clearTimeout(debounce)
  debounce = window.setTimeout(fetchLogs, 300)
}, { deep: true })
watch(autoRefresh, (v) => {
  if (v) {
    fetchLogs()
    interval = window.setInterval(fetchLogs, 3000)
  } else if (interval) {
    clearInterval(interval)
    interval = null
  }
})

onMounted(async () => {
  fetchLogs()
  try { actions.value = await get('/audit/actions') } catch {}
})
onUnmounted(() => { if (interval) clearInterval(interval) })
</script>

<template>
  <div>
    <div class="flex flex-wrap items-center justify-between gap-3 mb-4">
      <h1 class="text-xl font-bold">{{ t('logs.title') }}</h1>
      <div class="flex items-center gap-4">
        <label class="flex items-center gap-2 text-sm text-slate-400">
          <input type="checkbox" v-model="autoRefresh" class="rounded" />
          {{ t('logs.auto_refresh') }}
        </label>
        <button @click="exportCsv" class="px-3 py-1.5 rounded bg-slate-700 text-slate-200 text-sm hover:bg-slate-600">{{ t('logs.export') }}</button>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-3 mb-3">
      <input v-model="f.q" type="search" :placeholder="t('logs.search')"
        class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm w-56 focus:border-cyan-500 focus:outline-none" />
      <select v-model="f.action" class="px-2 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm">
        <option value="">{{ t('logs.all_actions') }}</option>
        <option v-for="a in actions" :key="a" :value="a">{{ a }}</option>
      </select>
      <select v-model="f.result" class="px-2 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm">
        <option value="">{{ t('logs.all_results') }}</option>
        <option value="ok">ok</option>
        <option value="failed">failed</option>
        <option value="denied">denied</option>
      </select>
      <label class="text-xs text-slate-400">{{ t('logs.from') }} <input v-model="f.from" type="date" class="ml-1 px-2 py-1 rounded bg-slate-700 border border-slate-600 text-white text-sm" /></label>
      <label class="text-xs text-slate-400">{{ t('logs.to') }} <input v-model="f.to" type="date" class="ml-1 px-2 py-1 rounded bg-slate-700 border border-slate-600 text-white text-sm" /></label>
    </div>

    <div class="bg-slate-900 rounded-lg border border-slate-700 p-4 font-mono text-xs h-[600px] overflow-auto">
      <div v-if="!logs.length" class="text-slate-500">{{ t('logs.none') }}</div>
      <div v-for="e in logs" :key="e.id" class="py-0.5 whitespace-nowrap">
        <span class="text-slate-500">{{ e.ts }}</span>
        <span class="ml-2" :class="e.result === 'ok' ? 'text-green-400' : 'text-yellow-400'">{{ e.result }}</span>
        <span class="ml-2 text-cyan-300">{{ e.action }}</span>
        <span class="ml-2 text-slate-300">{{ e.actor }}</span>
        <span v-if="e.target" class="ml-2 text-slate-400">{{ e.target }}</span>
        <span class="ml-2 text-slate-600">{{ e.ip }}</span>
      </div>
    </div>
  </div>
</template>
