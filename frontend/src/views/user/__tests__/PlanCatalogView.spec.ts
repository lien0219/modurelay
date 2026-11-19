import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import en from '@/i18n/locales/en/common'
import zh from '@/i18n/locales/zh/common'
import PlanCatalogView from '../PlanCatalogView.vue'
import type { PlanCatalogAccent, PlanCatalogItem } from '@/types/planCatalog'

const api = vi.hoisted(() => ({ list: vi.fn() }))
const testLocale = vi.hoisted(() => ({ value: 'en' as 'en' | 'zh' }))

function translate(key: string, params?: Record<string, unknown>): string {
  const messages = testLocale.value === 'zh' ? zh : en
  const message = key.split('.').reduce<unknown>((value, part) => (
    value && typeof value === 'object' ? (value as Record<string, unknown>)[part] : undefined
  ), messages)
  return Object.entries(params || {}).reduce((value, [name, replacement]) => (
    value.replaceAll('{' + name + '}', String(replacement))
  ), typeof message === 'string' ? message : key)
}

vi.mock('@/api/planCatalog', () => ({ planCatalogAPI: { list: api.list } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: translate, locale: testLocale }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { template: '<div><slot /></div>' },
}))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span />' } }))

enableAutoUnmount(afterEach)
afterEach(() => vi.restoreAllMocks())

function plan(overrides: Partial<PlanCatalogItem> = {}): PlanCatalogItem {
  return {
    id: 1,
    name: 'Developer plan',
    subtitle: 'A configured plan subtitle',
    description: 'Full configured description with resource details',
    price: '75.0000',
    original_price: '100.0000',
    currency: 'USD',
    billing_period: 'monthly',
    badge: 'Team choice',
    accent: 'indigo',
    group_name: 'Developer access',
    provider: 'openai',
    rate_multiplier: '0.4000',
    daily_limit_usd: '10.0000',
    weekly_limit_usd: '40.0000',
    monthly_limit_usd: '90.0000',
    benefits: ['Configured benefit one', 'Configured benefit two', 'Configured benefit three'],
    payment_url: 'https://payments.example.invalid/package?id=1&currency=USD',
    is_published: true,
    is_featured: true,
    sort_order: 0,
    created_at: '2026-11-18T00:00:00Z',
    updated_at: '2026-11-18T00:00:00Z',
    ...overrides,
  }
}

beforeEach(() => {
  testLocale.value = 'en'
  api.list.mockReset().mockResolvedValue({ data: [plan()] })
})

async function mountView(locale: 'en' | 'zh' = 'en') {
  testLocale.value = locale
  const wrapper = mount(PlanCatalogView, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

type Wrapper = Awaited<ReturnType<typeof mountView>>
function filter(wrapper: Wrapper, label: string) {
  const control = wrapper.findAll('.plan-store-filter').find(button => button.text().startsWith(label))
  expect(control, 'Missing plan filter: ' + label).toBeDefined()
  return control!
}

function fact(wrapper: Wrapper, label: string) {
  const row = wrapper.get('.plan-card').findAll('.plan-fact').find(item => item.text().includes(label))
  expect(row, 'Missing configured fact: ' + label).toBeDefined()
  return row!
}

describe('plan catalog store', () => {
  it.each(['en', 'zh'] as const)('preserves configured identity, resource details and all benefits in %s', async (locale) => {
    const wrapper = await mountView(locale)
    const card = wrapper.get('.plan-card')
    for (const content of [plan().name, plan().subtitle, plan().description, plan().badge, plan().group_name, ...plan().benefits]) {
      expect(card.text()).toContain(content)
    }
    expect(card.classes()).toContain('plan-card--featured')
    expect(card.text()).toContain(translate('planCatalog.featured'))
    expect(fact(wrapper, translate('planCatalog.rate')).text()).toMatch(/0\.4(?:0+)?/)
    expect(api.list).toHaveBeenCalledTimes(1)
  })

  it('shows every configured daily, weekly and monthly quota together', async () => {
    const wrapper = await mountView()
    for (const [key, value] of [['daily', 10], ['weekly', 40], ['monthly', 90]] as const) {
      expect(fact(wrapper, translate('planCatalog.' + key)).text()).toContain('$' + value)
    }
  })

  it('keeps zero rate and zero quota explicit instead of replacing them with a default or unlimited', async () => {
    api.list.mockResolvedValue({ data: [plan({ rate_multiplier: '0', daily_limit_usd: '0', weekly_limit_usd: null, monthly_limit_usd: null })] })
    const wrapper = await mountView()
    expect(fact(wrapper, translate('planCatalog.rate')).text()).toMatch(/×\s*0(?:\D|$)/)
    expect(fact(wrapper, translate('planCatalog.daily')).text()).toContain('$0')
    expect(wrapper.get('.plan-card').text()).not.toContain(translate('planCatalog.unlimited'))
  })

  it('displays unlimited only when no quota is configured', async () => {
    api.list.mockResolvedValue({ data: [plan({ daily_limit_usd: null, weekly_limit_usd: null, monthly_limit_usd: null })] })
    const wrapper = await mountView()
    expect(fact(wrapper, translate('planCatalog.quota')).text()).toContain(translate('planCatalog.unlimited'))
  })

  it.each(['indigo', 'emerald', 'amber', 'rose', 'slate'] as const)('passes the saved %s accent to the visible card', async (accent: PlanCatalogAccent) => {
    api.list.mockResolvedValue({ data: [plan({ accent })] })
    const wrapper = await mountView()
    expect(wrapper.get('.plan-card').classes()).toContain('plan-card--' + accent)
  })

  it.each([
    ['1110.0000', '1110'],
    ['0.0125', '0.0125'],
    ['12.3400', '12.34'],
    ['0.0000', '0'],
    ['1.0001', '1.0001'],
    ['900719925474099.1234', '900719925474099.1234'],
  ])('formats price %s without discarding meaningful precision', async (price, expected) => {
    api.list.mockResolvedValue({ data: [plan({ price })] })
    const wrapper = await mountView()
    expect(wrapper.get('.plan-card__price-main strong').text().replaceAll(',', '')).toBe(expected)
  })

  it('keeps the configured purchase currency and independent USD resource quota', async () => {
    api.list.mockResolvedValue({ data: [plan({ currency: 'EUR' })] })
    const wrapper = await mountView()
    expect(wrapper.get('.plan-card__price-main').text()).toContain('€')
    expect(wrapper.get('.plan-card__price-main').text()).toContain('EUR')
    expect(fact(wrapper, translate('planCatalog.daily')).text()).toContain('$10')
  })

  it.each([
    ['75', '100', '25'],
    ['1110', '1300', '14.61'],
    ['0', '100', '100'],
  ])('calculates the configured %s / %s discount without rounding savings up', async (price, original, percent) => {
    api.list.mockResolvedValue({ data: [plan({ price, original_price: original })] })
    const wrapper = await mountView()
    expect(wrapper.get('.plan-discount').text()).toContain(translate('planCatalog.savePercent', { percent }))
    expect(wrapper.get('.plan-original').text()).toContain('$' + original)
  })

  it.each(['100', '125', '0', null])('does not invent a discount for original price %s', async (original) => {
    api.list.mockResolvedValue({ data: [plan({ price: '125', original_price: original })] })
    const wrapper = await mountView()
    expect(wrapper.find('.plan-discount').exists()).toBe(false)
  })

  it('does not advertise a rounded zero percent saving', async () => {
    api.list.mockResolvedValue({ data: [plan({ price: '99.9999', original_price: '100' })] })
    const wrapper = await mountView()
    const advertisedDiscounts = wrapper.findAll('.plan-discount').map(discount => discount.text()).join(' ')
    expect(advertisedDiscounts).not.toMatch(/(?:^|\D)0%/)
  })

  it('does not advertise a 100 percent discount while a nonzero price remains', async () => {
    api.list.mockResolvedValue({ data: [plan({ price: '0.0001', original_price: '1000000000' })] })
    const wrapper = await mountView()
    const discount = wrapper.get('.plan-discount').text()
    expect(discount).toContain(translate('planCatalog.savePercent', { percent: '99.99' }))
    expect(discount).not.toContain('100%')
  })

  it('preserves a genuine tiny discount between prices beyond floating-point precision', async () => {
    api.list.mockResolvedValue({ data: [plan({ price: '99999999999999.9998', original_price: '99999999999999.9999' })] })
    const wrapper = await mountView()
    expect(wrapper.get('.plan-discount').text()).toContain(translate('planCatalog.savePercent', { percent: '<0.01' }))
  })

  it('uses the official provider display name while retaining historical custom provider text', async () => {
    api.list.mockResolvedValue({ data: [plan(), plan({ id: 2, provider: 'Historical provider text' })] })
    const wrapper = await mountView()
    const cards = wrapper.findAll('.plan-card')
    expect(cards[0].text()).toContain('OpenAI')
    expect(cards[1].text()).toContain('Historical provider text')
  })

  it('filters by configured cycle and recommendation while preserving API ordering', async () => {
    const rows = [plan({ id: 7, name: 'Yearly option', billing_period: 'yearly', is_featured: false }), plan({ id: 2, name: 'Featured monthly' }), plan({ id: 9, name: 'Standard monthly', is_featured: false })]
    api.list.mockResolvedValue({ data: rows })
    const wrapper = await mountView()
    const names = () => wrapper.findAll('.plan-card h2').map(heading => heading.text())
    expect(names()).toEqual(rows.map(row => row.name))
    expect(filter(wrapper, translate('planCatalog.filters.all')).attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('.plan-store-filter[role="tab"]').exists()).toBe(false)
    await filter(wrapper, translate('planCatalog.filters.monthly')).trigger('click')
    expect(names()).toEqual(['Featured monthly', 'Standard monthly'])
    expect(filter(wrapper, translate('planCatalog.filters.monthly')).attributes('aria-pressed')).toBe('true')
    await filter(wrapper, translate('planCatalog.filters.featured')).trigger('click')
    expect(names()).toEqual(['Featured monthly'])
    await filter(wrapper, translate('planCatalog.filters.yearly')).trigger('click')
    expect(names()).toEqual(['Yearly option'])
    await filter(wrapper, translate('planCatalog.filters.all')).trigger('click')
    expect(names()).toEqual(rows.map(row => row.name))
  })

  it('opens the unchanged configured payment destination securely in a new tab', async () => {
    const wrapper = await mountView()
    const link = wrapper.get('.plan-card__cta')
    expect(link.attributes('href')).toBe(plan().payment_url)
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel').split(' ')).toEqual(expect.arrayContaining(['noopener', 'noreferrer']))
  })

  it('offers only periods and featured filters that exist in the current catalog', async () => {
    api.list.mockResolvedValue({ data: [plan({ is_featured: false, billing_period: 'one_time' })] })
    const wrapper = await mountView()
    expect(wrapper.findAll('.plan-store-filter')).toHaveLength(2)
    expect(filter(wrapper, translate('planCatalog.filters.all')).exists()).toBe(true)
    expect(filter(wrapper, translate('planCatalog.filters.one_time')).exists()).toBe(true)
    expect(wrapper.findAll('.plan-store-filter').some(button => button.text().startsWith(translate('planCatalog.filters.featured')))).toBe(false)
  })

  it('keeps loading placeholders visible until the catalog request completes', async () => {
    let resolve!: (value: { data: PlanCatalogItem[] }) => void
    api.list.mockReturnValueOnce(new Promise((done) => { resolve = done }))
    const wrapper = mount(PlanCatalogView)
    expect(wrapper.find('.plan-card--skeleton').exists()).toBe(true)
    expect(wrapper.find('.plan-card__cta').exists()).toBe(false)
    resolve({ data: [plan()] })
    await flushPromises()
    expect(wrapper.find('.plan-card--skeleton').exists()).toBe(false)
    expect(wrapper.find('.plan-card__cta').exists()).toBe(true)
  })

  it('recovers from request failure using the visible retry action', async () => {
    api.list.mockRejectedValueOnce(new Error('network unavailable'))
    const wrapper = await mountView()
    const error = wrapper.get('[role="alert"]')
    expect(error.text()).toContain(translate('planCatalog.loadError'))
    expect(wrapper.find('.plan-card__cta').exists()).toBe(false)
    await error.get('button').trigger('click')
    await flushPromises()
    expect(api.list).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('.plan-card__cta').exists()).toBe(true)
  })

  it('shows an informative empty state without filters or purchase links', async () => {
    api.list.mockResolvedValue({ data: [] })
    const wrapper = await mountView()
    expect(wrapper.get('[role="status"]').text()).toContain(translate('planCatalog.emptyTitle'))
    expect(wrapper.find('.plan-store-filters').exists()).toBe(false)
    expect(wrapper.find('.plan-card__cta').exists()).toBe(false)
  })
})
