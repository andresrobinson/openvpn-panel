<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'

const { get } = useApi()
const history = ref<any[]>([])

onMounted(async () => {
  history.value = await get('/connections/history')
})
</script>

<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <h1 class="text-xl font-bold">Connection History</h1>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400">Common Name</th>
            <th class="text-left px-4 py-3 text-slate-400">Virtual Addr</th>
            <th class="text-left px-4 py-3 text-slate-400">Connected</th>
            <th class="text-left px-4 py-3 text-slate-400">Disconnected</th>
            <th class="text-right px-4 py-3 text-slate-400">Duration (s)</th>
            <th class="text-right px-4 py-3 text-slate-400">Bytes In</th>
            <th class="text-right px-4 py-3 text-slate-400">Bytes Out</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in history" :key="c.id" class="border-t border-slate-700 hover:bg-slate-700/50">
            <td class="px-4 py-3 text-cyan-300">{{ c.common_name }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.virtual_addr || '-' }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.connected_at }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.disconnected_at || 'active' }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.duration_seconds || '-' }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.bytes_in }}</td>
            <td class="px-4 py-3 text-right text-slate-300">{{ c.bytes_out }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>