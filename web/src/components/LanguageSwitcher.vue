<script setup lang="ts">
import { useI18n } from '../composables/useI18n'

const { locale, setLocale, t } = useI18n()
</script>

<template>
  <div class="flex items-center gap-1">
    <button
      @click="setLocale('en')"
      class="px-2 py-1 text-xs rounded transition-colors"
      :class="locale === 'en' ? 'bg-cyan-600 text-white' : 'bg-slate-700 text-slate-400 hover:text-white'"
    >
      EN
    </button>
    <button
      @click="setLocale('ru')"
      class="px-2 py-1 text-xs rounded transition-colors"
      :class="locale === 'ru' ? 'bg-cyan-600 text-white' : 'bg-slate-700 text-slate-400 hover:text-white'"
    >
      RU
    </button>
  </div>
</template>