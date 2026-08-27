<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from './stores/auth'
import { useSetupStore } from './stores/setup'
import AppLayout from './components/AppLayout.vue'
import LanguageSwitcher from './components/LanguageSwitcher.vue'

const auth = useAuthStore()
const router = useRouter()

onMounted(async () => {
  if (auth.isLoggedIn) {
    const setup = useSetupStore()
    await setup.checkStatus()
    if (!setup.finished) {
      router.push('/setup')
    }
  }
})
</script>

<template>
  <AppLayout v-if="auth.isLoggedIn">
    <router-view />
  </AppLayout>
  <template v-else>
    <div class="fixed top-4 right-4 z-50">
      <LanguageSwitcher />
    </div>
    <router-view />
  </template>
</template>