<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'
import type { CustomEndpoint } from '@/types'

const props = defineProps<{
  apiBaseUrl: string
  customEndpoints: CustomEndpoint[]
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const copiedEndpoint = ref<string | null>(null)

let copiedResetTimer: number | undefined

const allEndpoints = computed(() => {
  const items: Array<{ name: string; endpoint: string; description: string; isDefault: boolean }> = []
  if (props.apiBaseUrl) {
    items.push({
      name: t('keys.endpoints.title'),
      endpoint: props.apiBaseUrl,
      description: '',
      isDefault: true,
    })
  }
  for (const ep of props.customEndpoints) {
    items.push({ ...ep, isDefault: false })
  }
  return items
})

async function copy(url: string) {
  const success = await copyToClipboard(url, t('keys.endpoints.copied'))
  if (!success) return

  copiedEndpoint.value = url
  if (copiedResetTimer !== undefined) {
    window.clearTimeout(copiedResetTimer)
  }
  copiedResetTimer = window.setTimeout(() => {
    if (copiedEndpoint.value === url) {
      copiedEndpoint.value = null
    }
  }, 1800)
}

function tooltipHint(endpoint: string): string {
  return copiedEndpoint.value === endpoint
    ? t('keys.endpoints.copiedHint')
    : t('keys.endpoints.clickToCopy')
}

function speedTestUrl(endpoint: string): string {
  return `https://www.tcptest.cn/http/${encodeURIComponent(endpoint)}`
}

onBeforeUnmount(() => {
  if (copiedResetTimer !== undefined) {
    window.clearTimeout(copiedResetTimer)
  }
})
</script>

<template>
  <div v-if="allEndpoints.length > 0" class="endpoint-list">
    <div
      v-for="(item, index) in allEndpoints"
      :key="index"
      class="endpoint-item"
    >
      <span class="endpoint-name">{{ item.name }}</span>
      <span
        v-if="item.isDefault"
        class="endpoint-default"
      >{{ t('keys.endpoints.default') }}</span>

      <span class="endpoint-divider" aria-hidden="true">|</span>

      <div class="group/endpoint endpoint-copy-zone">
        <div
          class="endpoint-tooltip"
        >
          <p
            v-if="item.description"
            class="endpoint-description"
          >
            {{ item.description }}
          </p>
          <p
            class="flex items-center gap-1.5 text-[11px] leading-4 text-primary-600 dark:text-primary-300"
            :class="item.description ? 'mt-1.5' : ''"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-primary-500 dark:bg-primary-300"></span>
            {{ tooltipHint(item.endpoint) }}
          </p>
          <div class="endpoint-tooltip-arrow"></div>
        </div>

        <code
          class="endpoint-url cursor-pointer font-mono decoration-dashed underline-offset-2 hover:underline focus:underline"
          role="button"
          tabindex="0"
          @click="copy(item.endpoint)"
          @keydown.enter.prevent="copy(item.endpoint)"
          @keydown.space.prevent="copy(item.endpoint)"
        >{{ item.endpoint }}</code>

        <button
          type="button"
          class="endpoint-action rounded p-0.5 transition-colors"
          :class="copiedEndpoint === item.endpoint
            ? 'text-emerald-500 dark:text-emerald-400'
            : 'text-gray-400 hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400'"
          :aria-label="tooltipHint(item.endpoint)"
          @click="copy(item.endpoint)"
        >
          <svg v-if="copiedEndpoint === item.endpoint" class="h-3 w-3" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2.2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7" />
          </svg>
          <svg v-else class="h-3 w-3" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" />
          </svg>
        </button>

        <a
          :href="speedTestUrl(item.endpoint)"
          target="_blank"
          rel="noopener noreferrer"
          class="endpoint-action rounded p-0.5 text-gray-400 transition-colors hover:text-amber-500 dark:text-gray-500 dark:hover:text-amber-400"
          :title="t('keys.endpoints.speedTest')"
          :aria-label="t('keys.endpoints.speedTest')"
        >
          <svg class="h-3 w-3" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M13 10V3L4 14h7v7l9-11h-7z" />
          </svg>
        </a>
      </div>
    </div>
  </div>
</template>

<style scoped>
.endpoint-list { display: flex; min-width: 0; flex-wrap: wrap; gap: 8px; }
.endpoint-item {
  position: relative;
  display: flex;
  min-width: 0;
  max-width: 100%;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  padding: 7px 10px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface);
  font-size: 12px;
  box-shadow: inset 0 1px 0 var(--glass-highlight);
  transition: border-color var(--motion-fast) ease;
}
.endpoint-item:focus-within,
.endpoint-item:hover { border-color: var(--color-primary-border); }
.endpoint-name { min-width: 0; font-weight: 550; color: var(--color-text-secondary); overflow-wrap: anywhere; }
.endpoint-default {
  flex-shrink: 0;
  padding: 2px 5px;
  border-radius: 5px;
  background: var(--color-primary-soft);
  color: var(--color-primary-hover);
  font-size: 11px;
  line-height: 1.4;
}
.endpoint-divider { color: var(--color-border-strong); }
.endpoint-copy-zone { display: flex; min-width: 0; max-width: 100%; flex: 1; align-items: center; gap: 4px; }
.endpoint-url { min-width: 0; color: var(--color-text-secondary); overflow-wrap: anywhere; line-height: 1.6; }
.endpoint-url:hover,
.endpoint-url:focus-visible { color: var(--color-primary-hover); }
.endpoint-action { display: inline-flex; width: 24px; min-width: 24px; min-height: 28px; align-items: center; justify-content: center; }
.endpoint-tooltip {
  position: absolute;
  bottom: calc(100% + 8px);
  left: 0;
  z-index: 30;
  width: max-content;
  max-width: min(24rem, 100%);
  padding: 10px 12px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: var(--color-surface-overlay);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-overlay);
  text-align: left;
  pointer-events: none;
  opacity: 0;
  transform: translateY(4px);
  transition: opacity 150ms ease, transform 150ms ease;
}
.endpoint-copy-zone:hover .endpoint-tooltip,
.endpoint-copy-zone:focus-within .endpoint-tooltip { opacity: 1; transform: translateY(0); }
.endpoint-description { color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; }
.endpoint-tooltip-arrow {
  position: absolute;
  top: 100%;
  left: 24px;
  width: 10px;
  height: 10px;
  border-right: 1px solid var(--color-border);
  border-bottom: 1px solid var(--color-border);
  background: var(--color-surface-overlay);
  transform: translateY(-50%) rotate(45deg);
}
.endpoint-item :is(button, a, code):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; border-radius: 4px; }
@media (max-width: 639px) {
  .endpoint-item { width: 100%; }
  .endpoint-copy-zone { flex-basis: 100%; }
  .endpoint-url { flex: 1; }
  .endpoint-divider { display: none; }
}
@media (pointer: coarse) {
  .endpoint-action { min-width: 32px; min-height: 44px; }
  .endpoint-url { padding-block: 8px; }
}
@media (prefers-reduced-motion: reduce) {
  .endpoint-item,
  .endpoint-tooltip { transition: none; }
}
@media (forced-colors: active) {
  .endpoint-item,
  .endpoint-tooltip { border-color: CanvasText; box-shadow: none; }
}
</style>
