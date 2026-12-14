<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'
import QrCode from '../components/QrCode.vue'
import { useTheme, accents, accentColors } from '../composables/useTheme'

const { get, put, post } = useApi()
const { t } = useI18n()
const { theme, accent, setTheme, setAccent } = useTheme()
const tabs = [
  { id: 'client', label: 'settings.tab_client' },
  { id: 'ipv6', label: 'settings.tab_ipv6' },
  { id: 'certs', label: 'settings.tab_certs' },
  { id: 'security', label: 'settings.tab_security' },
  { id: 'maintenance', label: 'settings.tab_maintenance' },
  { id: 'appearance', label: 'settings.tab_appearance' },
] as const
const tab = ref<string>(
  tabs.some((x) => x.id === location.hash.slice(1)) ? location.hash.slice(1) : 'client',
)
function pick(id: string) {
  tab.value = id
  history.replaceState(null, '', '#' + id)
}
const settings = ref<Record<string, string>>({})

const srv = ref<any>({})
const prefilled = ref(false)
const canSign = ref(true)

onMounted(async () => {
  settings.value = await get('/settings/')
  try { srv.value = await get('/server/info') } catch {}
  // Offer what was detected for anything not set yet; nothing is saved until you press Save.
  const s = settings.value
  const d: string[] = []
  if (!s.server_port && srv.value.port) { s.server_port = String(srv.value.port); d.push('port') }
  if (!s.protocol && srv.value.proto) { s.protocol = detectedProto(); d.push('protocol') }
  if (!s.server_host && srv.value.suggested_host) { s.server_host = srv.value.suggested_host; d.push('host') }
  prefilled.value = d.length > 0
  try { canSign.value = !!(await get('/setup/status')).pki?.can_sign } catch {}
})

// What the detected OpenVPN server uses, offered as the default for client files.
const detectedProto = () => String(srv.value.proto || '').replace(/6$/, '') || 'udp'

const editable = ['server_host', 'server_port', 'protocol', 'dns_servers', 'update_check']

async function save() {
  // Only the fields shown here may be written; the server rejects anything else.
  const body: Record<string, string> = {}
  for (const k of editable) {
    const v = settings.value[k]
    if (v !== undefined && v !== '') body[k] = String(v)
  }
  await put('/settings/', body)
}

// --- IPv6 handling: read-only findings and lines to paste ------------------------
const v6 = () => srv.value.ipv6 || {}
const v6Msg = ref('')
const copied = ref(-1)

async function setIpv6Policy(ev: Event) {
  const policy = (ev.target as HTMLSelectElement).value
  v6Msg.value = ''
  await put('/settings/', { ipv6_policy: policy })
  try { srv.value = await get('/server/info') } catch {}
  v6Msg.value = t('ipv6.saved')
}

async function copyLines(lines: string[], i: number) {
  try {
    await navigator.clipboard.writeText(lines.join('\n') + '\n')
    copied.value = i
    setTimeout(() => { if (copied.value === i) copied.value = -1 }, 1500)
  } catch {}
}

// --- account security: password and two-factor ---------------------------------
const msg = ref('')
const msgErr = ref(false)
const curPw = ref('')
const newPw = ref('')
const totpEnabled = ref(false)
const totpPw = ref('')
const totpSecret = ref('')
const totpUri = ref('')
const totpCode = ref('')

// Download of a copy of the panel database (needs the password again).
const bkPw = ref('')
const bkMsg = ref('')
const bkErr = ref(false)
async function downloadBackup() {
  bkMsg.value = ''
  const res = await fetch('/api/backup', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${localStorage.getItem('token')}` },
    body: JSON.stringify({ password: bkPw.value }),
  })
  if (!res.ok) {
    bkErr.value = true
    bkMsg.value = (await res.json().catch(() => ({}))).error || res.statusText
    return
  }
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = `ovpn-panel-${new Date().toISOString().slice(0, 10)}.db`
  a.click()
  URL.revokeObjectURL(url)
  bkPw.value = ''
  bkErr.value = false
  bkMsg.value = t('backup.done')
}

async function call(path: string, body: any) {
  const res = await fetch(`/api${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${localStorage.getItem('token')}` },
    body: JSON.stringify(body),
  })
  const data = await res.json().catch(() => ({}))
  msgErr.value = !res.ok
  msg.value = res.ok ? '' : data.error || res.statusText
  return res.ok ? data : null
}

async function loadSecurity() {
  const res = await fetch('/api/auth/me/security', { headers: { Authorization: `Bearer ${localStorage.getItem('token')}` } })
  if (res.ok) totpEnabled.value = (await res.json()).totp_enabled
}

async function changePassword() {
  if (await call('/auth/password', { current: curPw.value, new: newPw.value })) {
    curPw.value = newPw.value = ''
    msg.value = t('security.password_changed')
  }
}

async function startTotp() {
  const d = await call('/auth/totp/setup', { password: totpPw.value })
  if (d) {
    totpSecret.value = d.secret
    totpUri.value = d.otpauth_uri
    totpPw.value = ''
  }
}

async function enableTotp() {
  if (await call('/auth/totp/enable', { code: totpCode.value })) {
    totpSecret.value = totpUri.value = totpCode.value = ''
    totpEnabled.value = true
    msg.value = t('security.totp_enabled')
  }
}

async function disableTotp() {
  if (await call('/auth/totp/disable', { password: totpPw.value, code: totpCode.value })) {
    totpPw.value = totpCode.value = ''
    totpEnabled.value = false
    msg.value = t('security.totp_disabled')
  }
}

// --- updates: check only; installing is a deliberate root action -----------------
const upd = ref<any>({})
const updBusy = ref(false)

async function loadUpdate() {
  try { upd.value = await get('/update/') } catch {}
}

const inst = ref<any>({ installed: false, pending: false, status: null })
const instPw = ref('')
const instUnsigned = ref(false)
const instMsg = ref('')
const instBusy = ref(false)
let instTimer: any = null
const canInstall = () => upd.value.available || (upd.value.latest && !upd.value.comparable)
const running = () =>
  inst.value.pending || (inst.value.status?.state === 'running' && Date.now() - Date.parse(inst.value.status.started) < 20 * 60 * 1000)

async function loadInstall() {
  try {
    inst.value = await get('/update/install')
  } catch {
    // the panel restarts during an update: keep polling
  }
}
function pollInstall() {
  if (instTimer) return
  instTimer = setInterval(async () => {
    await loadInstall()
    if (inst.value.status?.state === 'done') {
      clearInterval(instTimer)
      instTimer = null
      setTimeout(() => location.reload(), 2500)
    } else if (!running()) {
      clearInterval(instTimer)
      instTimer = null
    }
  }, 2000)
}
async function installUpdate() {
  instMsg.value = ''
  instBusy.value = true
  try {
    const res = await fetch('/api/update/install', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${localStorage.getItem('token')}` },
      body: JSON.stringify({ password: instPw.value, allow_unsigned: instUnsigned.value }),
    })
    const data = await res.json().catch(() => ({}))
    if (!res.ok) {
      instMsg.value = data.error || t('update.failed')
      return
    }
    instPw.value = ''
    inst.value = { ...inst.value, pending: true, status: null }
    pollInstall()
  } finally {
    instBusy.value = false
  }
}

async function checkUpdate() {
  updBusy.value = true
  try { upd.value = await post('/update/check') } catch { upd.value = { ...upd.value, error: t('update.failed') } }
  finally { updBusy.value = false }
}

async function toggleAutoCheck(ev: Event) {
  const on = (ev.target as HTMLInputElement).checked
  settings.value.update_check = on ? 'on' : 'off'
  await put('/settings/', { update_check: settings.value.update_check })
}

// --- certificate management (Easy-RSA helper) ------------------------------------
const pkiSt = ref<any>({})
const pkiMsg = ref('')
const pkiBusy = ref(false)

async function loadPki() {
  try { pkiSt.value = await get('/setup/status') } catch {}
}

async function setPki(mode: string) {
  if (mode === 'easyrsa' && !confirm(t('pkimgmt.confirm_on'))) return
  pkiBusy.value = true
  pkiMsg.value = ''
  const res = await fetch('/api/setup/pki-mode', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${localStorage.getItem('token')}` },
    body: JSON.stringify({ mode }),
  })
  const data = await res.json().catch(() => ({}))
  pkiMsg.value = res.ok ? '' : data.error || res.statusText
  pkiBusy.value = false
  await loadPki()
}

onMounted(() => { loadSecurity(); loadUpdate(); loadPki(); loadInstall().then(() => { if (running()) pollInstall() }) })
</script>

<template>
  <div>
    <h1 class="text-xl font-bold mb-6">{{ t('settings.title') }}</h1>

    <div class="flex gap-1 border-b border-slate-700 mb-6 overflow-x-auto" role="tablist">
      <button v-for="x in tabs" :key="x.id" role="tab" :aria-selected="tab === x.id" @click="pick(x.id)"
        class="px-4 py-2 text-sm whitespace-nowrap border-b-2 -mb-px transition-colors"
        :class="tab === x.id ? 'border-cyan-500 text-cyan-400' : 'border-transparent text-slate-400 hover:text-white'">
        {{ t(x.label) }}
      </button>
    </div>

    <div v-show="tab === 'client'" role="tabpanel">
    <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-lg">
      <h2 class="text-sm font-semibold text-slate-200 mb-1">{{ t('settings.client_title') }}</h2>
      <p class="text-xs text-slate-400 mb-3">{{ t('settings.client_help') }}</p>
      <p v-if="!canSign" class="text-xs text-yellow-400 mb-3">{{ t('settings.client_readonly') }}</p>
      <p v-if="prefilled" class="text-xs text-cyan-300 mb-3">{{ t('settings.prefilled') }}</p>
      <div class="space-y-4">
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('settings.server_host') }}</label>
          <input
            v-model="settings.server_host"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            placeholder="vpn.example.com"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('settings.server_port') }}</label>
          <input
            v-model="settings.server_port"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            :placeholder="srv.port || '1194'"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('settings.protocol') }}</label>
          <select
            v-model="settings.protocol"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
          >
            <option value="">{{ t('settings.protocol_detected') }} ({{ detectedProto().toUpperCase() }})</option>
            <option value="udp">UDP</option>
            <option value="tcp">TCP</option>
          </select>
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('settings.dns_servers') }}</label>
          <input
            v-model="settings.dns_servers"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            placeholder="8.8.8.8, 1.1.1.1"
          />
        </div>
        <button
          @click="save"
          class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 transition-colors"
        >
          {{ t('settings.save') }}
        </button>
      </div>
    </div>
    </div>

    <div v-show="tab === 'ipv6'" role="tabpanel">
    <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-2xl space-y-4">
      <div>
        <h2 class="text-sm font-semibold text-slate-200 mb-1">{{ t('ipv6.title') }}</h2>
        <p class="text-xs text-slate-400">{{ t('ipv6.help') }}</p>
      </div>

      <p class="text-xs">
        {{ t('ipv6.state') }}:
        <span class="px-2 py-0.5 rounded"
          :class="['tunneled', 'blocked'].includes(v6().state?.value) ? 'bg-green-900 text-green-300'
            : v6().state?.value === 'unknown' ? 'bg-slate-700 text-slate-200' : 'bg-yellow-900 text-yellow-300'">
          {{ t('ipv6.state_' + (v6().state?.value || 'unknown')) }}
        </span>
      </p>
      <p v-if="v6().state?.value && v6().state?.confirmed === false" class="text-xs text-slate-400">{{ t('ipv6.unverified') }}</p>

      <div v-if="v6().problems?.length">
        <p class="text-xs text-slate-400 mb-1">{{ t('ipv6.problems') }}</p>
        <ul class="text-xs text-yellow-400 list-disc ml-5 space-y-1">
          <li v-for="p in v6().problems" :key="p">{{ p }}</li>
        </ul>
      </div>

      <div>
        <label class="block text-xs text-slate-400 mb-1">{{ t('ipv6.policy') }}</label>
        <select :value="v6().policy || 'auto'" @change="setIpv6Policy"
          class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none">
          <option value="auto">{{ t('ipv6.policy_auto') }}</option>
          <option value="tunnel">{{ t('ipv6.policy_tunnel') }}</option>
          <option value="block">{{ t('ipv6.policy_block') }}</option>
        </select>
        <p v-if="v6Msg" class="text-xs text-green-400 mt-1">{{ v6Msg }}</p>
      </div>

      <div>
        <h3 class="text-xs font-semibold text-slate-300 mb-2">{{ t('ipv6.fix_title') }}</h3>
        <p v-if="!v6().advice?.length" class="text-xs text-slate-400">{{ t('ipv6.nothing') }}</p>
        <div v-for="(a, i) in v6().advice" :key="i" class="border border-slate-600 rounded p-3 mb-3 space-y-2">
          <p class="text-xs text-slate-200 font-semibold">{{ a.title }}</p>
          <p class="text-[11px] text-slate-400">
            {{ t('ipv6.where') }}: <code class="text-cyan-300">{{ a.where === 'shell' ? 'shell (root)' : a.where }}</code>
          </p>
          <pre class="rounded bg-slate-900 p-2 text-[11px] text-cyan-300 overflow-auto whitespace-pre-wrap break-all">{{ a.lines.join('\n') }}</pre>
          <p v-if="a.note" class="text-[11px] text-slate-500">{{ a.note }}</p>
          <button @click="copyLines(a.lines, i)"
            class="px-3 py-1 rounded bg-slate-600 text-white text-xs hover:bg-slate-500 transition-colors">
            {{ copied === i ? t('ipv6.copied') : t('ipv6.copy') }}
          </button>
        </div>
        <p v-if="v6().advice?.length" class="text-[11px] text-slate-500">{{ t('ipv6.after') }}</p>
      </div>
    </div>
    </div>

    <div v-show="tab === 'certs'" role="tabpanel">
    <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-lg">
      <h2 class="text-sm font-semibold text-slate-200 mb-1">{{ t('pkimgmt.title') }}</h2>
      <p class="text-xs text-slate-400 mb-3">{{ t('pkimgmt.help') }}</p>
      <p class="text-xs mb-3">
        {{ t('pkimgmt.mode') }}:
        <span class="px-2 py-0.5 rounded"
          :class="pkiSt.pki?.mode === 'easyrsa' ? 'bg-green-900 text-green-300' : 'bg-slate-700 text-slate-200'">
          {{ pkiSt.pki?.mode === 'easyrsa' ? t('pkimgmt.on') : pkiSt.pki?.mode === 'readonly' ? t('pkimgmt.readonly') : pkiSt.pki?.mode }}
        </span>
      </p>
      <p v-if="pkiMsg" class="text-xs text-red-400 mb-3">{{ pkiMsg }}</p>
      <ul v-if="pkiSt.helper?.checks" class="text-xs mb-3 space-y-1">
        <li v-for="c in pkiSt.helper.checks" :key="c.name" :class="c.ok ? 'text-slate-400' : 'text-red-400'">
          {{ c.ok ? '✓' : '✗' }} {{ c.name }}<span v-if="!c.ok && c.detail"> — {{ c.detail }}</span>
        </li>
      </ul>
      <p v-if="pkiSt.pki?.mode !== 'easyrsa' && !pkiSt.helper?.configured" class="text-xs text-slate-400 mb-3">
        {{ t('pkimgmt.install') }} <code class="text-cyan-300">sudo ovpn-panel -install-managed</code>
      </p>
      <p v-else-if="pkiSt.helper?.error" class="text-xs text-yellow-400 mb-3">
        {{ t('pkimgmt.unreachable') }} <code class="text-cyan-300">sudo ovpn-panel -install-managed</code>
      </p>
      <div class="flex gap-3">
        <button v-if="pkiSt.pki?.mode !== 'easyrsa' && pkiSt.helper?.configured && !pkiSt.helper?.error"
          @click="setPki('easyrsa')" :disabled="pkiBusy"
          class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 disabled:opacity-50 transition-colors">
          {{ t('pkimgmt.enable') }}
        </button>
        <button v-if="pkiSt.pki?.mode === 'easyrsa'" @click="setPki('readonly')" :disabled="pkiBusy"
          class="px-4 py-2 rounded bg-slate-600 text-white text-sm hover:bg-slate-500 disabled:opacity-50 transition-colors">
          {{ t('pkimgmt.disable') }}
        </button>
      </div>
    </div>
    </div>

    <div v-show="tab === 'security'" role="tabpanel">
    <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-lg">
      <h2 class="text-sm font-semibold text-slate-200 mb-4">{{ t('security.title') }}</h2>
      <p v-if="msg" class="text-xs mb-3" :class="msgErr ? 'text-red-400' : 'text-green-400'">{{ msg }}</p>

      <div class="space-y-3 mb-6">
        <label class="block text-xs text-slate-400">{{ t('security.change_password') }}</label>
        <input v-model="curPw" type="password" autocomplete="current-password" :placeholder="t('security.current')"
          class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
        <input v-model="newPw" type="password" autocomplete="new-password" :placeholder="t('security.new_hint')"
          class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
        <button @click="changePassword" class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 transition-colors">
          {{ t('security.change_password') }}
        </button>
      </div>

      <div class="space-y-3 border-t border-slate-700 pt-4">
        <label class="block text-xs text-slate-400">
          {{ t('security.totp') }}: <span :class="totpEnabled ? 'text-green-400' : 'text-yellow-400'">{{ totpEnabled ? t('security.on') : t('security.off') }}</span>
        </label>

        <template v-if="!totpEnabled && !totpSecret">
          <input v-model="totpPw" type="password" :placeholder="t('security.current')"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
          <button @click="startTotp" class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 transition-colors">
            {{ t('security.totp_start') }}
          </button>
        </template>

        <template v-if="totpSecret">
          <p class="text-xs text-slate-400">{{ t('security.totp_scan') }}</p>
          <QrCode :text="totpUri" :size="200" />
          <p class="text-xs text-slate-500">{{ t('security.totp_manual') }}</p>
          <code class="block break-all rounded bg-slate-900 p-2 text-xs text-cyan-300">{{ totpSecret }}</code>
          <code class="block break-all rounded bg-slate-900 p-2 text-[10px] text-slate-500">{{ totpUri }}</code>
          <input v-model="totpCode" type="text" inputmode="numeric" maxlength="6" :placeholder="t('security.code')"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
          <button @click="enableTotp" class="px-4 py-2 rounded bg-green-600 text-white text-sm hover:bg-green-500 transition-colors">
            {{ t('security.totp_confirm') }}
          </button>
        </template>

        <template v-if="totpEnabled">
          <input v-model="totpPw" type="password" :placeholder="t('security.current')"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
          <input v-model="totpCode" type="text" inputmode="numeric" maxlength="6" :placeholder="t('security.code')"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
          <button @click="disableTotp" class="px-4 py-2 rounded bg-red-800 text-white text-sm hover:bg-red-700 transition-colors">
            {{ t('security.totp_disable') }}
          </button>
        </template>
      </div>
    </div>
    </div>

    <div v-show="tab === 'maintenance'" role="tabpanel">
    <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-lg">
      <h2 class="text-sm font-semibold text-slate-200 mb-4">{{ t('update.title') }}</h2>
      <p class="text-xs text-slate-400 mb-3">{{ t('update.current') }}: <span class="text-slate-200">{{ upd.current || '?' }}</span></p>
      <p v-if="upd.error" class="text-xs text-red-400 mb-3">{{ upd.error }}</p>
      <p v-else-if="upd.available" class="text-xs text-green-400 mb-3">
        {{ t('update.available') }}: {{ upd.latest }}
        <a v-if="upd.url" :href="upd.url" target="_blank" rel="noopener noreferrer" class="underline ml-1">{{ t('update.notes') }}</a>
      </p>
      <p v-else-if="upd.latest && upd.comparable" class="text-xs text-slate-400 mb-3">{{ t('update.up_to_date') }} ({{ upd.latest }})</p>
      <p v-else-if="upd.latest" class="text-xs text-yellow-400 mb-3">{{ t('update.dev_build') }} ({{ upd.latest }})</p>
      <p v-if="upd.available && !inst.installed" class="text-xs text-slate-400 mb-3">
        {{ t('update.how') }} <code class="text-cyan-300">sudo bash install.sh --update</code>
      </p>
      <p v-if="!upd.signed" class="text-xs text-yellow-400 mb-3">{{ t('update.unsigned') }}</p>
      <div v-if="canInstall()" class="border border-slate-600 rounded p-3 mb-4 space-y-2">
        <template v-if="inst.installed">
          <template v-if="running()">
            <p class="text-xs text-cyan-300">{{ t('update.installing') }}</p>
          </template>
          <template v-else>
            <p v-if="inst.status?.state === 'failed'" class="text-xs text-red-400">{{ t('update.last_failed') }}: {{ inst.status.message }}</p>
            <p v-else-if="inst.status?.state === 'done'" class="text-xs text-green-400">{{ t('update.done') }} {{ inst.status.to }}</p>
            <input v-model="instPw" type="password" autocomplete="current-password" :placeholder="t('security.current')"
              class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
            <label v-if="!upd.signed" class="flex items-center gap-2 text-xs text-yellow-400">
              <input type="checkbox" v-model="instUnsigned" class="rounded" /> {{ t('update.allow_unsigned') }}
            </label>
            <button @click="installUpdate" :disabled="instBusy || !instPw || (!upd.signed && !instUnsigned)"
              class="px-4 py-2 rounded bg-green-600 text-white text-sm hover:bg-green-500 disabled:opacity-50 transition-colors">
              {{ t('update.install') }}
            </button>
            <p class="text-[11px] text-slate-500">{{ t('update.install_help') }}</p>
          </template>
          <p v-if="instMsg" class="text-xs text-red-400">{{ instMsg }}</p>
          <pre v-if="inst.status?.log?.length" class="text-[11px] text-slate-400 max-h-40 overflow-auto whitespace-pre-wrap">{{ inst.status.log.join('\n') }}</pre>
        </template>
        <p v-else class="text-xs text-slate-400">
          {{ t('update.enable_hint') }} <code class="text-cyan-300">sudo ovpn-panel -install-updater</code>
        </p>
      </div>
      <div class="flex items-center gap-4">
        <button @click="checkUpdate" :disabled="updBusy"
          class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 disabled:opacity-50 transition-colors">
          {{ updBusy ? t('update.checking') : t('update.check') }}
        </button>
        <label class="flex items-center gap-2 text-xs text-slate-400">
          <input type="checkbox" :checked="settings.update_check === 'on'" @change="toggleAutoCheck" class="rounded" />
          {{ t('update.auto') }}
        </label>
      </div>
      <p class="text-[11px] text-slate-500 mt-3">{{ t('update.privacy') }}</p>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-lg mt-6 space-y-3">
      <h2 class="text-sm font-semibold text-slate-300">{{ t('backup.title') }}</h2>
      <p class="text-xs text-slate-400">{{ t('backup.help') }}</p>
      <input v-model="bkPw" type="password" autocomplete="current-password" :placeholder="t('security.current')"
        class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
      <button @click="downloadBackup" class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 transition-colors">
        {{ t('backup.download') }}
      </button>
      <p v-if="bkMsg" class="text-xs" :class="bkErr ? 'text-red-400' : 'text-green-400'">{{ bkMsg }}</p>
    </div>
    </div>

    <div v-show="tab === 'appearance'" role="tabpanel">
      <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-lg space-y-5">
        <div>
          <h2 class="text-sm font-semibold text-slate-200 mb-2">{{ t('appearance.mode') }}</h2>
          <div class="flex gap-2">
            <button v-for="m in (['dark', 'light'] as const)" :key="m" @click="setTheme(m)"
              class="px-4 py-2 rounded text-sm border transition-colors"
              :class="theme === m ? 'border-cyan-500 text-cyan-400' : 'border-slate-600 text-slate-400 hover:text-white'">
              {{ t('appearance.' + m) }}
            </button>
          </div>
        </div>
        <div>
          <h2 class="text-sm font-semibold text-slate-200 mb-2">{{ t('appearance.accent') }}</h2>
          <div class="flex gap-3">
            <button v-for="a in accents" :key="a" @click="setAccent(a)" :title="t('appearance.' + a)" :aria-label="t('appearance.' + a)"
              class="w-9 h-9 rounded-full border-2 transition-transform hover:scale-110"
              :style="{ background: accentColors[a] }"
              :class="accent === a ? 'border-white ring-2 ring-slate-500' : 'border-transparent'"></button>
          </div>
          <p class="text-xs text-slate-400 mt-3">{{ t('appearance.help') }}</p>
        </div>
      </div>
    </div>
  </div>
</template>