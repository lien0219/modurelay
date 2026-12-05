<template>
  <button
    type="button"
    class="group monitor-card"
    :aria-label="t('channelStatus.openDetail', { name: item.name })"
    :aria-describedby="`monitor-${item.id}-status monitor-${item.id}-availability monitor-${item.id}-metrics`"
    @click="emit('click')"
  >
    <!-- Header: icon + name/model + status chip -->
    <div class="monitor-card__header">
      <span
        class="monitor-card__provider-icon"
        :class="[providerGradient(item.provider), providerTintClass]"
      >
        <ProviderIcon :provider="item.provider" :size="20" />
      </span>
      <div class="monitor-card__identity">
        <div class="monitor-card__name">
          {{ item.name }}
        </div>
        <div class="monitor-card__metadata">
          <span
            class="monitor-card__provider-label"
            :class="providerBadgeClass(item.provider)"
          >
            {{ providerLabel(item.provider) }}
          </span>
          <!-- 纯配额模式主模型是占位符 "quota"，展示层替换为本地化「配额」标签 -->
          <span class="monitor-card__model">
            {{ formatMonitorModel(item.primary_model) }}
          </span>
          <span
            v-if="item.group_name"
            class="monitor-card__group"
          >
            {{ item.group_name }}
          </span>
        </div>
      </div>
      <span
        :id="`monitor-${item.id}-status`"
        class="monitor-card__status"
        :class="statusBadgeClass(item.primary_status)"
      >
        {{ statusLabel(item.primary_status) }}
      </span>
    </div>

    <MonitorAvailabilityRow
      :id="`monitor-${item.id}-availability`"
      :window-label="availabilityLabel"
      :value="availabilityValue"
      :samples-label="extraModelsCountLabel"
    />

    <!-- Latest probe values remain independent from period availability. -->
    <MonitorMetricPair
      :id="`monitor-${item.id}-metrics`"
      primary-icon="bolt"
      :primary-label="t('monitorCommon.dialogLatency')"
      :primary-value="formatLatency(item.primary_latency_ms)"
      primary-unit="ms"
      secondary-icon="globe"
      :secondary-label="t('monitorCommon.endpointPing')"
      :secondary-value="formatLatency(item.primary_ping_latency_ms)"
      secondary-unit="ms"
    />

    <!-- 配额模式：最新用量/余额快照（服务端已按系统开关剥离，此处 flag 为纵深防御） -->
    <MonitorQuotaView v-if="quotaVisible" :snapshot="item.latest_quota" class="mt-2" />

    <!-- Timeline -->
    <MonitorTimeline
      :buckets="item.timeline"
      :countdown-seconds="countdownSeconds"
    />
    <span class="monitor-card__detail">
      {{ t('channelStatus.viewDetails') }}
      <Icon name="arrowRight" size="sm" aria-hidden="true" />
    </span>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UserMonitorView } from '@/api/channelMonitor'
import {
  useChannelMonitorFormat,
  providerGradient,
} from '@/composables/useChannelMonitorFormat'
import { isChannelMonitorQuotaVisible } from '@/utils/featureFlags'
import ProviderIcon from './ProviderIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import MonitorMetricPair from './MonitorMetricPair.vue'
import MonitorAvailabilityRow from './MonitorAvailabilityRow.vue'
import MonitorTimeline from './MonitorTimeline.vue'
import MonitorQuotaView from '@/components/common/MonitorQuotaView.vue'

// 图标配色与 utils/platformColors.ts 的平台色对齐（新 4 家 + ollama_cloud）。
const PROVIDER_TINT: Record<string, string> = {
  openai: 'text-emerald-600 dark:text-emerald-300',
  anthropic: 'text-orange-600 dark:text-orange-300',
  gemini: 'text-sky-600 dark:text-sky-300',
  grok: 'text-zinc-700 dark:text-zinc-200',
  antigravity: 'text-purple-600 dark:text-purple-300',
  kimi: 'text-pink-600 dark:text-pink-300',
  zhipu: 'text-indigo-600 dark:text-indigo-300',
  deepseek: 'text-teal-600 dark:text-teal-300',
  opencode_go: 'text-amber-700 dark:text-amber-300',
  ollama_cloud: 'text-stone-600 dark:text-stone-300',
}

const props = defineProps<{
  item: UserMonitorView
  window: '7d' | '15d' | '30d'
  availabilityValue: number | null
  countdownSeconds: number
}>()

const emit = defineEmits<{
  (e: 'click'): void
}>()

const { t } = useI18n()
const {
  statusLabel,
  statusBadgeClass,
  providerLabel,
  providerBadgeClass,
  formatLatency,
  formatMonitorModel,
} = useChannelMonitorFormat()

const providerTintClass = computed(() =>
  PROVIDER_TINT[props.item.provider] ?? 'text-gray-500 dark:text-gray-300'
)

const quotaVisible = computed(
  () => isChannelMonitorQuotaVisible() && !!props.item.latest_quota
)

const availabilityLabel = computed(() => {
  const win = t(`channelStatus.windowTab.${props.window}`)
  return `${t('monitorCommon.availabilityPrefix')} · ${win}`
})

const extraModelsCountLabel = computed(() => {
  const count = props.item.extra_models?.length ?? 0
  if (count === 0) return undefined
  return t('monitorCommon.extraModelsCount', { n: count })
})
</script>

<style scoped>
.monitor-card {
  display: flex;
  width: 100%;
  min-width: 0;
  flex-direction: column;
  padding: 20px;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  color: var(--color-text-primary);
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
  text-align: left;
  transition: border-color var(--motion-fast) var(--ease-standard),
    box-shadow var(--motion-fast) var(--ease-standard),
    transform var(--motion-fast) var(--ease-standard);
}
.monitor-card__header { display: flex; min-width: 0; align-items: flex-start; gap: 12px; }
.monitor-card__provider-icon { display: grid; width: 40px; height: 40px; flex: none; place-items: center; border-radius: 12px; }
.monitor-card__identity { flex: 1; min-width: 0; }
.monitor-card__name { font-size: 16px; font-weight: 650; line-height: 1.5; overflow-wrap: anywhere; }
.monitor-card__metadata { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 5px; }
.monitor-card__provider-label, .monitor-card__group { max-width: 100%; padding: 2px 6px; border-radius: 5px; font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.monitor-card__group { color: var(--color-text-secondary); background: var(--color-surface-soft); }
.monitor-card__model { min-width: 0; color: var(--color-text-secondary); font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.monitor-card__status { flex: none; padding: 4px 9px; border-radius: 7px; font-size: 12px; font-weight: 600; line-height: 1.5; }
.monitor-card__detail { display: flex; align-items: center; justify-content: flex-end; gap: 7px; margin-top: 14px; color: var(--color-text-secondary); font-size: 12px; font-weight: 550; }
.monitor-card__detail :deep(svg) { transition: transform var(--motion-fast) var(--ease-standard); }
.monitor-card:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
@media (hover: hover) and (pointer: fine) {
  .monitor-card:hover { border-color: var(--color-primary-border); box-shadow: var(--shadow-sm); transform: translateY(-2px); }
  .monitor-card:hover .monitor-card__detail { color: var(--color-primary); }
  .monitor-card:hover .monitor-card__detail :deep(svg) { transform: translateX(3px); }
}
@media (max-width: 639px) { .monitor-card { padding: 16px; } .monitor-card__header { gap: 10px; } }
@media (prefers-reduced-motion: reduce) { .monitor-card, .monitor-card__detail :deep(svg) { transition: none; transform: none; } .monitor-card:hover { transform: none; } }
@media (forced-colors: active) { .monitor-card { border-color: ButtonText; } .monitor-card__status { border: 1px solid ButtonText; } }
</style>
