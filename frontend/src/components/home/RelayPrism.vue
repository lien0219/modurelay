<template>
  <div
    ref="scene"
    class="relay-prism"
    :class="{ 'relay-prism-compact': compact }"
    aria-hidden="true"
    @pointermove="move"
    @pointerleave="reset"
  >
    <div class="relay-prism-halo"></div>
    <div class="relay-prism-orbit relay-prism-orbit-one"></div>
    <div class="relay-prism-orbit relay-prism-orbit-two"></div>
    <div class="relay-prism-orbit relay-prism-orbit-three"></div>
    <div class="relay-prism-object">
      <span class="relay-prism-plate relay-prism-plate-back"></span>
      <span class="relay-prism-plate relay-prism-plate-mid"></span>
      <span class="relay-prism-plate relay-prism-plate-front"><img :src="logo" alt="" /></span>
    </div>
    <span
      v-for="(label, index) in labels"
      :key="label"
      class="relay-prism-label"
      :class="'relay-prism-label-' + index"
    >
      <i></i>
      {{ label }}
    </span>
    <span class="relay-prism-signature">
      {{ name }}
      <span>RELAY CORE / 01</span>
    </span>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
withDefaults(defineProps<{ name: string; logo: string; labels: string[]; compact?: boolean }>(), {
  compact: false
})
const scene = ref<HTMLElement | null>(null)
let frame = 0
let x = 0
let y = 0
function move(event: PointerEvent) {
  if (
    event.pointerType !== 'mouse' ||
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
    return
  const bounds = scene.value?.getBoundingClientRect()
  if (!bounds) return
  x = (event.clientX - bounds.left) / bounds.width - 0.5
  y = (event.clientY - bounds.top) / bounds.height - 0.5
  if (frame) return
  frame = requestAnimationFrame(() => {
    scene.value?.style.setProperty('--prism-rotate-x', (-y * 8).toFixed(2) + 'deg')
    scene.value?.style.setProperty('--prism-rotate-y', (x * 10).toFixed(2) + 'deg')
    frame = 0
  })
}
function reset() {
  cancelAnimationFrame(frame)
  frame = 0
  scene.value?.style.setProperty('--prism-rotate-x', '0deg')
  scene.value?.style.setProperty('--prism-rotate-y', '0deg')
}
onBeforeUnmount(() => cancelAnimationFrame(frame))
</script>

<style scoped>
.relay-prism {
  --prism-rotate-x: 0deg;
  --prism-rotate-y: 0deg;
  position: relative;
  width: 100%;
  height: 500px;
  isolation: isolate;
  contain: layout style;
}
.relay-prism-halo {
  position: absolute;
  inset: 7% -3% 1%;
  border-radius: 50%;
  background:
    radial-gradient(
      ellipse at 57% 48%,
      color-mix(in srgb, var(--prism-mint) 17%, transparent),
      transparent 57%
    ),
    radial-gradient(
      ellipse at 32% 60%,
      color-mix(in srgb, var(--prism-primary) 16%, transparent),
      transparent 62%
    );
}
.relay-prism-orbit {
  position: absolute;
  top: 22%;
  left: 10%;
  width: 80%;
  height: 56%;
  border: 1px solid color-mix(in srgb, var(--prism-primary) 17%, transparent);
  border-radius: 50%;
  transform: rotate(-24deg);
}
.relay-prism-orbit-two {
  top: 13%;
  left: 25%;
  width: 52%;
  height: 75%;
  border-color: color-mix(in srgb, var(--prism-mint) 23%, transparent);
  transform: rotate(35deg);
}
.relay-prism-orbit-three {
  top: 29%;
  left: 8%;
  width: 84%;
  height: 47%;
  transform: rotate(21deg);
  border-style: dashed;
  opacity: 0.6;
}
.relay-prism-object {
  position: absolute;
  inset: 0;
  transform: perspective(950px) rotateX(var(--prism-rotate-x)) rotateY(var(--prism-rotate-y));
  transition: transform 300ms var(--ease-enter);
}
.relay-prism-plate {
  position: absolute;
  top: 24%;
  left: 25%;
  display: grid;
  width: 48%;
  aspect-ratio: 1;
  place-items: center;
  border: 1px solid var(--prism-glass-edge);
  border-radius: 27%;
  transform: rotate(-27deg) skew(4deg, 4deg);
  box-shadow:
    inset 1px 2px 0 var(--prism-highlight),
    inset -1px -1px 0 color-mix(in srgb, var(--prism-primary) 14%, transparent),
    12px 28px 55px -20px var(--prism-shadow-color);
}
.relay-prism-plate-back {
  background: linear-gradient(
    135deg,
    color-mix(in srgb, var(--prism-mint) 24%, var(--prism-panel)),
    color-mix(in srgb, var(--prism-mint) 10%, var(--prism-panel))
  );
  transform: translate(28px, -38px) rotate(-27deg) skew(4deg, 4deg);
}
.relay-prism-plate-mid {
  background: linear-gradient(
    135deg,
    color-mix(in srgb, var(--prism-primary) 34%, var(--prism-panel)),
    color-mix(in srgb, var(--prism-primary) 15%, var(--prism-panel))
  );
  transform: translate(0, 0) rotate(-27deg) skew(4deg, 4deg);
}
.relay-prism-plate-front {
  background: linear-gradient(
    125deg,
    color-mix(in srgb, var(--prism-panel) 80%, transparent),
    color-mix(in srgb, var(--prism-panel) 38%, transparent)
  );
  transform: translate(-26px, 38px) rotate(-27deg) skew(4deg, 4deg);
  -webkit-backdrop-filter: blur(16px) saturate(120%);
  backdrop-filter: blur(16px) saturate(120%);
}
.relay-prism-plate-front img {
  width: 43%;
  aspect-ratio: 1;
  object-fit: contain;
  transform: skew(-4deg, -4deg) rotate(27deg);
  filter: drop-shadow(0 8px 12px color-mix(in srgb, var(--prism-primary) 18%, transparent));
}
.relay-prism-label {
  position: absolute;
  display: inline-flex;
  max-width: 47%;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border: 1px solid var(--prism-border);
  border-radius: 14px;
  color: var(--prism-text);
  background: var(--prism-glass);
  box-shadow:
    0 6px 24px -12px var(--prism-shadow-color),
    inset 0 1px 0 var(--prism-highlight);
  font-size: 12px;
  font-weight: 550;
}
.relay-prism-label i {
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--prism-primary);
}
.relay-prism-label-0 {
  top: 18%;
  left: 4%;
}
.relay-prism-label-1 {
  top: 43%;
  right: 0;
}
.relay-prism-label-1 i {
  background: var(--prism-mint);
}
.relay-prism-label-2 {
  bottom: 14%;
  left: 8%;
}
.relay-prism-signature {
  position: absolute;
  right: 4%;
  bottom: 6%;
  display: grid;
  max-width: 46%;
  gap: 6px;
  color: var(--prism-text);
  font-size: 14px;
  overflow-wrap: anywhere;
}
.relay-prism-signature > span {
  color: var(--prism-muted);
  font:
    10px/1.5 ui-monospace,
    monospace;
  letter-spacing: 0.08em;
}
.relay-prism-compact {
  height: 340px;
}
@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .relay-prism-plate-front,
  .relay-prism-label {
    background: var(--prism-panel);
  }
}
@media (max-width: 700px) {
  .relay-prism {
    height: 380px;
  }
  .relay-prism-compact {
    height: 280px;
  }
}
@media (max-width: 430px) {
  .relay-prism {
    height: 330px;
  }
  .relay-prism-label {
    padding: 8px 10px;
    font-size: 11px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .relay-prism-object {
    transform: none;
    transition: none;
  }
}
</style>
