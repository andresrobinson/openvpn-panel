import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

const API_BASE = '/api'

export const useAuthStore = defineStore('auth', () => {
  const token = ref(localStorage.getItem('token') || '')
  const username = ref('')
  const isLoggedIn = computed(() => !!token.value)

  async function login(user: string, pass: string, totp?: string) {
    const res = await fetch(`${API_BASE}/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: user, password: pass, totp_code: totp || undefined }),
    })
    if (!res.ok) {
      const body = await res.json().catch(() => ({}))
      const err: any = new Error(body.error || 'login failed')
      err.totpRequired = !!body.totp_required
      err.status = res.status
      throw err
    }
    const data = await res.json()
    token.value = data.token
    username.value = data.user?.username || user
    localStorage.setItem('token', data.token)
    return data
  }

  async function logout() {
    // End the session on the server too, so a copied token stops working.
    const old = token.value
    token.value = ''
    username.value = ''
    localStorage.removeItem('token')
    if (old) {
      try {
        await fetch(`${API_BASE}/auth/logout`, {
          method: 'POST',
          headers: { Authorization: `Bearer ${old}` },
        })
      } catch {
        // offline: the token still expires on its own
      }
    }
  }

  async function fetchMe() {
    if (!token.value) return
    try {
      const res = await fetch(`${API_BASE}/auth/me`, {
        headers: { Authorization: `Bearer ${token.value}` },
      })
      if (res.ok) {
        const data = await res.json()
        username.value = data.username
      }
    } catch {
      // ignore
    }
  }

  return { token, username, isLoggedIn, login, logout, fetchMe }
})