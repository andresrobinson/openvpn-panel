<script setup lang="ts">
defineProps<{
  title: string
  value: string
  icon?: string
}>()
</script>

<template>
  <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
    <div class="text-xs text-slate-400 uppercase tracking-wider">{{ title }}</div>
    <div class="text-2xl font-bold text-white mt-1">{{ value }}</div>
  </div>
</template>