<template>
  <svg class="support-mascot" viewBox="0 0 96 96" fill="none" aria-hidden="true" focusable="false">
    <defs>
      <linearGradient :id="`${id}-shell`" x1="21" y1="21" x2="73" y2="72" gradientUnits="userSpaceOnUse">
        <stop stop-color="var(--mascot-top)" />
        <stop offset="1" stop-color="var(--mascot-shell)" />
      </linearGradient>
      <linearGradient :id="`${id}-body`" x1="35" y1="57" x2="60" y2="86" gradientUnits="userSpaceOnUse">
        <stop stop-color="var(--mascot-shell)" />
        <stop offset="1" stop-color="var(--mascot-ink)" />
      </linearGradient>
      <linearGradient :id="`${id}-face`" x1="48" y1="30" x2="48" y2="65" gradientUnits="userSpaceOnUse">
        <stop stop-color="var(--mascot-pearl)" />
        <stop offset="1" stop-color="var(--mascot-cream)" />
      </linearGradient>
    </defs>
    <ellipse cx="48" cy="89" rx="30" ry="3.5" fill="var(--mascot-ink)" opacity=".22" />
    <g class="support-mascot__figure" stroke="var(--mascot-ink)" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
      <path class="support-mascot__foot support-mascot__foot--left" d="M32 78c-5 2-8 7-5 10 3 2 13 2 17-1l1-9Z" fill="var(--mascot-ink)" />
      <path class="support-mascot__foot support-mascot__foot--right" d="M64 78c5 2 8 7 5 10-3 2-13 2-17-1l-1-9Z" fill="var(--mascot-ink)" />
      <path d="M30 62c-6 1-12 7-12 13 0 4 5 6 8 3l9-9m31-7c6 1 12 7 12 13 0 4-5 6-8 3l-9-9" fill="var(--mascot-shell)" />
      <path d="M37 59h22c8 3 12 11 7 20-4 7-10 8-18 8s-14-1-18-8c-5-9-1-17 7-20Z" :fill="`url(#${id}-body)`" />
      <rect x="38.5" y="69" width="19" height="14" rx="5.5" fill="var(--mascot-mint)" />
      <path d="M43.4 78.8v-6l4.6 3.6 4.6-3.6v6" stroke="var(--mascot-ink)" stroke-width="1.8" />
      <g class="support-mascot__head">
        <path d="M46 23c1-4 2-8 1-12" stroke-width="2.8" />
        <path d="M46.5 16C38 15 35.6 9.8 36 5c6-.6 11.6 2.4 12.1 8.2C49 6.9 54.7 4 61.3 5.2c-1.2 6.1-6.7 10.5-14.8 10.8Z" fill="var(--mascot-mint)" />
        <path d="m47 14 8-5" stroke="var(--mascot-cream)" stroke-width="1.2" />
        <path d="M16 40c-6-1-9 4-8 10 .8 5 3 9 8 8l5-3-1-13Zm64 0c6-1 9 4 8 10-.8 5-3 9-8 8l-5-3 1-13Z" fill="var(--mascot-shell)" />
        <path d="M14 43c0-15 14-25 34-25s34 10 34 25v6c0 12-12 20-34 20s-34-8-34-20Z" :fill="`url(#${id}-shell)`" />
        <path d="M19 40c2-9 11-15 22-16" stroke="var(--mascot-pearl)" stroke-opacity=".62" stroke-width="2" />
        <path d="M21 46c0-11 11-15 27-15s27 4 27 15v2c0 9-9 15-27 15s-27-6-27-15Z" :fill="`url(#${id}-face)`" />
        <path d="M31 41c2-2 5-2 7-.8m20 0c2-1.2 5-1.2 7 .8" stroke="var(--mascot-shell)" stroke-width="1.5" />
        <g class="support-mascot__eyes" stroke="none">
          <ellipse cx="35.5" cy="48" rx="4" ry="6" fill="var(--mascot-ink)" />
          <ellipse cx="60.5" cy="48" rx="4" ry="6" fill="var(--mascot-ink)" />
          <circle cx="34.2" cy="46.3" r="1.25" fill="var(--mascot-pearl)" />
          <circle cx="59.2" cy="46.3" r="1.25" fill="var(--mascot-pearl)" />
        </g>
        <path d="M45.3 53.6q2.7 3.3 5.4 0" stroke-width="1.7" />
        <g fill="var(--mascot-mint)" opacity=".6" stroke="none">
          <ellipse cx="28.8" cy="53.7" rx="3.5" ry="2.15" />
          <ellipse cx="67.2" cy="53.7" rx="3.5" ry="2.15" />
        </g>
      </g>
    </g>
  </svg>
</template>

<script setup lang="ts">
import { useId } from 'vue'

const id = `support-mascot-${useId()}`
</script>

<style scoped>
.support-mascot {
  --mascot-mint: var(--prism-mint);
  --mascot-top: color-mix(in srgb, var(--mascot-mint) 78%, white);
  --mascot-shell: color-mix(in srgb, var(--mascot-mint) 57%, black);
  --mascot-ink: color-mix(in srgb, var(--mascot-mint) 22%, black);
  --mascot-cream: color-mix(in srgb, var(--mascot-mint) 16%, white);
  --mascot-pearl: color-mix(in srgb, var(--mascot-mint) 5%, white);
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;
}

.support-mascot__head,
.support-mascot__eyes,
.support-mascot__foot {
  transform-box: fill-box;
  transform-origin: center;
}

.support-mascot__head {
  transform-origin: center 85%;
}
</style>
