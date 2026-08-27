<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get } = useApi()
const { t } = useI18n()
const history = ref<any[]>([])

onMounted(async () => {
  history.value = await get('/connections/history')
})
</script>

<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <h1 class="text-xl font-bold">{{ t('history.title') }}</h1>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('history.common_name') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('history.virtual_addr') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('history.connected') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('history.disconnected') }}</th>
            <th class="text-right px-4 py-3 text-slate-400">{{ t('history.duration') }}</th>
            <th class="text-right px-4 py-3 text-slate-400">{{ t('history.bytes_in') }}</th>
            <th class="text-right px-4 py-3 text-slate-400">{{ t('history.bytes_out') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in history" :key="c.id" class="border-t border-slate-700 hover:bg-slate-700/50">
            <td class="px-4 py-3 text-cyan-300">{{ c.common_name }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.virtual_addr || '-' }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.connected_at }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.disconnected_at || t('history.active') }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.duration_seconds || '-' }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.bytes_in }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.bytes_out }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>