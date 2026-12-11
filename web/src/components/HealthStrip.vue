<script setup lang="ts">
// One row of at-a-glance health chips for the dashboard.
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'

const { get } = useApi()
const { t } = useI18n()
const s = ref<any>(null)
const failed = ref(false)
let timer: any

async function load() {
  try { s.value = await get('/health/summary'); failed.value = false } catch { failed.value = true }
}
onMounted(() => { load(); timer = setInterval(load, 30000) })
onBeforeUnmount(() => clearInterval(timer))

type Tone = 'ok' | 'warn' | 'bad' | 'info'
interface Chip { label: string; value: string; tone: Tone }

const chips = computed<Chip[]>(() => {
  if (!s.value) return []
  const v = s.value, out: Chip[] = []
  out.push({ label: t('health.openvpn'), value: v.openvpn?.state || t('health.not_detected'), tone: v.openvpn?.state === 'active' ? 'ok' : 'bad' })
  const sf = v.status_file
  out.push({ label: t('health.status_file'), value: sf?.ok ? t('health.readable') : (sf?.error || t('health.unreadable')), tone: sf?.ok ? 'ok' : 'bad' })
  if (v.helper?.active) {
    out.push({ label: t('health.cert_manager'), value: v.helper.ok ? t('health.ok') : (v.helper.error || t('health.problem')), tone: v.helper.ok ? 'ok' : 'bad' })
    if (typeof v.helper.crl_days_left === 'number') {
      const d = v.helper.crl_days_left
      out.push({ label: t('health.crl'), value: t('health.days', { n: d }), tone: d < 14 ? 'bad' : d < 45 ? 'warn' : 'ok' })
    }
  } else {
    out.push({ label: t('health.cert_manager'), value: t('health.readonly'), tone: 'info' })
  }
  if (typeof v.certs?.server_days_left === 'number') {
    const d = v.certs.server_days_left
    out.push({ label: t('health.server_cert'), value: d < 0 ? t('health.expired') : t('health.days', { n: d }), tone: d < 14 ? 'bad' : d < 60 ? 'warn' : 'ok' })
  }
  const exp = (v.certs?.expired || 0), soon = (v.certs?.expiring_30_days || 0)
  out.push({ label: t('health.client_certs'), value: exp ? t('health.n_expired', { n: exp }) : soon ? t('health.n_expiring', { n: soon }) : t('health.all_valid'), tone: exp ? 'bad' : soon ? 'warn' : 'ok' })
  if (v.update?.available) out.push({ label: t('health.update'), value: v.update.latest, tone: 'info' })
  return out
})

const tones: Record<Tone, string> = {
  ok: 'bg-green-900 text-green-300',
  warn: 'bg-yellow-900 text-yellow-300',
  bad: 'bg-red-900 text-red-300',
  info: 'bg-slate-700 text-slate-200',
}
</script>

<template>
  <div class="mb-6">
    <p v-if="failed" class="text-xs text-red-400">{{ t('health.load_failed') }}</p>
    <div class="flex flex-wrap gap-2">
      <div v-for="c in chips" :key="c.label" class="rounded-lg border border-slate-700 bg-slate-800 px-3 py-2">
        <div class="text-[11px] text-slate-400">{{ c.label }}</div>
        <span class="inline-block mt-0.5 px-2 py-0.5 rounded text-xs" :class="tones[c.tone]">{{ c.value }}</span>
      </div>
    </div>
  </div>
</template>
