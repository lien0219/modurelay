<template>
  <AppLayout :enable-onboarding="false">
    <main data-testid="about-page" class="about-page console-content-page console-about-page">
      <div class="about-shell">
        <header class="about-heading">
          <div class="about-heading-copy">
            <div class="about-eyebrow-row">
              <span class="about-eyebrow-dot" aria-hidden="true"></span>
              <p class="about-eyebrow">{{ t('about.eyebrow') }}</p>
            </div>
            <h1 class="about-title">{{ t('about.title') }}</h1>
            <p class="about-lede">{{ t('about.description') }}</p>
          </div>
          <span class="about-scope">
            <span class="about-scope-dot" aria-hidden="true"></span>
            {{ t('about.scopeLabel') }}
          </span>
        </header>

        <section class="about-hero" aria-labelledby="about-hero-title">
          <div class="about-hero-copy">
            <div class="about-kicker">
              <Icon name="sparkles" size="sm" aria-hidden="true" />
              <span>{{ t('about.heroKicker') }}</span>
            </div>

            <h2 id="about-hero-title" class="about-hero-title">{{ t('about.heroTitle') }}</h2>
            <p class="about-hero-description">{{ t('about.heroDescription') }}</p>

            <ul class="about-hero-points">
              <li v-for="point in heroPoints" :key="point" class="about-point">
                <span class="about-point-icon">
                  <Icon name="checkCircle" size="sm" aria-hidden="true" />
                </span>
                {{ t('about.heroPoints.' + point) }}
              </li>
            </ul>
          </div>

          <div class="about-visual" role="img" :aria-label="t('about.visualAlt')">
            <div class="about-visual-heading">
              <span class="about-visual-icon"><Icon name="cpu" size="md" aria-hidden="true" /></span>
              <div class="about-visual-core">
                <strong>{{ t('about.visualCaption') }}</strong>
                <span>{{ t('about.visualAlt') }}</span>
              </div>
            </div>

            <div class="about-visual-services">
              <span class="about-signal">
                <span class="about-signal-icon"><Icon name="cpu" size="sm" aria-hidden="true" /></span>
                {{ t('about.services.aiProduct.title') }}
              </span>
              <span class="about-signal">
                <span class="about-signal-icon"><Icon name="link" size="sm" aria-hidden="true" /></span>
                {{ t('about.services.workflow.title') }}
              </span>
              <span class="about-signal">
                <span class="about-signal-icon"><Icon name="database" size="sm" aria-hidden="true" /></span>
                {{ t('about.services.tokenAssets.title') }}
              </span>
              <span class="about-signal">
                <span class="about-signal-icon"><Icon name="terminal" size="sm" aria-hidden="true" /></span>
                {{ t('about.services.customSoftware.title') }}
              </span>
            </div>

          </div>
        </section>

        <section class="about-capabilities" aria-labelledby="about-services-title">
          <div class="about-section-heading">
            <div>
              <p class="about-eyebrow">{{ t('about.servicesEyebrow') }}</p>
              <h2 id="about-services-title" class="about-section-title">
                {{ t('about.servicesTitle') }}
              </h2>
            </div>
            <p class="about-section-description">{{ t('about.servicesDescription') }}</p>
          </div>

          <div class="about-services-grid">
            <article v-for="(service, index) in services" :key="service.id" class="about-service">
              <div class="about-service-topline">
                <span class="about-service-index">{{ String(index + 1).padStart(2, '0') }}</span>
                <span class="about-service-icon">
                  <Icon :name="service.icon" size="md" aria-hidden="true" />
                </span>
              </div>
              <h3>{{ t('about.services.' + service.id + '.title') }}</h3>
              <p>{{ t('about.services.' + service.id + '.description') }}</p>
            </article>
          </div>
        </section>

        <section class="about-operating-model" aria-labelledby="about-industries-title">
          <div class="about-industries-card">
            <div class="about-section-card-heading">
              <div>
                <p class="about-eyebrow">{{ t('about.industriesEyebrow') }}</p>
                <h2 id="about-industries-title" class="about-section-title">
                  {{ t('about.industriesTitle') }}
                </h2>
              </div>
              <span class="about-section-chip">01</span>
            </div>

            <p class="about-section-description about-section-description-wide">
              {{ t('about.industriesDescription') }}
            </p>

            <div class="about-chips">
              <span v-for="industry in industries" :key="industry" class="about-chip">
                <span class="about-chip-dot" aria-hidden="true"></span>
                {{ t('about.industries.' + industry) }}
              </span>
            </div>
          </div>

          <div class="about-delivery-card">
            <div class="about-section-card-heading">
              <div>
                <p class="about-eyebrow">{{ t('about.deliveryEyebrow') }}</p>
                <h2 class="about-section-title">{{ t('about.deliveryTitle') }}</h2>
              </div>
              <span class="about-section-chip">02</span>
            </div>

            <ol class="about-delivery-list">
              <li v-for="(step, index) in deliverySteps" :key="step">
                <span class="about-step-number">{{ String(index + 1).padStart(2, '0') }}</span>
                <span class="about-step-copy">{{ t('about.delivery.' + step) }}</span>
              </li>
            </ol>
          </div>
        </section>

        <section class="about-contact" aria-labelledby="about-contact-title">
          <div class="about-contact-copy">
            <p class="about-eyebrow about-contact-eyebrow">{{ t('about.contactEyebrow') }}</p>
            <h2 id="about-contact-title" class="about-contact-title">
              {{ t('about.contactTitle') }}
            </h2>
            <p class="about-contact-description">{{ t('about.contactDescription') }}</p>
          </div>

          <div class="about-contact-actions">
            <p class="about-ticket-hint">{{ t('about.ticketHint') }}</p>
            <RouterLink to="/tickets" class="btn btn-primary about-ticket-action">
              <Icon name="chatBubble" size="sm" aria-hidden="true" />
              <span>{{ t('about.ticketAction') }}</span>
              <Icon name="arrowRight" size="sm" aria-hidden="true" />
            </RouterLink>
          </div>
        </section>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-user-content.css'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()

const heroPoints = ['delivery', 'integration', 'iteration'] as const
const industries = [
  'ai',
  'ecommerce',
  'livestream',
  'metaverse',
  'internet',
  'education',
  'crossBorder',
  'payments',
] as const
const deliverySteps = ['consulting', 'solution', 'engineering', 'integration', 'iteration'] as const
const services = [
  { id: 'aiProduct', icon: 'cpu' },
  { id: 'automation', icon: 'bolt' },
  { id: 'productivity', icon: 'trendingUp' },
  { id: 'workflow', icon: 'link' },
  { id: 'knowledgeOrganization', icon: 'beaker' },
  { id: 'tokenAssets', icon: 'database' },
  { id: 'saas', icon: 'cube' },
  { id: 'knowledgeBase', icon: 'book' },
  { id: 'customSoftware', icon: 'terminal' },
  { id: 'gameDevelopment', icon: 'sparkles' },
] as const
</script>

<style scoped>
.about-page {
  min-width: 0;
  color: var(--color-text-primary);
}

.about-shell {
  display: grid;
  width: 100%;
  gap: 28px;
  padding-block: 24px 40px;
}

.about-heading,
.about-section-heading,
.about-section-card-heading,
.about-contact {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 24px;
}

.about-heading-copy,
.about-section-heading > div,
.about-contact-copy,
.about-hero-copy {
  min-width: 0;
}

.about-eyebrow-row {
  display: flex;
  align-items: center;
  gap: 9px;
}

.about-eyebrow-dot,
.about-scope-dot,
.about-chip-dot {
  display: inline-block;
  flex: 0 0 auto;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-primary);
}

.about-eyebrow {
  margin: 0;
  color: var(--color-primary);
  font-size: 12px;
  font-weight: 700;
  letter-spacing: .04em;
}

.about-title {
  margin: 7px 0 0;
  font-size: clamp(26px, 3vw, 34px);
  font-weight: 700;
  line-height: 1.2;
  letter-spacing: -.025em;
}

.about-lede,
.about-hero-description,
.about-section-description,
.about-service p,
.about-contact-description,
.about-ticket-hint {
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.7;
}

.about-lede {
  max-width: 760px;
  margin: 10px 0 0;
}

.about-scope {
  display: inline-flex;
  flex: 0 0 auto;
  min-height: 36px;
  align-items: center;
  gap: 9px;
  padding: 0 12px;
  border: 1px solid var(--color-primary-border);
  border-radius: 999px;
  color: var(--color-primary);
  background: var(--color-primary-soft);
  font-size: 12px;
  font-weight: 650;
}

.about-scope-dot {
  width: 7px;
  height: 7px;
  background: var(--color-success);
}

.about-hero {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(280px, .8fr);
  gap: 28px;
  align-items: stretch;
  padding: clamp(20px, 3vw, 32px);
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.about-hero-copy {
  display: flex;
  flex-direction: column;
  justify-content: center;
}

.about-kicker {
  display: inline-flex;
  width: fit-content;
  min-height: 30px;
  align-items: center;
  gap: 8px;
  padding: 0 10px;
  border: 1px solid var(--color-primary-border);
  border-radius: 999px;
  color: var(--color-primary);
  background: var(--color-primary-soft);
  font-size: 12px;
  font-weight: 650;
}

.about-hero-title {
  max-width: 720px;
  margin: 18px 0 0;
  font-size: clamp(24px, 3vw, 34px);
  font-weight: 700;
  line-height: 1.3;
  letter-spacing: -.025em;
  text-wrap: balance;
}

.about-hero-description {
  max-width: 720px;
  margin: 12px 0 0;
}

.about-hero-points {
  display: flex;
  flex-wrap: wrap;
  gap: 9px;
  margin: 20px 0 0;
  padding: 0;
  list-style: none;
}

.about-point {
  display: inline-flex;
  min-height: 34px;
  align-items: center;
  gap: 7px;
  padding: 5px 10px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 9px;
  color: var(--color-text-secondary);
  background: var(--color-surface-soft);
  font-size: 12px;
  font-weight: 600;
}

.about-point-icon {
  display: inline-flex;
  color: var(--color-success);
}

.about-visual {
  display: flex;
  min-width: 0;
  flex-direction: column;
  justify-content: center;
  gap: 22px;
  padding: 22px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 12px;
  background: var(--color-surface-soft);
}

.about-visual-heading {
  display: flex;
  align-items: center;
  gap: 14px;
}

.about-visual-icon,
.about-service-icon {
  display: inline-grid;
  flex: 0 0 auto;
  width: 42px;
  height: 42px;
  place-items: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 11px;
  color: var(--color-primary);
  background: var(--color-primary-soft);
}

.about-visual-core {
  display: grid;
  min-width: 0;
  gap: 3px;
}

.about-visual-core strong {
  color: var(--color-text-primary);
  font-size: 15px;
  font-weight: 700;
}

.about-visual-core span {
  color: var(--color-text-muted);
  font-size: 12px;
}

.about-visual-services {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 9px;
}

.about-signal {
  display: flex;
  min-width: 0;
  min-height: 40px;
  align-items: center;
  gap: 8px;
  padding: 8px 9px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 9px;
  color: var(--color-text-secondary);
  background: var(--color-surface);
  font-size: 12px;
  font-weight: 600;
  overflow-wrap: anywhere;
}

.about-signal-icon {
  display: inline-flex;
  flex: 0 0 auto;
  color: var(--color-primary);
}

.about-capabilities {
  display: grid;
  gap: 16px;
}

.about-section-heading {
  align-items: end;
}

.about-section-title {
  margin: 5px 0 0;
  color: var(--color-text-primary);
  font-size: 20px;
  font-weight: 700;
  line-height: 1.35;
}

.about-section-description {
  max-width: 600px;
  margin: 0;
}

.about-services-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.about-service,
.about-industries-card,
.about-delivery-card {
  min-width: 0;
  border: 1px solid var(--color-border);
  border-radius: 13px;
  background: var(--color-surface);
}

.about-service {
  display: flex;
  min-height: 178px;
  flex-direction: column;
  align-items: flex-start;
  padding: 16px;
  transition: border-color 160ms ease, box-shadow 160ms ease, transform 160ms ease;
}

.about-service:hover {
  transform: translateY(-1px);
  border-color: var(--color-primary-border);
  box-shadow: var(--shadow-sm);
}

.about-service-topline {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.about-service-index,
.about-section-chip {
  color: var(--color-text-muted);
  font-size: 11px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.about-service-icon {
  width: 36px;
  height: 36px;
  border-radius: 10px;
}

.about-service h3 {
  margin: 14px 0 0;
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 700;
  line-height: 1.5;
}

.about-service p {
  margin: 7px 0 0;
  font-size: 12px;
  line-height: 1.65;
}

.about-operating-model {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) minmax(0, .9fr);
  gap: 14px;
}

.about-industries-card,
.about-delivery-card {
  padding: 20px;
}

.about-section-card-heading {
  align-items: center;
}

.about-section-description-wide {
  margin-top: 10px;
}

.about-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 18px;
}

.about-chip {
  display: inline-flex;
  min-height: 30px;
  align-items: center;
  gap: 7px;
  padding: 0 10px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 999px;
  color: var(--color-text-secondary);
  background: var(--color-surface-soft);
  font-size: 12px;
  font-weight: 600;
}

.about-chip-dot {
  width: 6px;
  height: 6px;
}

.about-delivery-list {
  display: grid;
  gap: 10px;
  margin: 16px 0 0;
  padding: 0;
  list-style: none;
}

.about-delivery-list li {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 11px;
}

.about-step-number {
  display: inline-grid;
  flex: 0 0 auto;
  width: 28px;
  height: 28px;
  place-items: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 8px;
  color: var(--color-primary);
  background: var(--color-primary-soft);
  font-size: 11px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.about-step-copy {
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.5;
}

.about-contact {
  align-items: center;
  padding: clamp(20px, 3vw, 28px);
  border: 1px solid var(--color-primary-border);
  border-radius: 16px;
  background: color-mix(in srgb, var(--color-primary-soft) 54%, var(--color-surface));
}

.about-contact-copy {
  max-width: 660px;
}

.about-contact-title {
  margin: 6px 0 0;
  color: var(--color-text-primary);
  font-size: clamp(19px, 2.2vw, 24px);
  font-weight: 700;
  line-height: 1.35;
}

.about-contact-description {
  margin: 8px 0 0;
}

.about-contact-actions {
  display: grid;
  min-width: min(100%, 320px);
  gap: 10px;
}

.about-ticket-hint {
  margin: 0;
  font-size: 12px;
}

.about-ticket-action {
  display: inline-flex;
  min-height: 42px;
  align-items: center;
  justify-content: center;
  gap: 9px;
  padding-inline: 16px;
  border-radius: 10px;
  text-decoration: none;
}

.about-ticket-action:focus-visible {
  outline: 2px solid var(--color-primary-ring);
  outline-offset: 3px;
}

@media (max-width: 1023px) {
  .about-services-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 767px) {
  .about-shell {
    gap: 22px;
    padding-block: 18px 28px;
  }

  .about-heading,
  .about-section-heading,
  .about-contact {
    align-items: flex-start;
    flex-direction: column;
    gap: 14px;
  }

  .about-hero,
  .about-operating-model {
    grid-template-columns: minmax(0, 1fr);
  }

  .about-visual {
    padding: 16px;
  }

  .about-contact-actions {
    width: 100%;
  }
}

@media (max-width: 480px) {
  .about-services-grid,
  .about-visual-services {
    grid-template-columns: minmax(0, 1fr);
  }

  .about-hero {
    gap: 20px;
    padding: 18px;
  }

  .about-industries-card,
  .about-delivery-card {
    padding: 16px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .about-service {
    transition: none;
  }

  .about-service:hover {
    transform: none;
  }
}
</style>
