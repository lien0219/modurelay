import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Bar } from 'vue-chartjs'
import VerificationAnalytics from '../VerificationAnalytics.vue'
import type { VerificationRecordAnalytics } from '@/api/verificationRecords'

const palette = vi.hoisted(() => ({
  primary: '#278b55', secondary: '#0f766e', success: '#15803d', danger: '#b42318',
  text: '#18241e', grid: '#eff3ee', surfaceRaised: '#ffffff',
}))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))
vi.mock('vue-chartjs', () => ({ Bar: { props: ['data', 'options', 'plugins'], template: '<div />' } }))
vi.mock('@/composables/useGlassChart', () => ({ useGlassChart: () => ({ glassPlugins: [] }) }))
vi.mock('@/utils/chartColors', async importOriginal => ({
  ...await importOriginal<typeof import('@/utils/chartColors')>(),
  useChartThemeColors: () => ({ value: palette }),
}))
enableAutoUnmount(afterEach)

const analytics: VerificationRecordAnalytics = {
  by_platform: [{ key: 'telegram', total: 5, success: 3, success_rate: 0.6 }],
  by_country: [], by_type: [],
  financial: [
    { currency: 'USD', sale_amount: 2, provider_cost: 3, captured_amount: 2, refunded_amount: 0, net_revenue: 2, estimated_profit: -1, estimated: true },
    { currency: 'EUR', sale_amount: 6, provider_cost: 2, captured_amount: 6, refunded_amount: 0, net_revenue: 6, estimated_profit: 4, estimated: false },
    { currency: 'JPY', sale_amount: 10, provider_cost: 10, captured_amount: 10, refunded_amount: 0, net_revenue: 10, estimated_profit: 0, estimated: false },
  ],
}

describe('verification chart financial meaning', () => {
  it('keeps signed profit and separate currencies while coloring losses as danger', async () => {
    const wrapper = mount(VerificationAnalytics, { props: { analytics, admin: true, verificationType: 'email' }, global: { stubs: { Icon: true } } })
    const charts = wrapper.findAllComponents(Bar)
    const data = charts.at(-1)!.props('data')
    expect(data.labels).toEqual(['USD', 'EUR', 'JPY'])
    expect(data.datasets[3].data).toEqual([-1, 4, 0])
    expect(data.datasets[3].borderColor).toEqual([palette.danger, palette.success, palette.success])
    expect(data.datasets[3].backgroundColor).toEqual(['rgba(180, 35, 24, 0.72)', 'rgba(21, 128, 61, 0.72)', 'rgba(21, 128, 61, 0.72)'])
    expect(wrapper.text()).toContain('-$1.00')
    expect(wrapper.findAll('tbody tr').length).toBe(3)

    await wrapper.setProps({ analytics: { ...analytics, financial: analytics.financial.map(item => ({ ...item, estimated_profit: -item.estimated_profit })) } })
    expect(wrapper.findAllComponents(Bar).at(-1)!.props('data').datasets[3].borderColor).toEqual([palette.success, palette.danger, palette.success])
  })

  it('preserves rate labels and numeric percentages and hides financial charts for users', () => {
    const wrapper = mount(VerificationAnalytics, { props: { analytics, admin: false, verificationType: 'email', platformLabels: { telegram: 'Telegram' } }, global: { stubs: { Icon: true } } })
    const charts = wrapper.findAllComponents(Bar)
    expect(charts).toHaveLength(1)
    expect(charts[0].props('data').labels).toEqual(['Telegram'])
    expect(charts[0].props('data').datasets[0].data).toEqual([60])
    expect(wrapper.text()).toContain('60.0% · 3/5')
    expect(wrapper.find('table').exists()).toBe(false)
  })

  it('fits long axis labels without losing full labels or skipping categories', () => {
    const label = 'platform-with-a-very-long-name-for-mobile-chart'
    const wrapper = mount(VerificationAnalytics, {
      props: { analytics, admin: false, verificationType: 'email', platformLabels: { telegram: label } },
      global: { stubs: { Icon: true } },
    })
    const chart = wrapper.findComponent(Bar)
    const ticks = chart.props('options').scales.y.ticks
    expect(ticks.autoSkip).toBe(false)
    const ctx = { measureText: (text: string) => ({ width: Array.from(text).length * 7 }) }
    const formatted = ticks.callback.call({ chart: { width: 300, ctx }, getLabelForValue: () => label }, 0)
    expect(formatted).toMatch(/^platform.*…$/)
    expect(ctx.measureText(formatted).width).toBeLessThanOrEqual(300 * 0.32)
    expect(chart.props('data').labels).toEqual([label])
    expect(wrapper.text()).toContain(label)
    expect(wrapper.find('span.truncate').exists()).toBe(false)
  })
})
