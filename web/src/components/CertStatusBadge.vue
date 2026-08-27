<script setup lang="ts">
defineProps<{
  status: string
}>()
</script>

<template>
  <span
    class="inline-block px-2 py-0.5 rounded text-xs font-medium"
    :class="{
      'bg-green-900 text-green-300': status === 'valid',
      'bg-red-900 text-red-300': status === 'revoked',
      'bg-yellow-900 text-yellow-300': status === 'expired',
      'bg-slate-700 text-slate-300': !['valid', 'revoked', 'expired'].includes(status),
    }"
  >
    {{ status }}
  </span>
</template>