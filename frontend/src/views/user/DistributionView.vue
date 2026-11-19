<template>
  <AppLayout>
    <main class="distribution-page console-data-page console-user-operations console-distribution-page">
      <div class="distribution-page__shell">
        <DistributionPreview
          :title="t('distribution.headline')"
          :description="t('distribution.intro')"
          :eligibility-status="t('distribution.eligibilityStatus')"
          :items="previewItems"
        >
          <template #action>
            <button type="button" class="distribution-action distribution-action--primary" @click="requestAccess">
              <Icon name="userPlus" size="sm" aria-hidden="true" />
              <span>{{ t('distribution.cta') }}</span>
            </button>
            <button type="button" class="distribution-action distribution-action--secondary" @click="scrollToDetails">
              <span>{{ t('distribution.learnMore') }}</span>
              <Icon name="chevronRight" size="sm" aria-hidden="true" />
            </button>
          </template>
        </DistributionPreview>

        <div id="distribution-details" class="distribution-details">
          <section class="distribution-section distribution-mechanism">
            <header class="distribution-section__header">
              <h2>{{ t('distribution.mechanismTitle') }}</h2>
            </header>

            <div class="distribution-mechanism__grid">
              <article
                v-for="(step, index) in processItems"
                :key="step.title"
                class="distribution-step"
              >
                <div class="distribution-step__topline">
                  <span class="distribution-step__number">{{ String(index + 1).padStart(2, '0') }}</span>
                  <span class="distribution-step__icon" aria-hidden="true">
                    <Icon :name="step.icon" size="md" />
                  </span>
                </div>
                <h3>{{ step.title }}</h3>
                <p>{{ step.description }}</p>
                <span v-if="index < processItems.length - 1" class="distribution-step__connector" aria-hidden="true">
                  <Icon name="chevronRight" size="sm" />
                </span>
              </article>
            </div>
          </section>

          <section class="distribution-section distribution-benefits">
            <header class="distribution-section__header distribution-benefits__header">
              <h2>{{ t('distribution.benefitsTitle') }}</h2>
            </header>

            <div class="distribution-benefits__grid">
              <article v-for="benefit in benefitItems" :key="benefit.title" class="distribution-benefit">
                <span class="distribution-benefit__icon" aria-hidden="true">
                  <Icon :name="benefit.icon" size="md" />
                </span>
                <div>
                  <h3>{{ benefit.title }}</h3>
                  <p>{{ benefit.description }}</p>
                </div>
              </article>
            </div>
          </section>
        </div>

        <section class="distribution-callout">
          <div class="distribution-callout__glow" aria-hidden="true"></div>
          <span class="distribution-callout__icon" aria-hidden="true">
            <Icon name="sparkles" size="lg" />
          </span>
          <div class="distribution-callout__copy">
            <h2>{{ t('distribution.ctaTitle') }}</h2>
          </div>
          <button type="button" class="distribution-action distribution-action--primary" @click="requestAccess">
            <Icon name="userPlus" size="sm" aria-hidden="true" />
            <span>{{ t('distribution.cta') }}</span>
          </button>
        </section>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-user-operations.css'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import DistributionPreview from '@/features/distribution/DistributionPreview.vue'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const appStore = useAppStore()

const previewItems = computed(() => [
  {
    title: t('distribution.features.agentMultiplier.title'),
  },
  {
    title: t('distribution.features.retailMultiplier.title'),
  },
  {
    title: t('distribution.features.spread.title'),
  },
])

const processItems = computed(() => [
  {
    icon: 'badge' as const,
    title: t('distribution.steps.obtain.title'),
    description: t('distribution.steps.obtain.description'),
  },
  {
    icon: 'users' as const,
    title: t('distribution.steps.configure.title'),
    description: t('distribution.steps.configure.description'),
  },
  {
    icon: 'trendingUp' as const,
    title: t('distribution.steps.grow.title'),
    description: t('distribution.steps.grow.description'),
  },
])

const benefitItems = computed(() => [
  {
    icon: 'calculator' as const,
    title: t('distribution.benefits.transparent.title'),
    description: t('distribution.benefits.transparent.description'),
  },
  {
    icon: 'trendingUp' as const,
    title: t('distribution.benefits.flexible.title'),
    description: t('distribution.benefits.flexible.description'),
  },
  {
    icon: 'link' as const,
    title: t('distribution.benefits.longTerm.title'),
    description: t('distribution.benefits.longTerm.description'),
  },
  {
    icon: 'users' as const,
    title: t('distribution.benefits.support.title'),
    description: t('distribution.benefits.support.description'),
  },
])

function requestAccess(): void {
  appStore.showInfo(t('distribution.permissionNotice'))
}

function scrollToDetails(): void {
  const details = document.getElementById('distribution-details')
  if (!details) return

  const reduceMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
  details.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' })
}
</script>

<style scoped>
.distribution-page {
  min-height: calc(100vh - 4rem);
  min-height: calc(100dvh - 4rem);
  color: var(--color-text-primary);
}

.distribution-page__shell {
  width: min(1480px, calc(100% - 40px));
  margin-inline: auto;
  padding: 24px 0 40px;
}

.distribution-action {
  display: inline-flex;
  min-height: 42px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 0 15px;
  border-radius: 10px;
  cursor: pointer;
  font: inherit;
  font-size: .78rem;
  font-weight: 650;
  transition:
    border-color var(--motion-fast) var(--ease-standard),
    background-color var(--motion-fast) var(--ease-standard),
    color var(--motion-fast) var(--ease-standard),
    box-shadow var(--motion-fast) var(--ease-standard),
    transform var(--motion-fast) var(--ease-standard);
}

.distribution-action--primary {
  border: 1px solid var(--color-action);
  background: var(--color-action);
  color: var(--color-on-action);
  box-shadow: var(--shadow-xs);
}

.distribution-action--primary:hover {
  border-color: var(--color-action-hover);
  background: var(--color-action-hover);
  box-shadow: var(--shadow-sm);
  transform: translateY(-1px);
}

.distribution-action--secondary {
  border: 1px solid var(--color-border);
  background: var(--color-surface);
  color: var(--color-text-secondary);
}

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .distribution-action--secondary {
    background: var(--glass-bg);
    -webkit-backdrop-filter: blur(12px);
    backdrop-filter: blur(12px);
  }
}

.distribution-action--secondary:hover {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.distribution-section {
  min-width: 0;
  padding: 22px;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.distribution-details {
  display: grid;
  gap: 16px;
  margin-top: 16px;
}

#distribution-details {
  scroll-margin-block-start: 5.5rem;
}

.distribution-section__header {
  min-width: 0;
}

.distribution-section__header > * {
  min-width: 0;
}

.distribution-section__header h2,
.distribution-callout h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: 18px;
  font-weight: 650;
  line-height: 1.4;
}

.distribution-mechanism__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin-top: 18px;
}

.distribution-step {
  position: relative;
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 14px;
  background: var(--color-surface-soft);
}

.distribution-step__topline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.distribution-step__number {
  display: inline-grid;
  min-width: 34px;
  min-height: 24px;
  place-items: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 7px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  font-weight: 650;
}

.distribution-step__icon,
.distribution-benefit__icon,
.distribution-callout__icon {
  display: grid;
  place-items: center;
  border: 1px solid var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.distribution-step__icon {
  width: 36px;
  height: 36px;
  border-radius: 10px;
}

.distribution-step h3,
.distribution-benefit h3 {
  margin: 12px 0 0;
  color: var(--color-text-primary);
  font-size: 15px;
  font-weight: 620;
  line-height: 1.5;
}

.distribution-step p,
.distribution-benefit p {
  margin: 5px 0 0;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.6;
}

.distribution-step__connector {
  display: none;
}

.distribution-benefits {
  margin: 0;
}

.distribution-benefits__header {
  align-items: start;
}

.distribution-benefits__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-top: 12px;
}

.distribution-benefit {
  display: grid;
  grid-template-columns: 36px minmax(0, 1fr);
  align-items: start;
  gap: 12px;
  min-width: 0;
  padding: 14px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 12px;
  background: var(--color-surface-soft);
}

.distribution-benefit__icon {
  width: 36px;
  height: 36px;
  border-radius: 10px;
}

.distribution-benefit h3 {
  margin-top: 0;
}

.distribution-callout {
  position: relative;
  display: grid;
  grid-template-columns: 44px minmax(0, 1fr) auto;
  align-items: center;
  gap: 14px;
  margin-top: 16px;
  overflow: hidden;
  padding: 18px 20px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  background: var(--color-surface-soft);
  box-shadow: var(--shadow-xs);
}

.distribution-callout__glow {
  display: none;
}

.distribution-callout__icon,
.distribution-callout__copy,
.distribution-callout .distribution-action {
  position: relative;
  z-index: 1;
}

.distribution-callout__icon {
  width: 44px;
  height: 44px;
  border-radius: 11px;
  background: var(--color-surface);
}

.distribution-callout__copy {
  min-width: 0;
}

.distribution-callout h2 {
  font-size: 16px;
}

.distribution-action:focus-visible {
  outline: 2px solid var(--color-primary-ring);
  outline-offset: 2px;
}

@media (max-width: 1080px) {
  .distribution-benefits__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .distribution-mechanism__grid {
    grid-template-columns: 1fr;
  }

  .distribution-step__connector {
    display: none;
  }

  .distribution-callout {
    grid-template-columns: 44px minmax(0, 1fr);
  }

  .distribution-callout .distribution-action {
    grid-column: 1 / -1;
    justify-self: start;
  }
}

@media (max-width: 640px) {
  .distribution-page__shell {
    padding-top: 16px;
    padding-bottom: 28px;
  }

  .distribution-section {
    padding: 16px;
    border-radius: 14px;
  }

  .distribution-benefits__grid {
    grid-template-columns: 1fr;
  }

  .distribution-callout {
    grid-template-columns: 1fr;
    justify-items: start;
    padding: 16px;
  }

  .distribution-callout__icon {
    width: 40px;
    height: 40px;
  }

  .distribution-callout .distribution-action {
    width: 100%;
  }
}

@media (prefers-reduced-motion: reduce) {
  .distribution-action,
  .distribution-benefit {
    transition-duration: .01ms;
  }

  .distribution-action:hover {
    transform: none;
  }
}
</style>
