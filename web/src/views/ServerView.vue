<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get, post, loading } = useApi()
const { t } = useI18n()
const info = ref<any>({})

onMounted(async () => {
  info.value = await get('/server/info')
})

async function reload() {
  await post('/server/reload')
}

async function restart() {
  if (!confirm(t('server.restart_confirm'))) return
  await post('/server/restart')
}
</script>

<template>
  <div>
    <h1 class="text-xl font-bold mb-6">{{ t('server.title') }}</h1>

    <div class="grid grid-cols-2 gap-4 mb-6">
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.hostname') }}</div>
        <div class="text-white">{{ info.hostname || '-' }}</div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.version') }}</div>
        <div class="text-white">{{ info.openvpn || t('server.unknown') }}</div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.management') }}</div>
        <div class="text-white font-mono text-xs">{{ info.management }}</div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.status') }}</div>
        <div class="text-white">
          <span class="px-2 py-0.5 rounded text-xs bg-green-900 text-green-300">
            {{ info.status }}
          </span>
        </div>
      </div>
    </div>

    <div class="flex gap-3">
      <button
        @click="reload"
        :disabled="loading"
        class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 disabled:opacity-50 transition-colors"
      >
        {{ t('server.reload') }}
      </button>
      <button
        @click="restart"
        :disabled="loading"
        class="px-4 py-2 rounded bg-red-700 text-white text-sm hover:bg-red-600 disabled:opacity-50 transition-colors"
      >
        {{ t('server.restart') }}
      </button>
    </div>
  </div>
</template>