<script setup lang="ts">
// Renders text as a QR code (SVG, generated locally; nothing is sent anywhere).
import { computed } from 'vue'
import qrcode from 'qrcode-generator'

const props = defineProps<{ text: string; size?: number }>()

const svg = computed(() => {
  const qr = qrcode(0, 'M')
  qr.addData(props.text)
  qr.make()
  const n = qr.getModuleCount()
  const quiet = 3
  let d = ''
  for (let r = 0; r < n; r++)
    for (let c = 0; c < n; c++)
      if (qr.isDark(r, c)) d += `M${c + quiet} ${r + quiet}h1v1h-1z`
  const total = n + quiet * 2
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${total} ${total}" shape-rendering="crispEdges" role="img"><rect width="${total}" height="${total}" fill="#fff"/><path d="${d}" fill="#000"/></svg>`
})
</script>

<template>
  <div class="inline-block rounded bg-white p-1" :style="{ width: (size || 180) + 'px' }" v-html="svg" />
</template>
