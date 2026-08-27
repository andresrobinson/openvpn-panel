<script setup lang="ts">
import { useAuthStore } from './stores/auth'
import AppLayout from './components/AppLayout.vue'
import LanguageSwitcher from './components/LanguageSwitcher.vue'

const auth = useAuthStore()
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