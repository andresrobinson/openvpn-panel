import { ref } from 'vue'

const API_BASE = '/api'

async function errorText(res: Response) {
  try {
    const d = await res.clone().json()
    if (d && d.error) return String(d.error)
  } catch {}
  return `${res.status}: ${res.statusText}`
}

export function useApi() {
  const loading = ref(false)
  const error = ref<string | null>(null)

  async function get(path: string) {
    loading.value = true
    error.value = null
    try {
      const token = localStorage.getItem('token')
      const res = await fetch(`${API_BASE}${path}`, {
        headers: { Authorization: `Bearer ${token}` },
      })
      if (!res.ok) throw new Error(await errorText(res))
      return await res.json()
    } catch (e: any) {
      error.value = e.message
      throw e
    } finally {
      loading.value = false
    }
  }

  async function post(path: string, body?: any) {
    loading.value = true
    error.value = null
    try {
      const token = localStorage.getItem('token')
      const res = await fetch(`${API_BASE}${path}`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: body ? JSON.stringify(body) : undefined,
      })
      if (!res.ok) throw new Error(await errorText(res))
      return await res.json()
    } catch (e: any) {
      error.value = e.message
      throw e
    } finally {
      loading.value = false
    }
  }

  async function put(path: string, body: any) {
    loading.value = true
    error.value = null
    try {
      const token = localStorage.getItem('token')
      const res = await fetch(`${API_BASE}${path}`, {
        method: 'PUT',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify(body),
      })
      if (!res.ok) throw new Error(await errorText(res))
      return await res.json()
    } catch (e: any) {
      error.value = e.message
      throw e
    } finally {
      loading.value = false
    }
  }

  async function del(path: string) {
    loading.value = true
    error.value = null
    try {
      const token = localStorage.getItem('token')
      const res = await fetch(`${API_BASE}${path}`, {
        method: 'DELETE',
        headers: { Authorization: `Bearer ${token}` },
      })
      if (!res.ok) throw new Error(await errorText(res))
      return await res.json()
    } catch (e: any) {
      error.value = e.message
      throw e
    } finally {
      loading.value = false
    }
  }

  return { loading, error, get, post, put, del }
}