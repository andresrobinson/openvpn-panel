<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { useConnectionsStore } from '../stores/users'
import { useWebSocket } from '../composables/useWebSocket'
import { useI18n } from '../composables/useI18n'

const connStore = useConnectionsStore()
const { t } = useI18n()
const { connected, lastMessage } = useWebSocket()

let interval: number | null = null

onMounted(() => {
  connStore.fetchActive()
  interval = window.setInterval(() => connStore.fetchActive(), 5000)
})

onUnmounted(() => {
  if (interval) clearInterval(interval)
})
</script>

<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <h1 class="text-xl font-bold">{{ t('conns.title') }}</h1>
      <span class="text-xs text-slate-400">
        {{ t('conns.websocket') }}: <span :class="connected ? 'text-green-400' : 'text-red-400'">{{ connected ? t('conns.connected') : t('conns.disconnected') }}</span>
      </span>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('conns.common_name') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('conns.virtual_addr') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('conns.real_addr') }}</th>
            <th class="text-right px-4 py-3 text-slate-400">{{ t('conns.bytes_in') }}</th>
            <th class="text-right px-4 py-3 text-slate-400">{{ t('conns.bytes_out') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('conns.connected_since') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('conns.cipher') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in connStore.active" :key="c.client_id" class="border-t border-slate-700">
            <td class="px-4 py-3 text-cyan-300 font-mono">{{ c.common_name }}</td>
            <td class="px-4 py-3 text-slate-300">{{ c.virtual_addr }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.real_addr }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.bytes_in }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.bytes_out }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.connected_since }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.cipher }}</td>
          </tr>
          <tr v-if="!connStore.active.length">
            <td colspan="7" class="px-4 py-8 text-center text-slate-500">
              {{ t('conns.none') }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>