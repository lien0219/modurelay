<template>
  <section class="distribution-preview" aria-labelledby="distribution-preview-title">
    <div class="distribution-preview__content">
      <h1 id="distribution-preview-title" class="distribution-preview__title">{{ title }}</h1>
      <p class="distribution-preview__description">{{ description }}</p>

      <div class="distribution-preview__status-group">
        <div class="distribution-preview__status distribution-preview__status--eligibility">
          <Icon name="badge" size="sm" aria-hidden="true" />
          <span>{{ eligibilityStatus }}</span>
        </div>
      </div>

      <div v-if="$slots.action" class="distribution-preview__action">
        <slot name="action" />
      </div>

      <ul class="distribution-preview__features">
        <li v-for="(item, index) in items" :key="item.title" class="distribution-preview__feature">
          <span class="distribution-preview__feature-icon" aria-hidden="true">
            <Icon :name="featureIcon(index)" size="sm" />
          </span>
          <span class="distribution-preview__feature-copy">
            <strong>{{ item.title }}</strong>
          </span>
        </li>
      </ul>

    </div>

  </section>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'

interface PreviewItem {
  title: string
}

defineProps<{
  title: string
  description: string
  eligibilityStatus: string
  items: PreviewItem[]
}>()

function featureIcon(index: number): 'badge' | 'trendingUp' | 'calculator' {
  return (['badge', 'trendingUp', 'calculator'] as const)[index % 3]
}
</script>

<style scoped>
.distribution-preview {
  position: relative;
  display: block;
  min-height: 0;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 18px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.distribution-preview__content {
  position: relative;
  min-width: 0;
  padding: 34px 38px;
}

.distribution-preview__title {
  max-width: 760px;
  margin: 0;
  color: var(--color-text-primary);
  font-size: 24px;
  font-weight: 650;
  line-height: 1.35;
  letter-spacing: normal;
  text-wrap: balance;
}

.distribution-preview__description {
  max-width: 720px;
  margin: 8px 0 0;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.6;
}

.distribution-preview__status-group {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 1rem;
}

.distribution-preview__features {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin: 1.45rem 0 0;
  padding: 0;
  list-style: none;
}

.distribution-preview__feature {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 9px;
  padding: 10px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 11px;
  background: var(--color-surface);
  background: var(--color-surface-soft);
}

.distribution-preview__feature-icon {
  display: grid;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  place-items: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 9px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.distribution-preview__feature-copy {
  display: grid;
  min-width: 0;
  gap: 3px;
}

.distribution-preview__feature-copy strong {
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 660;
  line-height: 1.35;
}

.distribution-preview__action {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 1.4rem;
}

.distribution-preview__status {
  display: inline-flex;
  min-height: 30px;
  align-items: center;
  gap: 6px;
  padding: 0 9px;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  background: var(--color-surface-overlay);
  background: var(--glass-bg);
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 620;
  box-shadow: var(--shadow-xs);
}

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .distribution-preview__status {
    background: var(--glass-bg);
    -webkit-backdrop-filter: blur(12px);
    backdrop-filter: blur(12px);
  }
}

@media (max-width: 640px) {
  .distribution-preview {
    min-height: auto;
    border-radius: 14px;
  }

  .distribution-preview__content {
    padding: 22px 20px;
  }

  .distribution-preview__features {
    grid-template-columns: 1fr;
  }

  .distribution-preview__action :deep(button) {
    width: 100%;
  }
}

@media (prefers-reduced-motion: reduce) {
  .distribution-preview__action :deep(button) {
    transition-duration: .01ms;
  }
}
</style>
