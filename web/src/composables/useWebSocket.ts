import { ref, onMounted, onUnmounted } from 'vue'
import { useAuthStore } from '../stores/auth'

export function useWebSocket() {
  const connected = ref(false)
  const lastMessage = ref<any>(null)
  let ws: WebSocket | null = null

  function connect() {
    const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
    const token = useAuthStore().token
    const url = `${proto}//${location.host}/ws?token=${encodeURIComponent(token || '')}`
    ws = new WebSocket(url)

    ws.onopen = () => { connected.value = true }
    ws.onclose = () => { connected.value = false }
    ws.onerror = () => { connected.value = false }

    ws.onmessage = (ev) => {
      try {
        lastMessage.value = JSON.parse(ev.data)
      } catch {
        lastMessage.value = { raw: ev.data }
      }
    }
  }

  function disconnect() {
    if (ws) {
      ws.close()
      ws = null
    }
    connected.value = false
  }

  onMounted(() => {
    const auth = useAuthStore()
    if (auth.isLoggedIn) connect()
  })

  onUnmounted(disconnect)

  return { connected, lastMessage }
}