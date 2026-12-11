<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'
import UsageChart from '../components/UsageChart.vue'

const { get } = useApi()
const { t } = useI18n()
const range = ref<'24h' | '7d' | '30d'>('24h')
const data = ref<any>({ points: [], top: [], totals: {} })
const failed = ref(false)
let timer: any

function bytes(n: number) {
  if (!n) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++ }
  return `${n >= 10 || i === 0 ? Math.round(n) : n.toFixed(1)} ${u[i]}`
}

async function load() {
  try { data.value = await get(`/usage/?range=${range.value}`); failed.value = false } catch { failed.value = true }
}

const labels = computed(() => (data.value.points || []).map((p: any) => {
  const d = new Date(p.t)
  return data.value.bucket === 'hour'
    ? d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    : d.toLocaleDateString([], { month: 'short', day: 'numeric' })
}))
const pts = computed(() => data.value.points || [])
const traffic = computed(() => [
  { name: t('usage.download'), color: '#22d3ee', values: pts.value.map((p: any) => p.out) },
  { name: t('usage.upload'), color: '#a78bfa', values: pts.value.map((p: any) => p.in) },
])
const people = computed(() => [{ name: t('usage.users'), color: '#fbbf24', values: pts.value.map((p: any) => p.users) }])
const topMax = computed(() => Math.max(1, ...(data.value.top || []).map((u: any) => u.in + u.out)))

onMounted(() => { load(); timer = setInterval(load, 60000) })
onBeforeUnmount(() => clearInterval(timer))
watch(range, load)
</script>

<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <h1 class="text-xl font-bold">{{ t('usage.title') }}</h1>
      <div class="flex gap-1">
        <button v-for="r in ['24h', '7d', '30d']" :key="r" @click="range = r as any"
          class="px-3 py-1 rounded text-sm"
          :class="range === r ? 'bg-cyan-600 text-white' : 'bg-slate-700 text-slate-300 hover:bg-slate-600'">{{ r }}</button>
      </div>
    </div>

    <p v-if="failed" class="text-sm text-red-400 mb-4">{{ t('usage.failed') }}</p>

    <div class="grid grid-cols-2 md:grid-cols-5 gap-3 mb-6">
      <div v-for="c in [
        { k: 'usage.active_now', v: data.totals.active_now ?? 0 },
        { k: 'usage.peak', v: data.totals.peak_users ?? 0 },
        { k: 'usage.sessions', v: data.totals.sessions ?? 0 },
        { k: 'usage.downloaded', v: bytes(data.totals.out || 0) },
        { k: 'usage.uploaded', v: bytes(data.totals.in || 0) },
      ]" :key="c.k" class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t(c.k) }}</div>
        <div class="text-lg text-white">{{ c.v }}</div>
      </div>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 p-4 mb-6">
      <h2 class="text-sm font-semibold text-slate-200 mb-2">{{ t('usage.traffic') }}</h2>
      <UsageChart :labels="labels" :series="traffic" mode="bar" :format="bytes" :empty="t('usage.empty')" />
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 p-4 mb-6">
      <h2 class="text-sm font-semibold text-slate-200 mb-2">{{ t('usage.connected_users') }}</h2>
      <UsageChart :labels="labels" :series="people" mode="line" :format="(n: number) => String(Math.round(n))" :empty="t('usage.empty')" />
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
      <h2 class="text-sm font-semibold text-slate-200 mb-3">{{ t('usage.top') }}</h2>
      <p v-if="!data.top.length" class="text-xs text-slate-500">{{ t('usage.empty') }}</p>
      <div v-for="u in data.top" :key="u.name" class="mb-2">
        <div class="flex justify-between text-xs mb-1">
          <span class="text-cyan-300">{{ u.name }}</span>
          <span class="text-slate-400">{{ bytes(u.in + u.out) }} · {{ u.sessions }} {{ t('usage.sessions_short') }}</span>
        </div>
        <div class="h-2 bg-slate-700 rounded">
          <div class="h-2 rounded bg-cyan-500" :style="{ width: ((u.in + u.out) / topMax * 100) + '%' }"></div>
        </div>
      </div>
    </div>
    <p class="text-[11px] text-slate-500 mt-4">{{ t('usage.note') }}</p>
  </div>
</template>
