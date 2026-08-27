import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useAuthStore } from './auth'

const API_BASE = '/api'

export const useSetupStore = defineStore('setup', () => {
  const finished = ref(false)
  const mode = ref('')
  const loading = ref(false)

  async function checkStatus() {
    try {
      const res = await fetch(`${API_BASE}/setup/status`)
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
      finished.value = true
      mode.value = 'deploy'
      return await res.json()
    } finally {
      loading.value = false
    }
  }

  return { finished, mode, loading, checkStatus, connect, deploy }
})