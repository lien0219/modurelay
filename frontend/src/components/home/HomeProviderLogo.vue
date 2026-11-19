<template>
  <span
    class="home-provider-logo"
    :class="{ 'is-fallback': !logo }"
    :style="{ '--home-provider-logo-size': `${size}px` }"
    :data-home-provider-logo="logo?.brand"
    :data-brand="logo?.brand"
    aria-hidden="true"
  >
    <img v-if="logo" :src="logo.src" alt="" draggable="false" decoding="async" />
    <span v-else class="home-provider-logo-fallback">{{ fallback }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { getHomeProviderLogo } from './homeProviderLogos'

const props = withDefaults(defineProps<{
  providerId: string
  name: string
  size?: number
}>(), {
  size: 30
})

const logo = computed(() => getHomeProviderLogo(props.providerId))
const fallback = computed(() => props.name.trim().charAt(0).toUpperCase())
</script>

<style scoped>
.home-provider-logo {
  display: inline-grid;
  width: var(--home-provider-logo-size, 30px);
  height: var(--home-provider-logo-size, 30px);
  flex: 0 0 auto;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--home-line, var(--prism-border));
  border-radius: 8px;
  color: var(--home-accent, var(--prism-link));
  background: #fff;
}

.home-provider-logo img {
  display: block;
  width: calc(100% - 8px);
  height: calc(100% - 8px);
  object-fit: contain;
}

.home-provider-logo-fallback {
  display: grid;
  width: 100%;
  height: 100%;
  place-items: center;
  color: currentColor;
  font-size: 13px;
  font-weight: 700;
  line-height: 1;
}

@media (forced-colors: active) {
  .home-provider-logo {
    border-color: CanvasText;
    color: CanvasText;
    background: Canvas;
  }
}
</style>
