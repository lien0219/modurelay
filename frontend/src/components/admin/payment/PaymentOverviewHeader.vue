<template>
  <header class="console-data-heading">
    <h1 class="console-data-title">{{ t('nav.paymentDashboard') }}</h1>
    <div class="console-data-actions">
      <div class="console-admin-segmented flex shrink-0 rounded-lg border border-[var(--color-border)]" role="group" :aria-label="t('payment.admin.overviewPeriod')">
        <button
          v-for="period in periods"
          :key="period"
          type="button"
          class="whitespace-nowrap px-3 py-1.5 text-xs font-medium transition-colors first:rounded-l-lg last:rounded-r-lg"
          :class="days === period
            ? 'bg-primary-600 text-white'
            : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
          :aria-pressed="days === period"
          @click="emit('update:days', period)"
        >
          {{ period }}{{ t('payment.admin.daySuffix') }}
        </button>
      </div>
      <slot name="actions" />
      <button type="button" class="btn btn-secondary shrink-0" :disabled="loading" :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="emit('refresh')">
        <Icon name="refresh" size="md" :class="{ 'animate-spin': loading }" aria-hidden="true" />
      </button>
    </div>
  </header>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const periods = [7, 30, 90] as const
defineProps<{ days: number; loading: boolean }>()
const emit = defineEmits<{ 'update:days': [days: number]; refresh: [] }>()
</script>
