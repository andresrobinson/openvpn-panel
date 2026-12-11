<script setup lang="ts">
// A small dependency-free SVG chart: stacked bars (traffic) or a line (users).
import { computed } from 'vue'

interface Series { name: string; color: string; values: number[] }

const props = defineProps<{
  labels: string[]            // one per point (already formatted)
  series: Series[]
  mode: 'bar' | 'line'
  format: (n: number) => string
  empty?: string
}>()

const W = 640, H = 200, L = 52, R = 8, T = 10, B = 24
const n = computed(() => props.labels.length)
const totals = computed(() =>
  props.labels.map((_, i) => props.series.reduce((s, x) => s + (x.values[i] || 0), 0)))
const max = computed(() => {
  const m = Math.max(0, ...(props.mode === 'bar' ? totals.value : props.series.flatMap(s => s.values)))
  if (m === 0) return 1
  const pow = Math.pow(10, Math.floor(Math.log10(m)))
  return Math.ceil(m / pow) * pow
})
const hasData = computed(() => totals.value.some(v => v > 0))
const innerW = W - L - R, innerH = H - T - B
const x = (i: number) => L + (n.value <= 1 ? innerW / 2 : (i / (n.value - 1)) * innerW)
const slot = computed(() => innerW / Math.max(n.value, 1))
const y = (v: number) => T + innerH - (v / max.value) * innerH
const ticks = computed(() => [0, 0.5, 1].map(f => ({ v: max.value * f, y: y(max.value * f) })))
const xLabels = computed(() => {
  const step = Math.max(1, Math.ceil(n.value / 6))
  return props.labels.map((l, i) => ({ l, i })).filter(o => o.i % step === 0)
})

function barRects(i: number) {
  let acc = 0
  return props.series.map(s => {
    const v = s.values[i] || 0
    const rect = { y: y(acc + v), h: Math.max(0, y(acc) - y(acc + v)), color: s.color }
    acc += v
    return rect
  })
}
function line(s: Series) {
  return s.values.map((v, i) => `${i === 0 ? 'M' : 'L'}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join(' ')
}
function tip(i: number) {
  return props.labels[i] + '\n' + props.series.map(s => `${s.name}: ${props.format(s.values[i] || 0)}`).join('\n')
}
</script>

<template>
  <div>
    <div class="flex gap-4 text-xs text-slate-400 mb-1">
      <span v-for="s in series" :key="s.name" class="flex items-center gap-1">
        <span class="inline-block w-3 h-3 rounded-sm" :style="{ background: s.color }"></span>{{ s.name }}
      </span>
    </div>
    <svg :viewBox="`0 0 ${W} ${H}`" class="w-full h-auto" role="img">
      <g v-for="t in ticks" :key="t.v">
        <line :x1="L" :x2="W - R" :y1="t.y" :y2="t.y" stroke="#334155" stroke-width="1" />
        <text :x="L - 6" :y="t.y + 4" text-anchor="end" fill="#94a3b8" font-size="10">{{ format(t.v) }}</text>
      </g>
      <text v-for="o in xLabels" :key="o.i" :x="x(o.i)" :y="H - 6" text-anchor="middle" fill="#94a3b8" font-size="10">{{ o.l }}</text>

      <template v-if="mode === 'bar'">
        <g v-for="(_, i) in labels" :key="i">
          <rect v-for="(r, k) in barRects(i)" :key="k" :x="x(i) - slot * 0.35" :width="slot * 0.7"
            :y="r.y" :height="r.h" :fill="r.color" rx="1" />
          <rect :x="x(i) - slot / 2" :width="slot" :y="T" :height="innerH" fill="transparent"><title>{{ tip(i) }}</title></rect>
        </g>
      </template>
      <template v-else>
        <path v-for="s in series" :key="s.name" :d="line(s)" :stroke="s.color" stroke-width="2" fill="none" stroke-linejoin="round" />
        <g v-for="(_, i) in labels" :key="i">
          <circle v-for="s in series" :key="s.name" :cx="x(i)" :cy="y(s.values[i] || 0)" r="2.5" :fill="s.color" />
          <rect :x="x(i) - slot / 2" :width="slot" :y="T" :height="innerH" fill="transparent"><title>{{ tip(i) }}</title></rect>
        </g>
      </template>
      <text v-if="!hasData" :x="W / 2" :y="H / 2" text-anchor="middle" fill="#64748b" font-size="12">{{ empty }}</text>
    </svg>
  </div>
</template>
