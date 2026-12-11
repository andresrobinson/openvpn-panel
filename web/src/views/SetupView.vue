<script setup lang="ts">
import { ref, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useSetupStore } from '../stores/setup'
import { useI18n } from '../composables/useI18n'

const router = useRouter()
const setup = useSetupStore()
const { t } = useI18n()

const step = ref<'choose' | 'pki' | 'connect' | 'deploy' | 'deploying' | 'deploy-done' | 'connect-result'>('choose')
const error = ref('')

// PKI step: how the panel may treat the certificate authority
const nextStep = ref<'connect' | 'deploy'>('connect')
const pkiChoice = ref<'readonly' | 'managed' | 'new'>('readonly')
const pkiPass = ref('')

const connMgmtAddr = ref('127.0.0.1:7505')
const connStatusFile = ref('')
const connServerHost = ref('')
const connServerPort = ref(1194)
const connProtocol = ref('udp')
const connCaCert = ref('')
const connCaKey = ref('')
const connCaPass = ref('')

const depServerHost = ref('')
const depServerPort = ref(1194)
const depProtocol = ref('udp')
const depDns = ref('8.8.8.8, 1.1.1.1')

let pollTimer: number | null = null

onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
})

async function openPki(next: 'connect' | 'deploy') {
  error.value = ''
  nextStep.value = next
  await setup.checkStatus()
  // Safe default: never touch a CA unless asked. Deploying a server needs signing.
  if (next === 'deploy') {
    pkiChoice.value = setup.pkiCaPresent ? 'managed' : 'new'
  } else {
    pkiChoice.value = 'readonly'
  }
  step.value = 'pki'
}

async function pickConnect() {
  await openPki('connect')
}

async function pickDeploy() {
  await openPki('deploy')
}

async function submitPki() {
  error.value = ''
  try {
    await setup.setPkiMode(pkiChoice.value, pkiPass.value)
    pkiPass.value = ''
    step.value = nextStep.value
  } catch (e: any) {
    error.value = e.message
  }
}

async function submitConnect() {
  error.value = ''
  try {
    await setup.connect({
      mgmt_addr: connMgmtAddr.value,
      status_file: connStatusFile.value || undefined,
      server_host: connServerHost.value || undefined,
      server_port: connServerPort.value || undefined,
      protocol: connProtocol.value || undefined,
      ca_cert_pem: connCaCert.value || undefined,
      ca_key_pem: connCaKey.value || undefined,
      ca_passphrase: connCaPass.value || undefined,
    })
    step.value = 'connect-result'
  } catch (e: any) {
    error.value = e.message
  }
}

async function submitDeploy() {
  error.value = ''
  if (!depServerHost.value) {
    error.value = t('setup.host_required')
    return
  }
  try {
    await setup.deploy({
      server_host: depServerHost.value,
      server_port: depServerPort.value,
      protocol: depProtocol.value,
      dns_servers: depDns.value,
    })
    step.value = 'deploying'
    startPolling()
  } catch (e: any) {
    error.value = e.message
  }
}

function startPolling() {
  pollTimer = window.setInterval(async () => {
    const data = await setup.pollLogs(setup.deployLogs.length)
    if (data.done) {
      if (pollTimer) clearInterval(pollTimer)
      if (data.error) {
        error.value = data.error
      }
      setup.finished = true
      setup.mode = 'deploy'
      step.value = 'deploy-done'
    }
  }, 1000)
}

function goToDashboard() {
  if (pollTimer) clearInterval(pollTimer)
  router.push('/')
}
</script>

<template>
  <div class="min-h-screen bg-slate-900 flex items-center justify-center p-6">
    <div class="w-full max-w-2xl">

      <div v-if="step === 'choose'" class="text-center">
        <h1 class="text-3xl font-bold text-cyan-400 mb-2">{{ t('setup.title') }}</h1>
        <p class="text-slate-400 mb-8">{{ t('setup.subtitle') }}</p>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
          <button @click="pickConnect"
            class="bg-slate-800 border border-slate-700 rounded-xl p-8 text-left hover:border-cyan-500 transition-all group">
            <div class="text-4xl mb-4 text-slate-500 group-hover:text-cyan-400">🔌</div>
            <h2 class="text-lg font-semibold text-white mb-2">{{ t('setup.connect_title') }}</h2>
            <p class="text-sm text-slate-400">{{ t('setup.connect_desc') }}</p>
          </button>

          <button @click="pickDeploy"
            class="bg-slate-800 border border-slate-700 rounded-xl p-8 text-left hover:border-green-500 transition-all group">
            <div class="text-4xl mb-4 text-slate-500 group-hover:text-green-400">🚀</div>
            <h2 class="text-lg font-semibold text-white mb-2">{{ t('setup.deploy_title') }}</h2>
            <p class="text-sm text-slate-400">{{ t('setup.deploy_desc') }}</p>
          </button>
        </div>
      </div>

      <div v-if="step === 'pki'" class="bg-slate-800 rounded-xl border border-slate-700 p-8">
        <h2 class="text-xl font-bold text-white mb-2">{{ t('setup.pki_title') }}</h2>
        <p class="text-sm text-slate-400 mb-6">{{ t('setup.pki_desc') }}</p>

        <div class="space-y-3">
          <label v-if="nextStep === 'connect'"
            class="block rounded-lg border p-4 cursor-pointer"
            :class="pkiChoice === 'readonly' ? 'border-cyan-500 bg-slate-700/50' : 'border-slate-700'">
            <input type="radio" value="readonly" v-model="pkiChoice" class="mr-2" />
            <span class="text-white font-medium">{{ t('setup.pki_readonly') }}</span>
            <span class="ml-2 text-xs text-cyan-400">{{ t('setup.pki_recommended') }}</span>
            <p class="text-xs text-slate-400 mt-1 ml-6">{{ t('setup.pki_readonly_desc') }}</p>
          </label>

          <label class="block rounded-lg border p-4"
            :class="[pkiChoice === 'managed' ? 'border-cyan-500 bg-slate-700/50' : 'border-slate-700',
                     setup.pkiCaPresent ? 'cursor-pointer' : 'opacity-50']">
            <input type="radio" value="managed" v-model="pkiChoice" :disabled="!setup.pkiCaPresent" class="mr-2" />
            <span class="text-white font-medium">{{ t('setup.pki_managed') }}</span>
            <p class="text-xs text-slate-400 mt-1 ml-6">
              {{ setup.pkiCaPresent ? t('setup.pki_managed_desc') : t('setup.pki_managed_none') }}
            </p>
          </label>

          <label class="block rounded-lg border p-4"
            :class="[pkiChoice === 'new' ? 'border-cyan-500 bg-slate-700/50' : 'border-slate-700',
                     !setup.pkiCaPresent ? 'cursor-pointer' : 'opacity-50']">
            <input type="radio" value="new" v-model="pkiChoice" :disabled="setup.pkiCaPresent" class="mr-2" />
            <span class="text-white font-medium">{{ t('setup.pki_new') }}</span>
            <p class="text-xs text-slate-400 mt-1 ml-6">
              {{ setup.pkiCaPresent ? t('setup.pki_new_blocked') : t('setup.pki_new_desc') }}
            </p>
          </label>
        </div>

        <div v-if="pkiChoice !== 'readonly'" class="mt-4">
          <label class="block text-xs text-slate-400 mb-1">{{ t('setup.ca_passphrase') }}</label>
          <input v-model="pkiPass" type="password"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
        </div>

        <p v-if="error" class="text-red-400 text-sm mt-4">{{ error }}</p>

        <div class="flex gap-3 mt-6">
          <button @click="step = 'choose'"
            class="px-4 py-2 rounded bg-slate-700 text-white text-sm hover:bg-slate-600 transition-colors">
            {{ t('setup.back') }}
          </button>
          <button @click="submitPki" :disabled="setup.loading"
            class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 disabled:opacity-50 transition-colors">
            {{ setup.loading ? t('setup.saving') : t('setup.continue') }}
          </button>
        </div>
      </div>

      <div v-if="step === 'connect'" class="bg-slate-800 rounded-xl border border-slate-700 p-8">
        <h2 class="text-xl font-bold text-white mb-6">{{ t('setup.connect_title') }}</h2>

        <div class="space-y-4">
          <div>
            <label class="block text-xs text-slate-400 mb-1">{{ t('setup.mgmt_addr') }}</label>
            <input v-model="connMgmtAddr" type="text"
              class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
              placeholder="127.0.0.1:7505" />
          </div>
          <div>
            <label class="block text-xs text-slate-400 mb-1">{{ t('setup.status_file') }}</label>
            <input v-model="connStatusFile" type="text"
              class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
              :placeholder="t('setup.status_file_placeholder')" />
          </div>
          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="block text-xs text-slate-400 mb-1">{{ t('setup.server_host') }}</label>
              <input v-model="connServerHost" type="text"
                class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
                placeholder="vpn.example.com" />
            </div>
            <div>
              <label class="block text-xs text-slate-400 mb-1">{{ t('setup.server_port') }}</label>
              <input v-model.number="connServerPort" type="number"
                class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
            </div>
          </div>

          <div v-if="setup.pkiCanSign" class="border-t border-slate-700 pt-4 mt-6">
            <h3 class="text-sm font-semibold text-slate-300 mb-3">{{ t('setup.import_ca') }}</h3>
            <div>
              <label class="block text-xs text-slate-400 mb-1">CA Cert (PEM)</label>
              <textarea v-model="connCaCert" rows="4"
                class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-xs font-mono focus:border-cyan-500 focus:outline-none"
                placeholder="-----BEGIN CERTIFICATE-----"></textarea>
            </div>
            <div class="mt-3">
              <label class="block text-xs text-slate-400 mb-1">CA Key (PEM)</label>
              <textarea v-model="connCaKey" rows="4"
                class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-xs font-mono focus:border-cyan-500 focus:outline-none"
                placeholder="-----BEGIN RSA PRIVATE KEY-----"></textarea>
            </div>
            <div class="mt-3">
              <label class="block text-xs text-slate-400 mb-1">{{ t('setup.ca_passphrase') }}</label>
              <input v-model="connCaPass" type="password"
                class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
            </div>
          </div>
        </div>

        <p v-if="error" class="text-red-400 text-sm mt-4">{{ error }}</p>

        <div class="flex gap-3 mt-6">
          <button @click="step = 'pki'"
            class="px-4 py-2 rounded bg-slate-700 text-white text-sm hover:bg-slate-600 transition-colors">
            {{ t('setup.back') }}
          </button>
          <button @click="submitConnect" :disabled="setup.loading"
            class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 disabled:opacity-50 transition-colors">
            {{ setup.loading ? t('setup.saving') : t('setup.connect_btn') }}
          </button>
        </div>
      </div>

      <div v-if="step === 'deploy'" class="bg-slate-800 rounded-xl border border-slate-700 p-8">
        <h2 class="text-xl font-bold text-white mb-6">{{ t('setup.deploy_title') }}</h2>

        <div class="space-y-4">
          <div>
            <label class="block text-xs text-slate-400 mb-1">{{ t('setup.server_host') }}</label>
            <input v-model="depServerHost" type="text"
              class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
              placeholder="vpn.example.com" />
          </div>
          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="block text-xs text-slate-400 mb-1">{{ t('setup.server_port') }}</label>
              <input v-model.number="depServerPort" type="number"
                class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
            </div>
            <div>
              <label class="block text-xs text-slate-400 mb-1">{{ t('setup.protocol') }}</label>
              <select v-model="depProtocol"
                class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none">
                <option value="udp">UDP</option>
                <option value="tcp">TCP</option>
              </select>
            </div>
          </div>
          <div>
            <label class="block text-xs text-slate-400 mb-1">{{ t('setup.dns_servers') }}</label>
            <input v-model="depDns" type="text"
              class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
              placeholder="8.8.8.8, 1.1.1.1" />
          </div>
        </div>

        <p v-if="error" class="text-red-400 text-sm mt-4">{{ error }}</p>

        <div class="flex gap-3 mt-6">
          <button @click="step = 'pki'"
            class="px-4 py-2 rounded bg-slate-700 text-white text-sm hover:bg-slate-600 transition-colors">
            {{ t('setup.back') }}
          </button>
          <button @click="submitDeploy" :disabled="setup.loading"
            class="px-4 py-2 rounded bg-green-600 text-white text-sm hover:bg-green-500 disabled:opacity-50 transition-colors">
            {{ setup.loading ? t('setup.saving') : t('setup.deploy_btn') }}
          </button>
        </div>
      </div>

      <div v-if="step === 'deploying'" class="bg-slate-800 rounded-xl border border-slate-700 p-8">
        <h2 class="text-xl font-bold text-white mb-4">{{ t('setup.deploy_title') }}</h2>
        <div class="bg-slate-900 rounded-lg p-4 font-mono text-xs h-64 overflow-auto mb-4">
          <div v-for="(line, i) in setup.deployLogs" :key="i" class="py-0.5 text-green-400">
            &gt; {{ line }}
          </div>
          <div v-if="!setup.deployLogs.length" class="text-slate-500">Preparing...</div>
        </div>
        <div class="flex items-center gap-2 text-sm text-slate-400">
          <span class="w-2 h-2 rounded-full bg-cyan-500 animate-pulse" />
          {{ t('setup.deploying') }}
        </div>
      </div>

      <div v-if="step === 'deploy-done'" class="bg-slate-800 rounded-xl border border-slate-700 p-8 text-center">
        <div class="text-5xl mb-4">✅</div>
        <h2 class="text-xl font-bold text-white mb-2">{{ t('setup.done_title') }}</h2>
        <p class="text-slate-400 mb-6">{{ t('setup.done_desc') }}</p>
        <div v-if="setup.deployLogs.length" class="bg-slate-900 rounded-lg p-4 font-mono text-xs h-40 overflow-auto mb-6 text-left">
          <div v-for="(line, i) in setup.deployLogs" :key="i" class="py-0.5 text-green-400">&gt; {{ line }}</div>
        </div>
        <button @click="goToDashboard"
          class="px-6 py-3 rounded bg-cyan-600 text-white font-medium hover:bg-cyan-500 transition-colors">
          {{ t('setup.go_dashboard') }}
        </button>
      </div>

      <div v-if="step === 'connect-result'" class="bg-slate-800 rounded-xl border border-slate-700 p-8 text-center">
        <div class="text-5xl mb-4">✅</div>
        <h2 class="text-xl font-bold text-white mb-2">{{ t('setup.done_title') }}</h2>
        <p class="text-slate-400 mb-6">{{ t('setup.done_desc') }}</p>
        <button @click="goToDashboard"
          class="px-6 py-3 rounded bg-cyan-600 text-white font-medium hover:bg-cyan-500 transition-colors">
          {{ t('setup.go_dashboard') }}
        </button>
      </div>

    </div>
  </div>
</template>