<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get } = useApi()
const { t } = useI18n()
const info = ref<any>({})

onMounted(async () => {
  info.value = await get('/server/info')
})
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
          <span class="px-2 py-0.5 rounded text-xs"
            :class="info.status === 'active' ? 'bg-green-900 text-green-300' : 'bg-yellow-900 text-yellow-300'">
            {{ info.status }}
          </span>
        </div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.listen') }}</div>
        <div class="text-white font-mono text-xs">{{ info.port || '-' }} / {{ info.proto || '-' }}</div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.status_file') }}</div>
        <div class="text-white font-mono text-xs break-all">{{ info.status_file || '-' }}</div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.pki') }}</div>
        <div class="text-white font-mono text-xs break-all">{{ info.pki_dir || '-' }}</div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.crl') }}</div>
        <div class="text-white font-mono text-xs break-all">{{ info.crl || '-' }}</div>
      </div>
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
        <div class="text-xs text-slate-400">{{ t('server.os') }}</div>
        <div class="text-white text-xs">{{ info.os || '-' }}</div>
      </div>
    </div>

    <p class="text-xs text-slate-400">{{ t('server.readonly_note') }}</p>
  </div>
</template>