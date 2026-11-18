<template>
  <section class="dashboard-shortcuts" :aria-label="t('dashboard.quickActions')">
    <div class="dashboard-shortcuts__header">
      <h2 class="dashboard-shortcuts__title">{{ t('dashboard.quickActions') }}</h2>
    </div>
    <div class="dashboard-shortcuts__list" :class="{ 'dashboard-shortcuts__list--expanded': canUseBatchImage }">
      <button type="button" @click="router.push('/keys')" class="dashboard-shortcut dashboard-shortcut--primary">
        <div class="dashboard-shortcut__icon" aria-hidden="true">
          <Icon name="key" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.createApiKey') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.generateNewKey') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="dashboard-shortcut__arrow"
          aria-hidden="true"
        />
      </button>

      <button type="button" @click="router.push('/usage')" class="dashboard-shortcut">
        <div class="dashboard-shortcut__icon dashboard-shortcut__icon--accent" aria-hidden="true">
          <Icon name="chart" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.viewUsage') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.checkDetailedLogs') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="dashboard-shortcut__arrow"
          aria-hidden="true"
        />
      </button>

      <button v-if="canUseBatchImage" type="button" @click="router.push('/batch-image')" class="dashboard-shortcut">
        <div class="dashboard-shortcut__icon" aria-hidden="true">
          <Icon name="sparkles" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.batchImageAgent') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.batchImageAgentDesc') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="dashboard-shortcut__arrow"
          aria-hidden="true"
        />
      </button>

      <button type="button" @click="router.push('/redeem')" class="dashboard-shortcut">
        <div class="dashboard-shortcut__icon dashboard-shortcut__icon--neutral" aria-hidden="true">
          <Icon name="gift" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="dashboard-shortcut__label">{{ t('dashboard.redeemCode') }}</p>
          <p class="dashboard-shortcut__description">{{ t('dashboard.addBalanceWithCode') }}</p>
        </div>
        <Icon
          name="chevronRight"
          size="md"
          class="dashboard-shortcut__arrow"
          aria-hidden="true"
        />
      </button>
    </div>
  </section>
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
}

.dashboard-shortcuts__header {
  margin-bottom: 12px;
}

.dashboard-shortcuts__title {
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 600;
  line-height: 1.5;
}

.dashboard-shortcuts__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-items: stretch;
  gap: 12px;
}

.dashboard-shortcut {
  display: flex;
  width: 100%;
  min-width: 0;
  min-height: 88px;
  align-items: center;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  background: var(--color-surface);
  color: var(--color-text-primary);
  text-align: left;
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs);
  transition: transform 180ms ease, border-color 180ms ease, background-color 180ms ease, box-shadow 180ms ease;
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
  border: 1px solid var(--color-primary-border);
  border-radius: 10px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.dashboard-shortcut__icon--accent {
  border-color: var(--color-border-subtle);
  background: var(--color-accent-soft);
  color: var(--color-accent);
}

.dashboard-shortcut__icon--neutral {
  border-color: var(--color-border-subtle);
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
}

.dashboard-shortcut__arrow {
  flex-shrink: 0;
  color: var(--color-text-muted);
  transition: transform 180ms ease, color 180ms ease;
}

.dashboard-shortcut__label {
  color: inherit;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.dashboard-shortcut__description {
  margin-top: 3px;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.dashboard-shortcut--primary {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
}

.dashboard-shortcut--primary .dashboard-shortcut__icon {
  background: var(--color-surface);
}

@media (min-width: 640px) {
  .dashboard-shortcuts__list {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (min-width: 1024px) {
  .dashboard-shortcuts__list {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .dashboard-shortcuts__list--expanded {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}

@media (hover: hover) and (pointer: fine) {
  .dashboard-shortcut:hover {
    transform: translateY(-1px);
    border-color: var(--color-primary-border);
    background: var(--color-surface-raised);
    box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-sm);
  }

  .dashboard-shortcut--primary:hover {
    border-color: var(--color-primary);
    background: var(--color-primary-soft);
  }

  .dashboard-shortcut:hover .dashboard-shortcut__arrow {
    transform: translateX(2px);
    color: var(--color-primary);
  }
}

.dashboard-shortcut:active {
  transform: translateY(0);
  background: var(--color-surface-soft);
}

@media (prefers-reduced-motion: reduce) {
  .dashboard-shortcut,
  .dashboard-shortcut__arrow {
    transition: none;
  }

  .dashboard-shortcut:hover,
  .dashboard-shortcut:hover .dashboard-shortcut__arrow {
    transform: none;
  }
}

@media (forced-colors: active) {
  .dashboard-shortcut,
  .dashboard-shortcut:hover,
  .dashboard-shortcut:active,
  .dashboard-shortcut__icon,
  .dashboard-shortcut--primary .dashboard-shortcut__icon {
    border-color: ButtonText;
    background: Canvas;
    color: CanvasText;
    box-shadow: none;
  }

  .dashboard-shortcut--primary,
  .dashboard-shortcut:hover {
    border-color: Highlight;
    background: Canvas;
  }

  .dashboard-shortcut__description,
  .dashboard-shortcut__arrow,
  .dashboard-shortcut:hover .dashboard-shortcut__arrow {
    color: CanvasText;
  }

  .dashboard-shortcut:focus-visible {
    outline-color: Highlight;
  }
}
</style>
