<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    size?: number
    color?: string | null
  }>(),
  {
    size: 18,
    color: null
  }
)

function clamp01(v: number) {
  return Math.max(0, Math.min(1, v))
}

function hexToRgb(hex: string): { r: number; g: number; b: number } | null {
  const m = /^#([0-9A-Fa-f]{6})$/.exec(hex.trim())
  if (!m) return null
  const n = parseInt(m[1], 16)
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 }
}

function rgbToHex(r: number, g: number, b: number): string {
  const to = (x: number) => Math.round(x).toString(16).padStart(2, '0')
  return `#${to(r)}${to(g)}${to(b)}`
}

function adjust(hex: string, factor: number): string {
  const rgb = hexToRgb(hex)
  if (!rgb) return hex
  // factor < 0 darken, > 0 lighten
  const f = clamp01(Math.abs(factor))
  const mix = (c: number) => {
    if (factor >= 0) return c + (255 - c) * f
    return c * (1 - f)
  }
  return rgbToHex(mix(rgb.r), mix(rgb.g), mix(rgb.b))
}

const base = computed(() => (props.color && /^#[0-9A-Fa-f]{6}$/.test(props.color) ? props.color : '#f6c343'))
const top = computed(() => adjust(base.value, 0.12))
const body = computed(() => base.value)
const outline = computed(() => adjust(base.value, -0.35))

const style = computed(() => ({ width: `${props.size}px`, height: `${props.size}px` }))
</script>

<template>
  <svg :style="style" viewBox="0 0 24 24" aria-hidden="true">
    <!-- tab/top -->
    <path
      d="M3 6.8c0-1.1.9-2 2-2h4.3c.6 0 1.1.2 1.5.6l1.1 1.1c.2.2.5.3.8.3H19c1.1 0 2 .9 2 2v1.6H3V6.8z"
      :fill="top"
      :stroke="outline"
      stroke-width="0.7"
      stroke-linejoin="round"
    />

    <!-- body -->
    <path
      d="M3 10h18v8.6c0 1.1-.9 2-2 2H5c-1.1 0-2-.9-2-2V10z"
      :fill="body"
      :stroke="outline"
      stroke-width="0.7"
      stroke-linejoin="round"
    />
  </svg>
</template>
