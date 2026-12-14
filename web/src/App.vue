<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from './stores/auth'
import { useSetupStore } from './stores/setup'
import AppLayout from './components/AppLayout.vue'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

onMounted(async () => {
  if (auth.isLoggedIn) {
    const setup = useSetupStore()
    const st = await setup.checkStatus()
    if (st === 'unauthorized') {
      await auth.logout()
      router.push('/login')
    } else if (st === 'ok' && !setup.finished && route.name !== 'Setup') {
      router.push('/setup')
    }
  }
})
</script>

<template>
  <AppLayout v-if="auth.isLoggedIn && route.name !== 'Setup'">
    <router-view />
  </AppLayout>
  <template v-else-if="auth.isLoggedIn && route.name === 'Setup'">
    <router-view />
  </template>
  <template v-else>
    <router-view />
  </template>
</template>