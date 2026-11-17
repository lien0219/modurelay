<template>
  <div class="dashboard-shortcuts">
    <div class="dashboard-shortcuts__header">
      <h2 class="dashboard-shortcuts__title">{{ t('dashboard.quickActions') }}</h2>
    </div>
    <div class="dashboard-shortcuts__list">
      <button @click="router.push('/keys')" class="dashboard-shortcut group">
        <div class="dashboard-shortcut__icon">
          <Icon name="key" size="lg" class="text-primary-600 dark:text-primary-400" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.createApiKey') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.generateNewKey') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="text-gray-400 transition-colors group-hover:text-primary-500 dark:text-dark-500"
        />
      </button>

      <button @click="router.push('/usage')" class="dashboard-shortcut group">
        <div class="dashboard-shortcut__icon">
          <Icon name="chart" size="lg" class="text-secondary-600 dark:text-secondary-400" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.viewUsage') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.checkDetailedLogs') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="text-gray-400 transition-colors group-hover:text-secondary-500 dark:text-dark-500"
        />
      </button>

      <button v-if="canUseBatchImage" @click="router.push('/batch-image')" class="dashboard-shortcut group">
        <div class="dashboard-shortcut__icon">
          <Icon name="sparkles" size="lg" class="text-primary-600 dark:text-primary-400" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.batchImageAgent') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.batchImageAgentDesc') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="text-gray-400 transition-colors group-hover:text-primary-500 dark:text-dark-500"
        />
      </button>

      <button @click="router.push('/redeem')" class="dashboard-shortcut group">
        <div class="dashboard-shortcut__icon">
          <Icon name="gift" size="lg" class="text-amber-600 dark:text-amber-400" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.redeemCode') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.addBalanceWithCode') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="text-gray-400 transition-colors group-hover:text-amber-500 dark:text-dark-500"
        />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
const router = useRouter()
const { t } = useI18n()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()

onMounted(() => {
  void refreshBatchImageAccess()
})
</script>

<style scoped>
.dashboard-shortcuts {
  min-width: 0;
  border: 1px solid var(--color-border);
  border-radius: 18px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.dashboard-shortcuts__header {
  padding: 20px 22px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.dashboard-shortcuts__title {
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 600;
}

.dashboard-shortcuts__list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px;
}

.dashboard-shortcut {
  display: flex;
  width: 100%;
  min-width: 0;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border: 1px solid transparent;
  border-radius: 12px;
  color: var(--color-text-primary);
  text-align: left;
  transition: border-color 150ms ease, background-color 150ms ease, box-shadow 150ms ease;
}

.dashboard-shortcut:hover {
  border-color: var(--color-border);
  background: var(--color-surface-soft);
}

.dashboard-shortcut:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

.dashboard-shortcut__icon {
  display: grid;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  place-items: center;
  border: 1px solid var(--color-border-subtle);
  border-radius: 10px;
  background: var(--color-surface-soft);
}

.dashboard-shortcut__icon :deep(svg) {
  color: var(--color-primary);
}

.dashboard-shortcut__label {
  color: inherit;
  font-size: 13px;
  font-weight: 600;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.dashboard-shortcut__description {
  margin-top: 3px;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.dashboard-shortcut:first-child {
  border-color: var(--color-action);
  color: var(--color-on-action);
  background: var(--color-action);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs);
}

.dashboard-shortcut:first-child:hover {
  border-color: var(--color-action-hover);
  background: var(--color-action-hover);
}

.dashboard-shortcut:first-child .dashboard-shortcut__description {
  color: var(--color-on-action);
  opacity: 0.8;
}

.dashboard-shortcut:first-child .dashboard-shortcut__icon {
  border-color: var(--color-on-action);
  background: transparent;
}

.dashboard-shortcut:first-child .dashboard-shortcut__icon :deep(svg),
.dashboard-shortcut:first-child > :deep(svg) {
  color: var(--color-on-action);
}

@media (max-width: 599px) {
  .dashboard-shortcuts {
    border-radius: 15px;
  }

  .dashboard-shortcuts__header {
    padding: 18px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dashboard-shortcut {
    transition: none;
  }
}
</style>
