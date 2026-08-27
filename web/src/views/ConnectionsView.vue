<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { useConnectionsStore } from '../stores/connections'
import { useWebSocket } from '../composables/useWebSocket'

const connStore = useConnectionsStore()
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
      <h1 class="text-xl font-bold">Active Connections</h1>
      <span class="text-xs text-slate-400">
        WebSocket: <span :class="connected ? 'text-green-400' : 'text-red-400'">{{ connected ? 'connected' : 'disconnected' }}</span>
      </span>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400">Common Name</th>
            <th class="text-left px-4 py-3 text-slate-400">Virtual Addr</th>
            <th class="text-left px-4 py-3 text-slate-400">Real Addr</th>
            <th class="text-right px-4 py-3 text-slate-400">Bytes In</th>
            <th class="text-right px-4 py-3 text-slate-400">Bytes Out</th>
            <th class="text-left px-4 py-3 text-slate-400">Connected Since</th>
            <th class="text-left px-4 py-3 text-slate-400">Cipher</th>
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
              No active connections
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>