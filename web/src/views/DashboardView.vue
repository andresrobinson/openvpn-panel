<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useConnectionsStore } from '../stores/users'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'
import DashboardWidget from '../components/DashboardWidget.vue'
import HealthStrip from '../components/HealthStrip.vue'
import SetupChecklist from '../components/SetupChecklist.vue'

const connStore = useConnectionsStore()
const { get } = useApi()
const { t } = useI18n()
const totalUsers = ref(0)
const totalCerts = ref(0)

onMounted(async () => {
  await Promise.all([
    connStore.fetchActive(),
    connStore.fetchStats(),
  ])
  try {
    const users = await get('/vpn/users/')
    totalUsers.value = users.length
    const certs = await get('/certificates/')
    totalCerts.value = certs.length
  } catch {}
})
</script>

<template>
  <div>
    <h1 class="text-xl font-bold mb-4">{{ t('dashboard.title') }}</h1>
    <HealthStrip />
    <SetupChecklist />

    <div class="grid grid-cols-2 md:grid-cols-4 gap-4 mb-8">
      <DashboardWidget :title="t('dashboard.active_connections')" :value="String(connStore.stats.active_connections)" />
      <DashboardWidget :title="t('dashboard.total_connections')" :value="String(connStore.stats.total_connections)" />
      <DashboardWidget :title="t('dashboard.vpn_users')" :value="String(totalUsers)" />
      <DashboardWidget :title="t('dashboard.certificates')" :value="String(totalCerts)" />
    </div>

    <div class="grid grid-cols-2 gap-4 mb-8">
      <DashboardWidget :title="t('dashboard.traffic_in')" :value="connStore.stats.traffic_in_human" />
      <DashboardWidget :title="t('dashboard.traffic_out')" :value="connStore.stats.traffic_out_human" />
    </div>

    <p v-if="!connStore.active.length" class="text-sm text-slate-500">{{ t('conns.none') }}</p>
    <div v-if="connStore.active.length" class="bg-slate-800 rounded-lg border border-slate-700 p-4">
      <h2 class="text-sm font-semibold text-slate-300 mb-3">{{ t('dashboard.currently_connected') }}</h2>
      <div class="space-y-2">
        <div
          v-for="c in connStore.active"
          :key="c.client_id"
          class="flex items-center gap-3 text-sm"
        >
          <span class="w-2 h-2 rounded-full bg-green-500" />
          <span class="text-cyan-300 font-mono">{{ c.common_name }}</span>
          <span class="text-slate-400">{{ c.virtual_addr }}</span>
          <span class="text-slate-500 ml-auto text-xs">{{ c.real_addr }}</span>
        </div>
      </div>
    </div>
  </div>
</template>