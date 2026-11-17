<template>
  <AppLayout>
    <main class="plan-store-page">
      <div class="plan-store-shell">
        <section class="plan-store-hero">
          <div class="plan-store-hero__copy">
            <p class="plan-store-eyebrow">MODURELAY / PLAN STORE</p>
            <h1 class="plan-store-title">
              {{ t('planCatalog.storeHeroTitleLead') }}
              <span>{{ t('planCatalog.storeHeroTitleAccent') }}</span>
            </h1>
            <p class="plan-store-description">{{ t('planCatalog.storeHeroDescription') }}</p>

            <div class="plan-store-highlights" aria-label="plan store highlights">
              <div class="plan-store-highlight">
                <span class="plan-store-highlight__icon"><Icon name="grid" size="md" aria-hidden="true" /></span>
                <span><strong>{{ t('planCatalog.highlightPlans') }}</strong><small>{{ t('planCatalog.highlightPlansDesc') }}</small></span>
              </div>
              <div class="plan-store-highlight">
                <span class="plan-store-highlight__icon plan-store-highlight__icon--accent"><Icon name="clock" size="md" aria-hidden="true" /></span>
                <span><strong>{{ t('planCatalog.highlightPeriods') }}</strong><small>{{ t('planCatalog.highlightPeriodsDesc') }}</small></span>
              </div>
              <div class="plan-store-highlight">
                <span class="plan-store-highlight__icon"><Icon name="chart" size="md" aria-hidden="true" /></span>
                <span><strong>{{ t('planCatalog.highlightQuota') }}</strong><small>{{ t('planCatalog.highlightQuotaDesc') }}</small></span>
              </div>
              <div class="plan-store-highlight">
                <span class="plan-store-highlight__icon plan-store-highlight__icon--accent"><Icon name="externalLink" size="md" aria-hidden="true" /></span>
                <span><strong>{{ t('planCatalog.highlightPayment') }}</strong><small>{{ t('planCatalog.highlightPaymentDesc') }}</small></span>
              </div>
            </div>
          </div>

          <div class="plan-store-hero__visual" aria-hidden="true">
            <div class="plan-store-visual-orbit plan-store-visual-orbit--one"></div>
            <div class="plan-store-visual-orbit plan-store-visual-orbit--two"></div>
            <div class="plan-store-stack">
              <span class="plan-store-stack__layer plan-store-stack__layer--back"></span>
              <span class="plan-store-stack__layer plan-store-stack__layer--mid"></span>
              <span class="plan-store-stack__layer plan-store-stack__layer--front">
                <span class="plan-store-stack__mark">AI</span>
              </span>
            </div>
            <span
              v-for="(provider, index) in heroProviders"
              :key="provider"
              class="plan-store-provider"
              :class="'plan-store-provider--' + (index + 1)"
            >
              <span class="plan-store-provider__dot"></span>
              {{ provider }}
            </span>
            <div class="plan-store-visual-caption">
              <strong>{{ t('planCatalog.heroVisualTitle') }}</strong>
              <span>{{ t('planCatalog.heroVisualSubtitle') }}</span>
            </div>
          </div>
        </section>

        <template v-if="loading">
          <section class="plan-store-toolbar plan-store-toolbar--loading" aria-hidden="true">
            <span v-for="i in 4" :key="i" class="plan-store-skeleton-chip"></span>
          </section>
          <div class="plan-store-grid">
            <article v-for="i in 3" :key="i" class="plan-card plan-card--skeleton" aria-hidden="true">
              <span class="plan-card-skeleton plan-card-skeleton--short"></span>
              <span class="plan-card-skeleton plan-card-skeleton--title"></span>
              <span class="plan-card-skeleton plan-card-skeleton--price"></span>
              <span class="plan-card-skeleton plan-card-skeleton--block"></span>
              <span class="plan-card-skeleton plan-card-skeleton--button"></span>
            </article>
          </div>
        </template>

        <section v-else-if="error" class="plan-store-state" role="alert">
          <span class="plan-store-state__icon plan-store-state__icon--error"><Icon name="exclamationCircle" size="lg" aria-hidden="true" /></span>
          <strong>{{ t('planCatalog.loadErrorTitle') }}</strong>
          <p>{{ error }}</p>
          <button type="button" class="plan-store-state__button" @click="loadPlans">
            <Icon name="refresh" size="sm" aria-hidden="true" />
            {{ t('common.retry') }}
          </button>
        </section>

        <section v-else-if="!items.length" class="plan-store-state" role="status">
          <span class="plan-store-state__icon"><Icon name="cube" size="lg" aria-hidden="true" /></span>
          <strong>{{ t('planCatalog.emptyTitle') }}</strong>
          <p>{{ t('planCatalog.empty') }}</p>
        </section>

        <template v-else>
          <section class="plan-store-toolbar">
            <div class="plan-store-filters" role="tablist" :aria-label="t('planCatalog.filterLabel')">
              <button
                v-for="filter in availableFilters"
                :key="filter"
                type="button"
                class="plan-store-filter"
                :class="{ 'is-active': activeFilter === filter }"
                role="tab"
                :aria-selected="activeFilter === filter"
                @click="activeFilter = filter"
              >
                {{ filterLabel(filter) }}
                <span>{{ filterCount(filter) }}</span>
              </button>
            </div>

            <div class="plan-store-summary">
              <span class="plan-store-summary__icon"><Icon name="globe" size="sm" aria-hidden="true" /></span>
              <span>{{ currencySummary }}</span>
              <span class="plan-store-summary__divider" aria-hidden="true"></span>
              <span>{{ t('planCatalog.visiblePlans', { count: filteredItems.length }) }}</span>
            </div>
          </section>

          <div class="plan-store-grid" :class="{ 'plan-store-grid--compact': filteredItems.length <= 2 }">
            <article
              v-for="item in filteredItems"
              :key="item.id"
              class="plan-card"
              :class="[
                'plan-card--' + item.accent,
                { 'plan-card--featured': item.is_featured },
              ]"
            >
              <div class="plan-card__accent" aria-hidden="true"></div>

              <div class="plan-card__header">
                <div class="plan-card__identity">
                  <div class="plan-card__badges">
                    <span v-if="item.is_featured" class="plan-badge plan-badge--featured">
                      <Icon name="sparkles" size="xs" aria-hidden="true" />
                      {{ t('planCatalog.featured') }}
                    </span>
                    <span v-if="item.badge" class="plan-badge">{{ item.badge }}</span>
                  </div>
                  <h2 :title="item.name">{{ item.name }}</h2>
                  <p v-if="item.subtitle">{{ item.subtitle }}</p>
                </div>

                <div class="plan-card__price">
                  <div class="plan-card__price-main">
                    <span class="plan-card__currency">{{ currency(item.currency) }}</span>
                    <strong>{{ item.price }}</strong>
                    <span>{{ item.currency }}</span>
                  </div>
                  <div class="plan-card__price-meta">
                    <span class="plan-period">{{ period(item.billing_period) }}</span>
                    <template v-if="item.original_price">
                      <span class="plan-original">{{ currency(item.currency) }}{{ item.original_price }}</span>
                      <span v-if="discountText(item)" class="plan-discount">{{ discountText(item) }}</span>
                    </template>
                  </div>
                </div>
              </div>

              <div v-if="item.description" class="plan-card__description">
                {{ item.description }}
              </div>

              <div class="plan-card__facts">
                <div v-if="item.group_name" class="plan-fact">
                  <span>{{ t('planCatalog.group') }}</span>
                  <strong :title="item.group_name">{{ item.group_name }}</strong>
                </div>
                <div v-if="item.provider" class="plan-fact">
                  <span>{{ t('planCatalog.provider') }}</span>
                  <strong :title="item.provider">{{ item.provider }}</strong>
                </div>
                <div class="plan-fact">
                  <span>{{ t('planCatalog.rate') }}</span>
                  <strong>×{{ item.rate_multiplier || '1' }}</strong>
                </div>
                <div v-if="quotaPrimary(item)" class="plan-fact">
                  <span>{{ quotaPrimary(item)?.label }}</span>
                  <strong>{{ quotaPrimary(item)?.value }}</strong>
                </div>
                <div v-if="quotaSecondary(item)" class="plan-fact">
                  <span>{{ quotaSecondary(item)?.label }}</span>
                  <strong>{{ quotaSecondary(item)?.value }}</strong>
                </div>
                <div
                  v-if="item.daily_limit_usd == null && item.weekly_limit_usd == null && item.monthly_limit_usd == null"
                  class="plan-fact"
                >
                  <span>{{ t('planCatalog.quota') }}</span>
                  <strong>{{ t('planCatalog.unlimited') }}</strong>
                </div>
              </div>

              <ul class="plan-card__benefits">
                <li v-for="benefit in item.benefits" :key="benefit">
                  <span class="plan-card__benefit-icon"><Icon name="checkCircle" size="sm" aria-hidden="true" /></span>
                  <span>{{ benefit }}</span>
                </li>
                <li v-if="!item.benefits.length" class="plan-card__benefits-empty">
                  <span class="plan-card__benefit-icon"><Icon name="checkCircle" size="sm" aria-hidden="true" /></span>
                  <span>{{ t('planCatalog.defaultBenefit') }}</span>
                </li>
              </ul>

              <a
                :href="item.payment_url"
                target="_blank"
                rel="noopener noreferrer"
                class="plan-card__cta"
              >
                <Icon name="externalLink" size="sm" aria-hidden="true" />
                {{ t('planCatalog.cta') }}
              </a>
            </article>
          </div>

          <section class="plan-store-benefits" aria-labelledby="plan-store-benefits-title">
            <h2 id="plan-store-benefits-title" class="sr-only">{{ t('planCatalog.storeBenefitsTitle') }}</h2>
            <article>
              <span class="plan-store-benefit__icon"><Icon name="document" size="md" aria-hidden="true" /></span>
              <span><strong>{{ t('planCatalog.storeBenefitTransparent') }}</strong><small>{{ t('planCatalog.storeBenefitTransparentDesc') }}</small></span>
            </article>
            <article>
              <span class="plan-store-benefit__icon"><Icon name="refresh" size="md" aria-hidden="true" /></span>
              <span><strong>{{ t('planCatalog.storeBenefitFlexible') }}</strong><small>{{ t('planCatalog.storeBenefitFlexibleDesc') }}</small></span>
            </article>
            <article>
              <span class="plan-store-benefit__icon"><Icon name="shield" size="md" aria-hidden="true" /></span>
              <span><strong>{{ t('planCatalog.storeBenefitQuota') }}</strong><small>{{ t('planCatalog.storeBenefitQuotaDesc') }}</small></span>
            </article>
            <article>
              <span class="plan-store-benefit__icon"><Icon name="link" size="md" aria-hidden="true" /></span>
              <span><strong>{{ t('planCatalog.storeBenefitPayment') }}</strong><small>{{ t('planCatalog.storeBenefitPaymentDesc') }}</small></span>
            </article>
          </section>

          <section class="plan-store-footer">
            <span class="plan-store-footer__icon"><Icon name="lightbulb" size="md" aria-hidden="true" /></span>
            <div>
              <strong>{{ t('planCatalog.storeFooterTitle') }}</strong>
              <p>{{ t('planCatalog.storeFooterDescription') }}</p>
            </div>
          </section>
        </template>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { planCatalogAPI } from '@/api/planCatalog'
import { currencySymbol } from '@/components/payment/currency'
import type { PlanCatalogCurrency, PlanCatalogItem, PlanCatalogPeriod } from '@/types/planCatalog'

type CatalogFilter = 'all' | 'featured' | PlanCatalogPeriod
type QuotaDisplay = { label: string; value: string }

const { t } = useI18n()
const items = ref<PlanCatalogItem[]>([])
const loading = ref(true)
const error = ref('')
const activeFilter = ref<CatalogFilter>('all')

const currency = (value: PlanCatalogCurrency) => currencySymbol(value)
const period = (value: PlanCatalogPeriod) => t('planCatalog.period.' + value)

const periodOrder: readonly PlanCatalogPeriod[] = ['monthly', 'quarterly', 'yearly', 'one_time', 'custom']

const availableFilters = computed<CatalogFilter[]>(() => {
  const filters: CatalogFilter[] = ['all']
  if (items.value.some((item) => item.is_featured)) filters.push('featured')
  for (const value of periodOrder) {
    if (items.value.some((item) => item.billing_period === value)) filters.push(value)
  }
  return filters
})

const filteredItems = computed(() => {
  if (activeFilter.value === 'all') return items.value
  if (activeFilter.value === 'featured') return items.value.filter((item) => item.is_featured)
  return items.value.filter((item) => item.billing_period === activeFilter.value)
})

const heroProviders = computed(() => {
  const names = Array.from(new Set(items.value.map((item) => item.provider.trim()).filter(Boolean))).slice(0, 4)
  return names.length ? names : [t('planCatalog.genericProvider')]
})

const currencySummary = computed(() => {
  const currencies = Array.from(new Set(items.value.map((item) => item.currency)))
  return currencies.length === 1 ? currencies[0] : t('planCatalog.multiCurrency')
})

function filterLabel(filter: CatalogFilter): string {
  if (filter === 'all') return t('planCatalog.filters.all')
  if (filter === 'featured') return t('planCatalog.filters.featured')
  return t('planCatalog.filters.' + filter)
}

function filterCount(filter: CatalogFilter): number {
  if (filter === 'all') return items.value.length
  if (filter === 'featured') return items.value.filter((item) => item.is_featured).length
  return items.value.filter((item) => item.billing_period === filter).length
}

function discountText(item: PlanCatalogItem): string {
  const price = Number(item.price)
  const original = Number(item.original_price)
  if (!Number.isFinite(price) || !Number.isFinite(original) || original <= 0 || price >= original) return ''
  return '-' + Math.round((1 - price / original) * 100) + '%'
}

function quotaEntries(item: PlanCatalogItem): QuotaDisplay[] {
  const entries: QuotaDisplay[] = []
  if (item.daily_limit_usd != null) entries.push({ label: t('planCatalog.daily'), value: '$' + item.daily_limit_usd })
  if (item.weekly_limit_usd != null) entries.push({ label: t('planCatalog.weekly'), value: '$' + item.weekly_limit_usd })
  if (item.monthly_limit_usd != null) entries.push({ label: t('planCatalog.monthly'), value: '$' + item.monthly_limit_usd })
  return entries
}

function quotaPrimary(item: PlanCatalogItem): QuotaDisplay | undefined {
  return quotaEntries(item)[0]
}

function quotaSecondary(item: PlanCatalogItem): QuotaDisplay | undefined {
  return quotaEntries(item)[1]
}

async function loadPlans(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    items.value = (await planCatalogAPI.list()).data ?? []
    if (!availableFilters.value.includes(activeFilter.value)) activeFilter.value = 'all'
  } catch {
    error.value = t('planCatalog.loadError')
  } finally {
    loading.value = false
  }
}

onMounted(loadPlans)
</script>

<style scoped>
.plan-store-page { min-width: 0; color: var(--color-text-primary); }
.plan-store-shell { display: grid; width: 100%; min-width: 0; max-width: none; margin-inline: auto; gap: 20px; }
.plan-store-hero { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(300px, .7fr); overflow: hidden; border: 1px solid var(--color-border); border-radius: 18px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.plan-store-hero__copy { min-width: 0; padding: 28px; }
.plan-store-eyebrow { margin: 0; color: var(--color-primary); font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; font-weight: 600; line-height: 1.5; letter-spacing: .04em; }
.plan-store-title { max-width: 42rem; margin: 12px 0 0; font-size: clamp(24px, 2.1vw, 30px); font-weight: 650; line-height: 1.4; letter-spacing: -.025em; overflow-wrap: anywhere; text-wrap: balance; }
.plan-store-title > span { color: var(--color-primary); }
.plan-store-description { max-width: 40rem; margin: 12px 0 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.75; overflow-wrap: anywhere; }
.plan-store-highlights { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px 20px; margin-top: 24px; }
.plan-store-highlight { display: flex; min-width: 0; gap: 10px; align-items: flex-start; }
.plan-store-highlight__icon { display: grid; width: 34px; height: 34px; flex: 0 0 34px; place-items: center; border: 1px solid var(--color-primary-border); border-radius: 10px; color: var(--color-primary); background: var(--color-primary-soft); }
.plan-store-highlight__icon--accent { color: var(--color-accent); background: var(--color-accent-soft); border-color: var(--color-border); }
.plan-store-highlight > span:last-child { display: grid; min-width: 0; gap: 4px; }
.plan-store-highlight strong { font-size: 13px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.plan-store-highlight small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.55; overflow-wrap: anywhere; }
.plan-store-hero__visual { position: relative; display: grid; min-width: 0; min-height: 290px; place-items: center; overflow: hidden; border-left: 1px solid var(--color-border-subtle); background: var(--color-surface-soft); }
.plan-store-visual-orbit { position: absolute; width: 230px; height: 230px; border: 1px solid var(--color-primary-border); border-radius: 50%; opacity: .5; pointer-events: none; }
.plan-store-visual-orbit--two { width: 310px; height: 310px; border-style: dashed; opacity: .3; }
.plan-store-stack { position: relative; width: 132px; height: 132px; margin-top: -30px; }
.plan-store-stack__layer { position: absolute; inset: 0; border: 1px solid var(--color-border-strong); border-radius: 24px; background: var(--color-surface); box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-sm); }
.plan-store-stack__layer--back { transform: translate(-12px, 12px) rotate(-12deg); opacity: .65; }
.plan-store-stack__layer--mid { transform: translate(10px, -7px) rotate(8deg); opacity: .75; }
.plan-store-stack__layer--front { display: grid; place-items: center; border-color: var(--color-primary-border); color: var(--color-primary); background: var(--color-surface-raised); }
.plan-store-stack__mark { font-family: var(--font-mono, ui-monospace, monospace); font-size: 40px; font-weight: 650; letter-spacing: -.05em; }
.plan-store-provider { position: absolute; display: inline-flex; max-width: 40%; align-items: center; gap: 6px; padding: 7px 10px; border: 1px solid var(--color-border); border-radius: 9px; color: var(--color-text-secondary); background: var(--color-surface); box-shadow: var(--shadow-xs); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.plan-store-provider--1 { top: 20px; left: 16px; }
.plan-store-provider--2 { top: 48px; right: 16px; }
.plan-store-provider--3 { bottom: 92px; left: 18px; }
.plan-store-provider--4 { bottom: 76px; right: 16px; }
.plan-store-provider__dot { width: 5px; height: 5px; flex-shrink: 0; border-radius: 50%; background: var(--color-primary); }
.plan-store-visual-caption { position: absolute; right: 16px; bottom: 20px; left: 16px; display: grid; gap: 3px; text-align: center; }
.plan-store-visual-caption strong { font-size: 13px; font-weight: 600; }
.plan-store-visual-caption > span { color: var(--color-text-muted); font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; line-height: 1.5; letter-spacing: .03em; }
.plan-store-toolbar { position: relative; display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px 20px; padding: 14px 16px; border: 1px solid var(--glass-border); border-radius: 16px; background: var(--color-surface); box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs); }
.plan-store-filters { display: flex; min-width: 0; flex-wrap: wrap; gap: 6px; }
.plan-store-filter { display: inline-flex; min-height: 36px; min-width: 0; align-items: center; justify-content: center; gap: 8px; padding: 7px 12px; border: 1px solid transparent; border-radius: 10px; color: var(--color-text-secondary); font-size: 13px; font-weight: 550; line-height: 1.5; overflow-wrap: anywhere; transition: color var(--motion-fast) ease, background-color var(--motion-fast) ease, border-color var(--motion-fast) ease; }
.plan-store-filter > span { padding: 1px 5px; border-radius: 5px; font-size: 12px; font-variant-numeric: tabular-nums; }
.plan-store-filter:hover { color: var(--color-text-primary); background: var(--color-surface-soft); }
.plan-store-filter.is-active { color: var(--color-on-action); background: var(--color-action); border-color: var(--color-action); box-shadow: inset 0 1px 0 var(--glass-highlight); }
.plan-store-filter.is-active > span { opacity: .8; }
.plan-store-summary { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 8px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.plan-store-summary__icon { display: inline-flex; color: var(--color-primary); }
.plan-store-summary__divider { width: 1px; height: 12px; background: var(--color-border-strong); }
.plan-store-grid { display: grid; min-width: 0; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 20px; align-items: stretch; }
.plan-store-grid--compact { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.plan-card { --plan-accent: var(--color-primary); position: relative; display: flex; min-width: 0; flex-direction: column; overflow: hidden; padding: 22px; border: 1px solid var(--color-border); border-radius: 18px; background: var(--color-surface); box-shadow: var(--shadow-xs); transition: border-color var(--motion-fast) ease, box-shadow var(--motion-fast) ease, transform var(--motion-fast) ease; }
.plan-card--featured { border-color: var(--color-primary-border); box-shadow: inset 0 0 0 1px var(--color-primary-border), var(--shadow-xs); }
.plan-card__accent { position: absolute; top: 0; right: 22px; left: 22px; height: 2px; border-radius: 0 0 2px 2px; background: var(--plan-accent); opacity: .7; }
.plan-card__header { display: grid; min-width: 0; gap: 20px; }
.plan-card__identity { min-width: 0; }
.plan-card__badges { display: flex; min-height: 24px; flex-wrap: wrap; gap: 6px; margin-bottom: 10px; }
.plan-badge { display: inline-flex; max-width: 100%; align-items: center; gap: 4px; padding: 3px 7px; border: 1px solid var(--color-border); border-radius: 6px; color: var(--color-text-secondary); background: var(--color-surface-soft); font-size: 12px; line-height: 1.4; overflow-wrap: anywhere; }
.plan-badge--featured { color: var(--color-primary); border-color: var(--color-primary-border); background: var(--color-primary-soft); }
.plan-card__identity h2 { margin: 0; font-size: 18px; font-weight: 650; line-height: 1.5; overflow-wrap: anywhere; }
.plan-card__identity p { margin: 6px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.plan-card__price { min-width: 0; font-variant-numeric: tabular-nums; }
.plan-card__price-main { display: flex; min-width: 0; flex-wrap: wrap; align-items: baseline; gap: 5px; }
.plan-card__price-main strong { color: var(--color-text-primary); font-size: 32px; font-weight: 650; line-height: 1.25; letter-spacing: -.035em; overflow-wrap: anywhere; }
.plan-card__price-main > span { color: var(--color-text-secondary); font-size: 12px; }
.plan-card__price-main > .plan-card__currency { font-size: 16px; }
.plan-card__price-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 7px; margin-top: 6px; font-size: 12px; line-height: 1.5; }
.plan-period { color: var(--color-text-secondary); }
.plan-original { color: var(--color-text-muted); text-decoration: line-through; }
.plan-discount { padding: 2px 6px; border-radius: 5px; color: var(--color-success); background: var(--color-success-soft, var(--color-primary-soft)); font-size: 12px; font-weight: 600; }
.plan-card__description { margin-top: 16px; color: var(--color-text-secondary); font-size: 13px; line-height: 1.7; overflow-wrap: anywhere; }
.plan-card__facts { display: grid; min-width: 0; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 16px; margin-top: 20px; padding: 16px 0; border-block: 1px solid var(--color-border-subtle); }
.plan-fact { display: grid; min-width: 0; align-content: start; gap: 5px; }
.plan-fact > span { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.plan-fact > strong { min-width: 0; color: var(--color-text-primary); font-size: 13px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.plan-card__benefits { display: grid; min-width: 0; align-content: start; gap: 10px; margin: 18px 0 24px; padding: 0; list-style: none; }
.plan-card__benefits li { display: flex; min-width: 0; align-items: flex-start; gap: 8px; font-size: 13px; line-height: 1.6; color: var(--color-text-secondary); overflow-wrap: anywhere; }
.plan-card__benefit-icon { flex: 0 0 auto; margin-top: 3px; color: var(--color-primary); }
.plan-card__benefits li > span:last-child { min-width: 0; }
.plan-card__cta, .plan-store-state__button { display: inline-flex; min-width: 0; min-height: 40px; align-items: center; justify-content: center; gap: 8px; padding: 10px 16px; border: 1px solid var(--color-action); border-radius: 11px; color: var(--color-on-action); background: var(--color-action); box-shadow: inset 0 1px 0 var(--glass-highlight); font-size: 14px; font-weight: 600; line-height: 1.5; text-align: center; overflow-wrap: anywhere; transition: background-color var(--motion-fast) ease, transform var(--motion-fast) ease; }
.plan-card__cta { width: 100%; margin-top: auto; }
.plan-card__cta:hover, .plan-store-state__button:hover { background: var(--color-action-hover); }
.plan-store-benefits { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 20px; padding: 20px 0; border-block: 1px solid var(--color-border-subtle); }
.plan-store-benefits article { display: flex; min-width: 0; align-items: flex-start; gap: 10px; }
.plan-store-benefit__icon { display: inline-flex; flex: 0 0 auto; color: var(--color-primary); }
.plan-store-benefits article > span:last-child { display: grid; min-width: 0; gap: 5px; }
.plan-store-benefits strong { font-size: 13px; font-weight: 600; line-height: 1.5; }
.plan-store-benefits small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; }
.plan-store-footer { display: flex; min-width: 0; align-items: flex-start; gap: 12px; padding: 16px 18px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface-soft); }
.plan-store-footer__icon { display: inline-flex; flex: 0 0 auto; color: var(--color-primary); }
.plan-store-footer > div { min-width: 0; }
.plan-store-footer strong { font-size: 13px; font-weight: 600; line-height: 1.5; }
.plan-store-footer p { max-width: 44rem; margin: 5px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.plan-store-state { display: grid; min-height: 300px; justify-items: center; align-content: center; gap: 14px; padding: 32px 20px; border: 1px solid var(--color-border); border-radius: 18px; text-align: center; background: var(--color-surface); }
.plan-store-state__icon { display: grid; width: 48px; height: 48px; place-items: center; border-radius: 14px; color: var(--color-primary); background: var(--color-primary-soft); }
.plan-store-state__icon--error { color: var(--color-danger); background: var(--color-danger-soft, var(--color-surface-soft)); }
.plan-store-state > strong { font-size: 18px; line-height: 1.5; }
.plan-store-state > p { max-width: 40rem; margin: 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.6; overflow-wrap: anywhere; }
.plan-store-toolbar--loading { justify-content: flex-start; }
.plan-store-skeleton-chip, .plan-card-skeleton { display: block; border-radius: 7px; background: var(--color-surface-soft); animation: plan-store-pulse 1.8s ease-in-out infinite; }
.plan-store-skeleton-chip { width: 85px; height: 36px; }
.plan-card--skeleton { min-height: 440px; gap: 20px; }
.plan-card-skeleton--short { width: 32%; height: 24px; }
.plan-card-skeleton--title { width: 65%; height: 26px; }
.plan-card-skeleton--price { width: 50%; height: 42px; }
.plan-card-skeleton--block { height: 140px; }
.plan-card-skeleton--button { height: 40px; margin-top: auto; }
.plan-store-page :is(button, a):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
@keyframes plan-store-pulse { 50% { opacity: .45; } }
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) { .plan-store-toolbar { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(14px); backdrop-filter: blur(14px); } }
@media (hover: hover) and (pointer: fine) { .plan-card:hover { transform: translateY(-2px); border-color: var(--color-border-strong); box-shadow: var(--shadow-sm); } .plan-card--featured:hover { border-color: var(--color-primary-border); } }
@media (max-width: 1200px) { .plan-store-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } .plan-store-hero { grid-template-columns: minmax(0, 1.2fr) minmax(270px, .7fr); } .plan-store-hero__copy { padding: 24px; } .plan-store-benefits { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 760px) { .plan-store-hero { grid-template-columns: minmax(0, 1fr); } .plan-store-hero__visual { min-height: 250px; border-top: 1px solid var(--color-border-subtle); border-left: 0; } .plan-store-provider--1 { left: 12%; } .plan-store-provider--2 { right: 12%; } .plan-store-provider--3 { left: 10%; } .plan-store-provider--4 { right: 10%; } .plan-store-grid, .plan-store-grid--compact { grid-template-columns: minmax(0, 1fr); } .plan-store-summary { width: 100%; } }
@media (max-width: 480px) { .plan-store-shell { gap: 16px; } .plan-store-hero__copy, .plan-card { padding: 20px; } .plan-store-highlights { gap: 16px 12px; } .plan-store-toolbar { padding: 12px; } .plan-store-filter { padding-inline: 9px; } .plan-store-benefits { gap: 20px 16px; } .plan-store-benefits article { flex-direction: column; gap: 8px; } .plan-store-provider--1, .plan-store-provider--3 { left: 12px; } .plan-store-provider--2, .plan-store-provider--4 { right: 12px; } }
@media (pointer: coarse) { .plan-store-filter, .plan-card__cta, .plan-store-state__button { min-height: 44px; } }
@media (prefers-reduced-motion: reduce) { .plan-card, .plan-store-filter, .plan-card__cta, .plan-store-state__button { transition: none; transform: none; } .plan-store-skeleton-chip, .plan-card-skeleton { animation: none; } }
@media (forced-colors: active) { .plan-store-toolbar, .plan-store-hero, .plan-card, .plan-store-state, .plan-store-footer { border: 1px solid CanvasText; } .plan-store-filter.is-active { outline: 2px solid Highlight; outline-offset: -3px; } .plan-card__cta, .plan-store-state__button { border: 1px solid ButtonText; } .plan-store-hero__visual { display: none; } }
</style>
