<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get } = useApi()
const { t } = useI18n()
const logs = ref<string[]>([])
const autoRefresh = ref(false)
let interval: number | null = null

async function fetchLogs() {
  try {
    const data = await get('/logs')
    logs.value = data.logs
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
      <div v-for="(line, i) in logs" :key="i" class="py-0.5">
        {{ line }}
      </div>
    </div>
  </div>
</template>