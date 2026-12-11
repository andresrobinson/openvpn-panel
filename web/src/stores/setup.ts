import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useAuthStore } from './auth'

const API_BASE = '/api'

export const useSetupStore = defineStore('setup', () => {
  const finished = ref(false)
  const mode = ref('')
  const loading = ref(false)
  const deployLogs = ref<string[]>([])
  const deployDone = ref(false)
  const deployError = ref('')

  async function checkStatus() {
    try {
      const res = await fetch(`${API_BASE}/setup/status`, {
        headers: { Authorization: `Bearer ${useAuthStore().token}` },
      })
      if (res.ok) {
        const data = await res.json()
        finished.value = data.finished
        mode.value = data.mode || ''
      }
    } catch {}
  }

  async function connect(data: any) {
    loading.value = true
    try {
      const auth = useAuthStore()
      const res = await fetch(`${API_BASE}/setup/connect`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${auth.token}`,
        },
        body: JSON.stringify(data),
      })
      if (!res.ok) throw new Error((await res.json()).error || 'connect failed')
      finished.value = true
      mode.value = 'connect'
      return await res.json()
    } finally {
      loading.value = false
    }
  }

  async function deploy(data: any) {
    loading.value = true
    deployLogs.value = []
    deployDone.value = false
    deployError.value = ''
    try {
      const auth = useAuthStore()
      const res = await fetch(`${API_BASE}/setup/deploy`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${auth.token}`,
        },
        body: JSON.stringify(data),
      })
      if (!res.ok) throw new Error((await res.json()).error || 'deploy failed')
      return await res.json()
    } finally {
      loading.value = false
    }
  }

  async function pollLogs(since: number): Promise<{lines: string[], total: number, done: boolean, error: string}> {
    const auth = useAuthStore()
    const res = await fetch(`${API_BASE}/setup/deploy/logs?since=${since}`, {
      headers: { Authorization: `Bearer ${auth.token}` },
    })
    if (!res.ok) return { lines: [], total: 0, done: false, error: '' }
    const data = await res.json()
    if (data.lines) {
      deployLogs.value = [...deployLogs.value, ...data.lines]
    }
    deployDone.value = data.done
    deployError.value = data.error || ''
    return data
  }

  return { finished, mode, loading, deployLogs, deployDone, deployError, checkStatus, connect, deploy, pollLogs }
})