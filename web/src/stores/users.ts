import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useAuthStore } from './auth'

const API_BASE = '/api'

async function apiFetch(path: string, opts: RequestInit = {}) {
  const auth = useAuthStore()
  const headers: Record<string, string> = {
    ...(opts.headers as Record<string, string> || {}),
  }
  if (auth.token) {
    headers['Authorization'] = `Bearer ${auth.token}`
  }
  if (opts.body) {
    headers['Content-Type'] = 'application/json'
  }
  const res = await fetch(`${API_BASE}${path}`, { ...opts, headers })
  if (!res.ok) {
    let msg = `API error: ${res.status}`
    try { const d = await res.clone().json(); if (d && d.error) msg = String(d.error) } catch {}
    throw new Error(msg)
  }
  return res.json()
}

export const useUsersStore = defineStore('users', () => {
  const users = ref<any[]>([])
  const loading = ref(false)

  async function fetchUsers() {
    loading.value = true
    try {
      users.value = await apiFetch('/vpn/users/')
    } finally {
      loading.value = false
    }
  }

  async function createUser(data: any) {
    const res = await apiFetch('/vpn/users/', {
      method: 'POST',
      body: JSON.stringify(data),
    })
    await fetchUsers()
    return res
  }

  async function updateUser(id: number, data: any) {
    await apiFetch(`/vpn/users/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    })
    await fetchUsers()
  }

  async function deleteUser(id: number) {
    await apiFetch(`/vpn/users/${id}`, { method: 'DELETE' })
    await fetchUsers()
  }

  async function toggleUser(id: number, enabled: boolean) {
    await apiFetch(`/vpn/users/${id}/${enabled ? 'enable' : 'disable'}`, {
      method: 'POST',
    })
    await fetchUsers()
  }

  async function revokeUser(id: number) {
    const res = await apiFetch(`/vpn/users/${id}/revoke`, { method: 'POST' })
    await fetchUsers()
    return res
  }

  return { users, loading, fetchUsers, createUser, updateUser, deleteUser, toggleUser, revokeUser }
})

export const useConnectionsStore = defineStore('connections', () => {
  const active = ref<any[]>([])
  const stats = ref({ active_connections: 0, total_connections: 0, traffic_in_human: '0 B', traffic_out_human: '0 B' })

  async function fetchActive() {
    try {
      active.value = await apiFetch('/connections/active')
    } catch {}
  }

  async function fetchStats() {
    try {
      stats.value = await apiFetch('/connections/stats')
    } catch {}
  }

  return { active, stats, fetchActive, fetchStats }
})