<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from './stores/auth'
import { useSetupStore } from './stores/setup'
import AppLayout from './components/AppLayout.vue'
import LanguageSwitcher from './components/LanguageSwitcher.vue'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

onMounted(async () => {
  if (auth.isLoggedIn) {
    const setup = useSetupStore()
    await setup.checkStatus()
    if (!setup.finished && route.name !== 'Setup') {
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
    <div class="fixed top-4 right-4 z-50">
      <LanguageSwitcher />
    </div>
    <router-view />
  </template>
</template>