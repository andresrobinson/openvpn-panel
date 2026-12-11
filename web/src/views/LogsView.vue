<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get } = useApi()
const { t } = useI18n()
const logs = ref<any[]>([])
const autoRefresh = ref(false)
let interval: number | null = null

async function fetchLogs() {
  try {
    logs.value = (await get('/audit/')) || []
  } catch {}
}

watch(autoRefresh, (v) => {
  if (v) {
    fetchLogs()
    interval = window.setInterval(fetchLogs, 3000)
  } else if (interval) {
    clearInterval(interval)
    interval = null
  }
})

onMounted(fetchLogs)

onUnmounted(() => {
  if (interval) clearInterval(interval)
})
</script>

<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <h1 class="text-xl font-bold">{{ t('logs.title') }}</h1>
      <label class="flex items-center gap-2 text-sm text-slate-400">
        <input type="checkbox" v-model="autoRefresh" class="rounded" />
        {{ t('logs.auto_refresh') }}
      </label>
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