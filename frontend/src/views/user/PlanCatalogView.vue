<template>
  <AppLayout>
    <main class="plan-store-page" :aria-busy="loading">
      <div class="plan-store-shell">
        <section class="plan-store-hero" aria-labelledby="plan-store-title">
          <div class="plan-store-hero__copy">
            <p class="plan-store-eyebrow"><Icon name="grid" size="sm" aria-hidden="true" /> MODURELAY / PLAN STORE</p>
            <h1 id="plan-store-title" class="plan-store-title">
              {{ t('planCatalog.storeHeroTitleLead') }}
              <span>{{ t('planCatalog.storeHeroTitleAccent') }}</span>
            </h1>
            <p class="plan-store-description">{{ t('planCatalog.storeHeroDescription') }}</p>
          </div>
          <div class="plan-store-overview">
            <div class="plan-store-overview__heading">
              <Icon name="sparkles" size="md" aria-hidden="true" />
              <strong>{{ t('planCatalog.storeOverview') }}</strong>
            </div>
            <dl class="plan-store-overview__values">
              <div><dt>{{ t('planCatalog.availablePlans') }}</dt><dd>{{ loading ? '—' : items.length }}</dd></div>
              <div><dt>{{ t('planCatalog.availableProviders') }}</dt><dd>{{ loading ? '—' : providerCount }}</dd></div>
              <div><dt>{{ t('planCatalog.availablePeriods') }}</dt><dd>{{ loading ? '—' : periodCount }}</dd></div>
            </dl>
          </div>
          <div class="plan-store-highlights">
            <div v-for="highlight in highlights" :key="highlight.title" class="plan-store-highlight">
              <span class="plan-store-highlight__icon"><Icon :name="highlight.icon" size="md" aria-hidden="true" /></span>
              <span><strong>{{ t(highlight.title) }}</strong><small>{{ t(highlight.description) }}</small></span>
            </div>
          </div>
        </section>

        <template v-if="loading">
          <p class="sr-only" role="status">{{ t('common.loading') }}</p>
          <section class="plan-store-toolbar plan-store-toolbar--loading" aria-hidden="true">
            <span v-for="i in 4" :key="i" class="plan-store-skeleton-chip"></span>
          </section>
          <div class="plan-store-grid" aria-hidden="true">
            <article v-for="i in 3" :key="i" class="plan-card plan-card--skeleton">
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
          <h2>{{ t('planCatalog.loadErrorTitle') }}</h2>
          <p>{{ error }}</p>
          <button type="button" class="plan-store-state__button" @click="loadPlans">
            <Icon name="refresh" size="sm" aria-hidden="true" />{{ t('common.retry') }}
          </button>
        </section>

        <section v-else-if="!items.length" class="plan-store-state" role="status">
          <span class="plan-store-state__icon"><Icon name="cube" size="lg" aria-hidden="true" /></span>
          <h2>{{ t('planCatalog.emptyTitle') }}</h2>
          <p>{{ t('planCatalog.empty') }}</p>
        </section>

        <template v-else>
          <section class="plan-store-toolbar">
            <div class="plan-store-filters" role="group" :aria-label="t('planCatalog.filterLabel')">
              <button
                v-for="filter in availableFilters"
                :key="filter"
                type="button"
                class="plan-store-filter"
                :class="{ 'is-active': activeFilter === filter }"
                :aria-pressed="activeFilter === filter"
                aria-controls="plan-store-results"
                @click="activeFilter = filter"
              >
                {{ filterLabel(filter) }}<span>{{ filterCount(filter) }}</span>
              </button>
            </div>
            <div class="plan-store-summary" role="status" aria-live="polite" aria-atomic="true">
              <Icon name="globe" size="sm" aria-hidden="true" />
              <span>{{ currencySummary }}</span>
              <span class="plan-store-summary__divider" aria-hidden="true"></span>
              <span>{{ t('planCatalog.visiblePlans', { count: filteredItems.length }) }}</span>
            </div>
          </section>

          <div id="plan-store-results" class="plan-store-grid" :class="{ 'plan-store-grid--single': filteredItems.length === 1, 'plan-store-grid--pair': filteredItems.length === 2 }">
            <article
              v-for="item in filteredItems"
              :key="item.id"
              class="plan-card"
              :class="['plan-card--' + item.accent, { 'plan-card--featured': item.is_featured }]"
              :aria-labelledby="'plan-name-' + item.id"
            >
              <div class="plan-card__header">
                <div class="plan-card__identity">
                  <div class="plan-card__badges">
                    <span class="plan-card__mark" aria-hidden="true"><Icon name="grid" size="md" /></span>
                    <span v-if="item.is_featured" class="plan-badge plan-badge--featured">
                      <Icon name="sparkles" size="xs" aria-hidden="true" />{{ t('planCatalog.featured') }}
                    </span>
                    <span v-if="item.badge" class="plan-badge">{{ item.badge }}</span>
                  </div>
                  <h2 :id="'plan-name-' + item.id">{{ item.name }}</h2>
                  <p v-if="item.subtitle">{{ item.subtitle }}</p>
                </div>
                <div class="plan-card__price">
                  <span class="plan-card__price-label">{{ t('planCatalog.planPrice') }}</span>
                  <div class="plan-card__price-main">
                    <span class="plan-card__currency">{{ currency(item.currency) }}</span>
                    <strong>{{ formatAmount(item.price) }}</strong>
                    <span>{{ item.currency }}</span>
                    <span class="plan-period">{{ period(item.billing_period) }}</span>
                  </div>
                  <div v-if="item.original_price != null" class="plan-card__price-meta">
                    <span class="plan-original"><span class="sr-only">{{ t('planCatalog.fields.originalPrice') }} </span>{{ currency(item.currency) }}{{ formatAmount(item.original_price) }}</span>
                    <span v-if="discountText(item)" class="plan-discount">
                      <Icon name="sparkles" size="xs" aria-hidden="true" />{{ discountText(item) }}
                    </span>
                  </div>
                </div>
              </div>

              <div class="plan-card__details">
                <p v-if="item.description" class="plan-card__description">{{ item.description }}</p>
                <dl class="plan-card__facts">
                  <div v-if="item.group_name" class="plan-fact">
                    <dt>{{ t('planCatalog.group') }}</dt><dd>{{ item.group_name }}</dd>
                  </div>
                  <div v-if="item.provider" class="plan-fact">
                    <dt>{{ t('planCatalog.provider') }}</dt><dd>{{ providerLabel(item.provider) }}</dd>
                  </div>
                  <div class="plan-fact">
                    <dt>{{ t('planCatalog.rate') }}</dt><dd>×{{ formatAmount(item.rate_multiplier || '1') }}</dd>
                  </div>
                  <div v-for="quota in quotaEntries(item)" :key="quota.label" class="plan-fact">
                    <dt>{{ quota.label }}</dt><dd>{{ quota.value }}</dd>
                  </div>
                  <div v-if="!quotaEntries(item).length" class="plan-fact">
                    <dt>{{ t('planCatalog.quota') }}</dt><dd>{{ t('planCatalog.unlimited') }}</dd>
                  </div>
                </dl>
                <h3 class="plan-card__benefits-title">{{ t('planCatalog.includedBenefits') }}</h3>
                <ul class="plan-card__benefits">
                  <li v-for="(benefit, index) in item.benefits" :key="index">
                    <Icon class="plan-card__benefit-icon" name="checkCircle" size="sm" aria-hidden="true" /><span>{{ benefit }}</span>
                  </li>
                  <li v-if="!item.benefits.length">
                    <Icon class="plan-card__benefit-icon" name="checkCircle" size="sm" aria-hidden="true" /><span>{{ t('planCatalog.defaultBenefit') }}</span>
                  </li>
                </ul>
              </div>

              <a :href="item.payment_url" target="_blank" rel="noopener noreferrer" class="plan-card__cta">
                {{ t('planCatalog.cta') }}<span class="sr-only"> · {{ item.name }}</span>
                <Icon name="externalLink" size="sm" aria-hidden="true" />
              </a>
            </article>
          </div>

          <section class="plan-store-benefits" aria-labelledby="plan-store-benefits-title">
            <h2 id="plan-store-benefits-title" class="sr-only">{{ t('planCatalog.storeBenefitsTitle') }}</h2>
            <article v-for="benefit in storeBenefits" :key="benefit.title">
              <span class="plan-store-benefit__icon"><Icon :name="benefit.icon" size="md" aria-hidden="true" /></span>
              <span><strong>{{ t(benefit.title) }}</strong><small>{{ t(benefit.description) }}</small></span>
            </article>
          </section>
          <section class="plan-store-footer">
            <Icon name="lightbulb" size="md" aria-hidden="true" />
            <div><strong>{{ t('planCatalog.storeFooterTitle') }}</strong><p>{{ t('planCatalog.storeFooterDescription') }}</p></div>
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
import { platformDisplayName } from '@/constants/platformCatalog'
import type { PlanCatalogCurrency, PlanCatalogItem, PlanCatalogPeriod } from '@/types/planCatalog'

type CatalogFilter = 'all' | 'featured' | PlanCatalogPeriod
type QuotaDisplay = { label: string; value: string }
type StoreFeature = { icon: InstanceType<typeof Icon>['$props']['name']; title: string; description: string }

const { t } = useI18n()
const items = ref<PlanCatalogItem[]>([])
const loading = ref(true)
const error = ref('')
const activeFilter = ref<CatalogFilter>('all')

const currency = (value: PlanCatalogCurrency) => currencySymbol(value)
const period = (value: PlanCatalogPeriod) => t('planCatalog.period.' + value)
const periodOrder: readonly PlanCatalogPeriod[] = ['monthly', 'quarterly', 'yearly', 'one_time', 'custom']
const highlights: StoreFeature[] = [
  { icon: 'grid', title: 'planCatalog.highlightPlans', description: 'planCatalog.highlightPlansDesc' },
  { icon: 'clock', title: 'planCatalog.highlightPeriods', description: 'planCatalog.highlightPeriodsDesc' },
  { icon: 'chart', title: 'planCatalog.highlightQuota', description: 'planCatalog.highlightQuotaDesc' },
  { icon: 'externalLink', title: 'planCatalog.highlightPayment', description: 'planCatalog.highlightPaymentDesc' },
]
const storeBenefits: StoreFeature[] = [
  { icon: 'document', title: 'planCatalog.storeBenefitTransparent', description: 'planCatalog.storeBenefitTransparentDesc' },
  { icon: 'refresh', title: 'planCatalog.storeBenefitFlexible', description: 'planCatalog.storeBenefitFlexibleDesc' },
  { icon: 'shield', title: 'planCatalog.storeBenefitQuota', description: 'planCatalog.storeBenefitQuotaDesc' },
  { icon: 'link', title: 'planCatalog.storeBenefitPayment', description: 'planCatalog.storeBenefitPaymentDesc' },
]

const providerCount = computed(() => new Set(items.value.map(item => item.provider.trim()).filter(Boolean)).size)
const periodCount = computed(() => new Set(items.value.map(item => item.billing_period)).size)
const availableFilters = computed<CatalogFilter[]>(() => {
  const filters: CatalogFilter[] = ['all']
  if (items.value.some(item => item.is_featured)) filters.push('featured')
  for (const value of periodOrder) {
    if (items.value.some(item => item.billing_period === value)) filters.push(value)
  }
  return filters
})
const filteredItems = computed(() => {
  if (activeFilter.value === 'all') return items.value
  if (activeFilter.value === 'featured') return items.value.filter(item => item.is_featured)
  return items.value.filter(item => item.billing_period === activeFilter.value)
})
const currencySummary = computed(() => {
  const currencies = Array.from(new Set(items.value.map(item => item.currency)))
  return currencies.length === 1 ? currencies[0] : t('planCatalog.multiCurrency')
})

function filterLabel(filter: CatalogFilter): string {
  return t('planCatalog.filters.' + filter)
}
function filterCount(filter: CatalogFilter): number {
  if (filter === 'all') return items.value.length
  if (filter === 'featured') return items.value.filter(item => item.is_featured).length
  return items.value.filter(item => item.billing_period === filter).length
}

// Preserve configured decimal precision; formatting must never round a non-zero price to zero.
function formatAmount(raw: string): string {
  const value = raw.trim()
  return /^\d+(\.\d+)?$/.test(value) ? value.replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '') : value
}
function providerLabel(value: string): string {
  return platformDisplayName(value)
}
function discountText(item: PlanCatalogItem): string {
  const price = item.price.trim()
  const original = item.original_price?.trim() ?? ''
  if (![price, original].every(value => /^\d+(\.\d+)?$/.test(value))) return ''
  // Keep database decimals exact, including values beyond Number's safe precision.
  const decimals = Math.max(price.split('.')[1]?.length ?? 0, original.split('.')[1]?.length ?? 0)
  const scaled = (value: string) => {
    const [whole, fraction = ''] = value.split('.')
    return BigInt(whole + fraction.padEnd(decimals, '0'))
  }
  const current = scaled(price)
  const previous = scaled(original)
  if (previous === 0n || current >= previous) return ''
  // Truncate percentage hundredths so a non-zero price can never imply 100% off.
  const hundredths = (previous - current) * 10000n / previous
  const percent = hundredths === 0n ? '<0.01' : formatAmount((hundredths / 100n) + '.' + (hundredths % 100n).toString().padStart(2, '0'))
  return t('planCatalog.savePercent', { percent })
}
function quotaEntries(item: PlanCatalogItem): QuotaDisplay[] {
  const fields = [
    ['daily', item.daily_limit_usd],
    ['weekly', item.weekly_limit_usd],
    ['monthly', item.monthly_limit_usd],
  ] as const
  return fields.filter((entry): entry is readonly [typeof entry[0], string] => entry[1] != null && entry[1] !== '')
    .map(([key, value]) => ({ label: t('planCatalog.' + key), value: '$' + formatAmount(value) }))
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
.plan-store-page { min-width: 0; padding-bottom: 20px; }
.plan-store-shell { display: grid; min-width: 0; gap: 24px; }
.plan-store-hero { display: grid; min-width: 0; grid-template-columns: minmax(0, 1fr) minmax(240px, .48fr); gap: 24px 36px; padding: 24px; border: 1px solid var(--color-border); border-radius: 18px; background: var(--color-surface); }
.plan-store-hero__copy { min-width: 0; }
.plan-store-eyebrow { display: flex; align-items: center; gap: 7px; margin: 0 0 10px; color: var(--color-primary); font-size: 12px; font-weight: 600; }
.plan-store-title { margin: 0; font-size: 26px; font-weight: 700; line-height: 1.5; overflow-wrap: anywhere; }
.plan-store-title > span { color: var(--color-primary); }
.plan-store-description { max-width: 42rem; margin: 10px 0 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.8; overflow-wrap: anywhere; }
.plan-store-overview { display: grid; align-content: center; gap: 20px; min-width: 0; padding-left: 28px; border-left: 1px solid var(--color-border-subtle); }
.plan-store-overview__heading { display: flex; align-items: center; gap: 8px; color: var(--color-primary); font-size: 13px; }
.plan-store-overview__values { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; margin: 0; }
.plan-store-overview__values > div { display: flex; min-width: 0; flex-direction: column-reverse; gap: 6px; }
.plan-store-overview dt { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.plan-store-overview dd { margin: 0; font-size: 28px; font-weight: 650; font-variant-numeric: tabular-nums; line-height: 1.1; }
.plan-store-highlights { grid-column: 1 / -1; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 20px; padding-top: 20px; border-top: 1px solid var(--color-border-subtle); }
.plan-store-highlight { display: flex; min-width: 0; gap: 10px; align-items: center; }
.plan-store-highlight__icon { display: grid; width: 36px; height: 36px; flex: 0 0 auto; place-items: center; border-radius: 10px; color: var(--color-primary); background: var(--color-primary-soft); }
.plan-store-highlight > span:last-child { display: grid; min-width: 0; gap: 4px; overflow-wrap: anywhere; }
.plan-store-highlight strong { font-size: 13px; font-weight: 600; line-height: 1.5; }
.plan-store-highlight small { font-size: 12px; color: var(--color-text-secondary); line-height: 1.5; }
.plan-store-toolbar { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 20px; padding: 12px; border: 1px solid var(--glass-border); border-radius: 14px; background: var(--color-surface); }
.plan-store-filters { display: flex; min-width: 0; flex-wrap: wrap; gap: 6px; }
.plan-store-filter { display: inline-flex; min-height: 36px; min-width: 0; align-items: center; justify-content: center; gap: 8px; padding: 7px 12px; border: 1px solid transparent; border-radius: 9px; color: var(--color-text-secondary); font-size: 13px; font-weight: 550; line-height: 1.5; overflow-wrap: anywhere; transition: color var(--motion-fast) ease, background-color var(--motion-fast) ease; }
.plan-store-filter > span { min-width: 18px; padding: 0 4px; border-radius: 5px; background: var(--color-surface-soft); font-size: 12px; font-variant-numeric: tabular-nums; }
.plan-store-filter:hover { color: var(--color-text-primary); background: var(--color-surface-soft); }
.plan-store-filter.is-active { color: var(--color-on-action); background: var(--color-action); }
.plan-store-filter.is-active > span { background: transparent; }
.plan-store-summary { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 8px; padding-inline: 4px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.plan-store-summary > :first-child { color: var(--color-primary); }
.plan-store-summary__divider { width: 1px; height: 12px; background: var(--color-border-strong); }
.plan-store-grid { display: grid; min-width: 0; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 20px; align-items: stretch; }
.plan-card { --plan-accent: var(--color-swatch-emerald); --plan-soft: var(--color-surface-soft); display: grid; position: relative; min-width: 0; grid-template-rows: auto 1fr auto; gap: 20px; padding: 22px; border: 1px solid var(--plan-accent); border-radius: 18px; background: var(--color-surface); box-shadow: var(--shadow-xs); transition: box-shadow var(--motion-fast) ease, transform var(--motion-fast) ease; animation: plan-store-enter 360ms var(--ease-enter, ease-out) backwards; }
.plan-card--indigo { --plan-accent: var(--color-swatch-indigo); }
.plan-card--emerald { --plan-accent: var(--color-swatch-emerald); }
.plan-card--amber { --plan-accent: var(--color-swatch-amber); }
.plan-card--rose { --plan-accent: var(--color-swatch-rose); }
.plan-card--slate { --plan-accent: var(--color-swatch-slate); }
.plan-card__header { display: grid; min-width: 0; align-content: start; gap: 20px; }
.plan-card__identity { min-width: 0; min-height: 108px; }
.plan-card__badges { display: flex; min-height: 36px; flex-wrap: wrap; align-items: center; gap: 6px; margin-bottom: 14px; }
.plan-card__mark { display: grid; width: 36px; height: 36px; flex: 0 0 auto; place-items: center; margin-right: auto; border-radius: 11px; color: var(--color-text-primary); background: var(--plan-soft); }
.plan-badge { display: inline-flex; max-width: 100%; align-items: center; gap: 4px; padding: 4px 8px; border-radius: 6px; color: var(--color-text-primary); background: var(--plan-soft); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.plan-badge--featured { color: var(--mr-promo-ink); background: var(--mr-promo-soft); font-weight: 600; }
.plan-card__identity h2 { margin: 0; font-size: 20px; font-weight: 650; line-height: 1.5; overflow-wrap: anywhere; }
.plan-card__identity p { margin: 6px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.7; overflow-wrap: anywhere; }
.plan-card__price { position: relative; min-width: 0; min-height: 136px; overflow: hidden; padding: 16px; border-radius: 12px; color: var(--color-text-primary); background: var(--plan-soft); font-variant-numeric: tabular-nums; }
.plan-card__price-label { display: block; margin-bottom: 7px; color: var(--color-text-secondary); font-size: 12px; }
.plan-card__price-main { display: flex; min-width: 0; flex-wrap: wrap; align-items: baseline; gap: 5px; }
.plan-card__price-main strong { font-size: 36px; font-weight: 700; line-height: 1.25; letter-spacing: -.035em; overflow-wrap: anywhere; }
.plan-card__price-main > span { color: var(--color-text-secondary); font-size: 12px; }
.plan-card__price-main > .plan-card__currency { color: var(--color-text-primary); font-size: 18px; }
.plan-card__price-main > .plan-period { margin-left: auto; }
.plan-card__price-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 10px; font-size: 12px; line-height: 1.5; }
.plan-original { color: var(--color-text-secondary); text-decoration: line-through; overflow-wrap: anywhere; }
.plan-discount { display: inline-flex; align-items: center; gap: 4px; padding: 3px 8px; border-radius: 6px; color: var(--mr-promo-on-badge); background: var(--mr-promo-badge); font-weight: 650; }
.plan-card__details { min-width: 0; }
.plan-card__description { margin: 0 0 16px; color: var(--color-text-secondary); font-size: 13px; line-height: 1.8; overflow-wrap: anywhere; white-space: pre-line; }
.plan-card__facts { display: grid; min-width: 0; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 16px; margin: 0; padding: 16px 0; border-block: 1px solid var(--color-border-subtle); }
.plan-fact { display: grid; min-width: 0; align-content: start; gap: 5px; }
.plan-fact dt { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.plan-fact dd { min-width: 0; margin: 0; color: var(--color-text-primary); font-size: 13px; font-weight: 600; font-variant-numeric: tabular-nums; line-height: 1.6; overflow-wrap: anywhere; }
.plan-card__benefits-title { margin: 18px 0 12px; font-size: 13px; font-weight: 600; }
.plan-card__benefits { display: grid; min-width: 0; align-content: start; gap: 10px; margin: 0; padding: 0; list-style: none; }
.plan-card__benefits li { display: flex; min-width: 0; align-items: flex-start; gap: 8px; font-size: 13px; line-height: 1.7; color: var(--color-text-secondary); }
.plan-card__benefit-icon { flex: 0 0 auto; margin-top: 3px; color: var(--plan-accent); }
.plan-card__benefits li > span { min-width: 0; overflow-wrap: anywhere; white-space: pre-line; }
.plan-card__cta, .plan-store-state__button { display: inline-flex; min-width: 0; min-height: 42px; align-items: center; justify-content: center; gap: 8px; padding: 10px 16px; border: 1px solid transparent; border-radius: 10px; color: var(--color-on-action); background: var(--color-action); font-size: 14px; font-weight: 600; line-height: 1.5; text-align: center; overflow-wrap: anywhere; transition: background-color var(--motion-fast) ease; }
.plan-card__cta:hover, .plan-store-state__button:hover { background: var(--color-action-hover); }
.plan-store-grid--single { grid-template-columns: minmax(0, 1fr); }
.plan-store-grid--single .plan-card { grid-template-columns: minmax(0, .85fr) minmax(0, 1.15fr); grid-template-rows: 1fr auto; gap: 20px 32px; }
.plan-store-grid--single .plan-card__details { grid-column: 2; grid-row: 1 / 3; padding-left: 32px; border-left: 1px solid var(--color-border-subtle); }
.plan-store-grid--single .plan-card__facts { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.plan-store-grid--single .plan-card__cta { grid-column: 1; }
.plan-store-benefits { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 20px; padding: 20px 0; border-block: 1px solid var(--color-border-subtle); }
.plan-store-benefits article { display: flex; min-width: 0; align-items: flex-start; gap: 10px; }
.plan-store-benefit__icon { display: inline-flex; flex: 0 0 auto; color: var(--color-primary); }
.plan-store-benefits article > span:last-child { display: grid; min-width: 0; gap: 5px; }
.plan-store-benefits strong { font-size: 13px; font-weight: 600; line-height: 1.5; }
.plan-store-benefits small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; }
.plan-store-footer { display: flex; min-width: 0; align-items: flex-start; gap: 12px; padding: 16px 18px; border-radius: 12px; background: var(--color-surface-soft); }
.plan-store-footer > :first-child { flex: 0 0 auto; color: var(--color-primary); }
.plan-store-footer > div { min-width: 0; }
.plan-store-footer strong { font-size: 13px; font-weight: 600; line-height: 1.5; }
.plan-store-footer p { max-width: 44rem; margin: 5px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.7; overflow-wrap: anywhere; }
.plan-store-state { display: grid; min-height: 230px; justify-items: center; align-content: center; gap: 12px; padding: 28px 20px; border: 1px solid var(--color-border); border-radius: 18px; text-align: center; background: var(--color-surface); }
.plan-store-state__icon { display: grid; width: 48px; height: 48px; place-items: center; border-radius: 14px; color: var(--color-primary); background: var(--color-primary-soft); }
.plan-store-state__icon--error { color: var(--color-danger); background: var(--color-danger-soft); }
.plan-store-state h2 { margin: 0; font-size: 18px; line-height: 1.5; }
.plan-store-state > p { max-width: 40rem; margin: 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.7; overflow-wrap: anywhere; }
.plan-store-toolbar--loading { justify-content: flex-start; }
.plan-store-skeleton-chip, .plan-card-skeleton { display: block; border-radius: 7px; background: var(--color-surface-soft); animation: plan-store-pulse 1.8s ease-in-out infinite; }
.plan-store-skeleton-chip { width: 85px; height: 36px; }
.plan-card--skeleton { border-color: var(--color-border); min-height: 430px; grid-template-rows: none; }
.plan-card-skeleton--short { width: 32%; height: 24px; }
.plan-card-skeleton--title { width: 65%; height: 26px; }
.plan-card-skeleton--price { width: 70%; height: 72px; }
.plan-card-skeleton--block { height: 120px; }
.plan-card-skeleton--button { height: 42px; align-self: end; }
.plan-store-page :is(button, a):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
@keyframes plan-store-pulse { 50% { opacity: .45; } }
@keyframes plan-store-enter { from { opacity: 0; transform: translateY(8px); } to { opacity: 1; transform: translateY(0); } }
@supports (color: color-mix(in srgb, red, blue)) {
  .plan-card { --plan-soft: color-mix(in srgb, var(--plan-accent) 10%, var(--color-surface)); border-color: color-mix(in srgb, var(--plan-accent) 42%, var(--color-border)); }
  .plan-card--featured { border-color: var(--plan-accent); }
  .plan-card__mark { background: color-mix(in srgb, var(--plan-accent) 22%, var(--color-surface)); }
  .plan-card__price { background: linear-gradient(120deg, var(--plan-soft), var(--color-surface-soft)); }
}
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .plan-store-toolbar { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(14px); backdrop-filter: blur(14px); }
}
@media (hover: hover) and (pointer: fine) { .plan-card:hover { transform: translateY(-2px); box-shadow: var(--shadow-sm); } }
@media (min-width: 1101px) { .plan-store-grid--pair { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 1100px) {
  .plan-store-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .plan-store-grid--single { grid-template-columns: minmax(0, 1fr); }
  .plan-store-hero { gap: 20px; grid-template-columns: minmax(0, 1fr) minmax(210px, .55fr); }
  .plan-store-highlights, .plan-store-benefits { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .plan-store-overview { padding-left: 20px; }
  .plan-store-grid--single .plan-card__facts { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 760px) {
  .plan-store-hero { grid-template-columns: minmax(0, 1fr); }
  .plan-store-overview { border-left: 0; border-top: 1px solid var(--color-border-subtle); padding: 20px 0 0; gap: 14px; }
  .plan-store-overview__values { max-width: 32rem; }
  .plan-store-grid, .plan-store-grid--single { grid-template-columns: minmax(0, 1fr); }
  .plan-store-grid--single .plan-card { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto 1fr auto; gap: 20px; }
  .plan-store-grid--single .plan-card__details { grid-column: auto; grid-row: auto; padding-left: 0; border-left: 0; }
  .plan-store-grid--single .plan-card__cta { grid-column: auto; }
}
@media (max-width: 480px) {
  .plan-store-shell { gap: 16px; }
  .plan-store-hero, .plan-card { padding: 18px; }
  .plan-store-title { font-size: 24px; }
  .plan-store-highlights { gap: 16px 12px; }
  .plan-store-highlight { align-items: flex-start; gap: 8px; }
  .plan-store-highlight__icon { width: 28px; height: 28px; border-radius: 8px; }
  .plan-store-toolbar { padding: 10px; }
  .plan-store-filter { padding-inline: 9px; }
  .plan-card__price { padding: 14px; }
  .plan-card__price-main strong { font-size: 32px; }
  .plan-store-benefits { gap: 20px 16px; }
  .plan-store-benefits article { flex-direction: column; gap: 8px; }
}
@media (pointer: coarse) { .plan-store-filter, .plan-card__cta, .plan-store-state__button { min-height: 44px; } }
@media (prefers-reduced-motion: reduce) {
  .plan-card, .plan-store-filter, .plan-card__cta, .plan-store-state__button { transition: none; animation: none; transform: none; }
  .plan-store-skeleton-chip, .plan-card-skeleton { animation: none; }
}
@media (forced-colors: active) {
  .plan-store-toolbar, .plan-store-hero, .plan-card, .plan-store-state, .plan-store-footer { border: 1px solid CanvasText; }
  .plan-store-filter.is-active { outline: 2px solid Highlight; outline-offset: -3px; }
  .plan-card__cta, .plan-store-state__button { border-color: ButtonText; }
  .plan-discount, .plan-badge { border: 1px solid CanvasText; }
}
</style>
