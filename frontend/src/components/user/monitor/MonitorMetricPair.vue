<template>
  <dl class="monitor-metrics">
    <div class="monitor-metrics__item">
      <dt class="monitor-metrics__label">
        <Icon :name="primaryIcon" size="xs" />
        <span>{{ primaryLabel }}</span>
      </dt>
      <dd class="monitor-metrics__value">
        {{ primaryValue }}<span>{{ primaryUnit }}</span>
      </dd>
    </div>
    <div class="monitor-metrics__item">
      <dt class="monitor-metrics__label">
        <Icon :name="secondaryIcon" size="xs" />
        <span>{{ secondaryLabel }}</span>
      </dt>
      <dd class="monitor-metrics__value">
        {{ secondaryValue }}<span>{{ secondaryUnit }}</span>
      </dd>
    </div>
  </dl>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'

defineProps<{
  primaryLabel: string
  primaryValue: string
  primaryUnit: string
  primaryIcon: 'bolt' | 'globe' | 'clock' | 'link'
  secondaryLabel: string
  secondaryValue: string
  secondaryUnit: string
  secondaryIcon: 'bolt' | 'globe' | 'clock' | 'link'
}>()
</script>

<style scoped>
.monitor-metrics { display: grid; min-width: 0; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; margin-top: 18px; padding: 14px 0; border-block: 1px solid var(--color-border-subtle); }
.monitor-metrics__item { min-width: 0; }
.monitor-metrics__label { display: flex; align-items: center; gap: 6px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.monitor-metrics__label :deep(svg) { flex: none; color: var(--color-text-muted); }
.monitor-metrics__value { margin: 6px 0 0; color: var(--color-text-primary); font-size: 20px; font-weight: 650; font-variant-numeric: tabular-nums; line-height: 1.3; overflow-wrap: anywhere; }
.monitor-metrics__value > span { margin-left: 4px; color: var(--color-text-muted); font-size: 12px; font-weight: 400; }
</style>
