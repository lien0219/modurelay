<template>
  <div class="auth-access-visual" aria-hidden="true">
    <div class="auth-access-scene">
      <svg class="auth-access-orbits" viewBox="0 0 540 240" fill="none">
        <ellipse class="auth-access-orbit" cx="270" cy="112" rx="188" ry="87" />
        <ellipse class="auth-access-orbit auth-access-orbit-inner" cx="270" cy="112" rx="138" ry="62" />
        <g class="auth-access-connections">
          <path d="M100 58 C170 58 164 112 228 112" />
          <path d="M440 58 C370 58 376 112 312 112" />
          <path d="M100 170 C170 170 164 112 228 112" />
          <path d="M440 170 C370 170 376 112 312 112" />
        </g>
        <g class="auth-access-flow">
          <path d="M100 58 C170 58 164 112 228 112" />
          <path d="M440 58 C370 58 376 112 312 112" />
          <path d="M100 170 C170 170 164 112 228 112" />
          <path d="M440 170 C370 170 376 112 312 112" />
        </g>
        <circle class="auth-access-ring" cx="270" cy="112" r="67" />
        <circle class="auth-access-ring-inner" cx="270" cy="112" r="58" />
      </svg>
      <span class="auth-access-node auth-access-node-openai">GPT</span>
      <span class="auth-access-node auth-access-node-anthropic">CL</span>
      <span class="auth-access-node auth-access-node-gemini">GE</span>
      <span class="auth-access-node auth-access-node-deepseek">DS</span>
      <div class="auth-access-core">
        <img :src="logo" alt="" />
      </div>
    </div>
    <div class="auth-access-caption">
      <span class="auth-access-brand">{{ name }}</span>
      <div class="auth-access-caption-meta">
        <span>{{ coreLabel }}</span>
        <span>API</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{ name: string; logo: string; coreLabel: string }>()
</script>

<style scoped>
.auth-access-visual {
  position: relative;
  width: 100%;
  max-width: 540px;
  margin-inline: auto;
  isolation: isolate;
  user-select: none;
}
.auth-access-scene {
  position: relative;
  width: 100%;
}
.auth-access-orbits {
  /* Let the SVG viewBox size the scene independently of browser font settings. */
  display: block;
  width: 100%;
  height: auto;
  overflow: visible;
}
.auth-access-orbit {
  stroke: var(--prism-border);
  stroke-width: 1;
  opacity: .8;
}
.auth-access-orbit-inner {
  stroke-dasharray: 2 7;
  opacity: .6;
}
.auth-access-connections {
  stroke: color-mix(in srgb, var(--prism-primary) 26%, var(--prism-border));
  stroke-width: 1.1;
}
.auth-access-flow {
  stroke: var(--prism-primary);
  stroke-width: 1.7;
  stroke-linecap: round;
  stroke-dasharray: 13 175;
  opacity: .7;
}
.auth-access-flow path {
  animation: access-flow 6s linear infinite;
}
.auth-access-flow path:nth-child(even) {
  animation-direction: reverse;
  stroke-dashoffset: -70;
}
.auth-access-ring {
  stroke: color-mix(in srgb, var(--prism-primary) 24%, var(--prism-border));
  stroke-dasharray: 55 11 3 11;
  transform-origin: 270px 112px;
  animation: access-orbit 48s linear infinite;
}
.auth-access-ring-inner {
  stroke: var(--prism-highlight);
  stroke-width: 3;
  opacity: .8;
}
.auth-access-core {
  position: absolute;
  top: 46.67%;
  left: 50%;
  display: grid;
  box-sizing: border-box;
  width: 20%;
  /* 20% of the 540-unit width equals 45% of the 240-unit height. */
  height: 45%;
  min-width: 0;
  min-height: 0;
  place-items: center;
  transform: translate(-50%, -50%);
  border: 1px solid color-mix(in srgb, var(--prism-primary) 24%, var(--prism-border));
  border-radius: 50%;
  color: var(--prism-text);
  background: color-mix(in srgb, var(--prism-panel) 92%, var(--prism-primary));
  box-shadow: inset 0 2px 0 var(--prism-highlight), 0 12px 24px -20px var(--prism-shadow-color);
}
.auth-access-core img {
  display: block;
  width: 46%;
  height: 46%;
  object-fit: contain;
}
.auth-access-node {
  position: absolute;
  display: grid;
  box-sizing: border-box;
  width: 11%;
  height: 24.75%;
  /* Browser minimum fonts can enlarge the label without enlarging em lengths. */
  min-width: 44px;
  min-height: 44px;
  place-items: center;
  transform: translate(-50%, -50%);
  border: 1px solid var(--prism-border);
  border-radius: 50%;
  color: var(--prism-body);
  background: var(--prism-panel);
  box-shadow: inset 0 1px 0 var(--prism-highlight), 0 5px 12px -9px var(--prism-shadow-color);
  font: 500 11px/1 ui-monospace, monospace;
  letter-spacing: .01em;
  white-space: nowrap;
}
.auth-access-node-openai { left: 18.5%; top: 24.17%; }
.auth-access-node-anthropic { left: 81.5%; top: 24.17%; }
.auth-access-node-gemini { left: 18.5%; top: 70.83%; }
.auth-access-node-deepseek { left: 81.5%; top: 70.83%; }
.auth-access-caption {
  display: grid;
  min-width: 0;
  gap: 4px;
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.5;
  text-align: center;
  overflow-wrap: anywhere;
}
.auth-access-brand {
  color: var(--prism-text);
  font-weight: 650;
}
.auth-access-caption-meta {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 4px 9px;
}
.auth-access-caption-meta > span + span {
  padding-left: 9px;
  border-left: 1px solid var(--prism-border);
  font-family: ui-monospace, monospace;
}
@keyframes access-flow { to { stroke-dashoffset: -376; } }
@keyframes access-orbit { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: reduce) {
  .auth-access-flow path, .auth-access-ring { animation: none; }
}
</style>
