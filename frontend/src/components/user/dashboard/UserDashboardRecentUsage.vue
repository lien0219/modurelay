<template>
  <div class="dashboard-recent">
    <div class="dashboard-recent__header">
      <h2 class="dashboard-recent__title">{{ t('dashboard.recentUsage') }}</h2>
      <span class="dashboard-recent__range">{{ t('dashboard.last7Days') }}</span>
    </div>
    <div class="dashboard-recent__body">
      <div v-if="loading" class="flex items-center justify-center py-12">
        <LoadingSpinner size="lg" />
      </div>
      <div v-else-if="data.length === 0" class="py-8">
        <EmptyState :title="t('dashboard.noUsageRecords')" :description="t('dashboard.startUsingApi')" />
      </div>
      <div v-else class="dashboard-usage-list">
        <div v-for="log in data" :key="log.id" class="dashboard-usage-entry">
          <div class="dashboard-usage-entry__identity">
            <div class="dashboard-usage-entry__icon">
              <Icon name="beaker" size="md" class="text-primary-600 dark:text-primary-400" />
            </div>
            <div class="dashboard-usage-entry__copy">
              <p class="dashboard-usage-entry__model">{{ log.model }}</p>
              <p class="text-xs text-gray-500 dark:text-dark-400">{{ formatDateTime(log.created_at) }}</p>
            </div>
          </div>
          <div class="dashboard-usage-entry__amounts">
            <p class="dashboard-usage-entry__cost">
              <span class="text-green-600 dark:text-green-400" :title="t('dashboard.actual')">${{ formatCost(log.actual_cost) }}</span>
              <span v-if="log.total_cost != null" class="font-normal text-gray-400 dark:text-gray-500" :title="t('dashboard.standard')"> / ${{ formatCost(log.total_cost) }}</span>
            </p>
            <p class="text-xs text-gray-500 dark:text-dark-400">{{ (log.input_tokens + log.output_tokens).toLocaleString() }} tokens</p>
          </div>
        </div>

        <router-link to="/usage" class="dashboard-usage-all">
          {{ t('dashboard.viewAllUsage') }}
          <Icon name="arrowRight" size="sm" />
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'
import type { UsageLog } from '@/types'

defineProps<{
  data: UsageLog[]
  loading: boolean
}>()
const { t } = useI18n()
const formatCost = (c: number | null | undefined): string => {
  return typeof c === 'number' && Number.isFinite(c) ? c.toFixed(4) : ''
}
</script>

<style scoped>
.dashboard-recent {
  min-width: 0;
  border: 1px solid var(--color-border);
  border-radius: 18px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.dashboard-recent__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  padding: 20px 22px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.dashboard-recent__title {
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 600;
}

.dashboard-recent__range {
  padding: 4px 9px;
  border: 1px solid var(--color-border);
  border-radius: 7px;
  color: var(--color-text-secondary);
  background: var(--color-surface-soft);
  font-size: 12px;
}

.dashboard-recent__body {
  min-width: 0;
  padding: 0 22px;
}

.dashboard-usage-entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, auto);
  align-items: center;
  gap: 16px;
  min-width: 0;
  padding: 17px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.dashboard-usage-entry__identity {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 12px;
}

.dashboard-usage-entry__icon {
  display: grid;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  place-items: center;
  border: 1px solid var(--color-border-subtle);
  border-radius: 11px;
  background: var(--color-surface-soft);
}

.dashboard-usage-entry__icon :deep(svg) {
  color: var(--color-primary);
}

.dashboard-usage-entry__copy {
  min-width: 0;
}

.dashboard-usage-entry__model {
  margin-bottom: 4px;
  color: var(--color-text-primary);
  font-size: 13px;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.dashboard-usage-entry__amounts {
  min-width: 0;
  text-align: right;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.dashboard-usage-entry__cost {
  display: flex;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 2px 5px;
  margin-bottom: 4px;
  font-size: 13px;
  font-weight: 600;
}

.dashboard-usage-entry__cost > span:first-child {
  color: var(--color-primary);
}

.dashboard-usage-entry__cost > span:last-child:not(:first-child) {
  color: var(--color-text-muted);
  font-size: 12px;
}

.dashboard-usage-all {
  display: flex;
  min-height: 52px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border-radius: 9px;
  color: var(--color-primary);
  font-size: 13px;
  font-weight: 500;
  transition: color 140ms ease, background-color 140ms ease;
}

.dashboard-usage-all:hover {
  color: var(--color-primary-hover);
  background: var(--color-primary-soft);
}

.dashboard-usage-all:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

@media (max-width: 599px) {
  .dashboard-recent {
    border-radius: 15px;
  }

  .dashboard-recent__header {
    padding: 18px;
  }

  .dashboard-recent__body {
    padding: 0 18px;
  }

  .dashboard-usage-entry {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
  }

  .dashboard-usage-entry__amounts {
    padding-left: 48px;
    text-align: left;
  }

  .dashboard-usage-entry__cost {
    justify-content: flex-start;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dashboard-usage-all {
    transition: none;
  }
}
</style>
