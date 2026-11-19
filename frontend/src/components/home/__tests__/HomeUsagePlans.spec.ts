import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import HomeUsagePlans from '../HomeUsagePlans.vue'

enableAutoUnmount(afterEach)

function render(locale: 'zh' | 'en' = 'zh') {
  return mount(HomeUsagePlans, {
    props: { locale },
    global: { stubs: { Icon: true } }
  })
}

beforeEach(() => { vi.stubGlobal('IntersectionObserver', undefined) })
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

describe('homepage usage plans and discount demo', () => {
  it('shows concise plan choices without navigation shortcuts or live price copy', () => {
    const wrapper = render()
    const plans = wrapper.findAll('[data-testid="home-usage-plan"]')
    expect(plans).toHaveLength(3)
    expect(plans.map(plan => plan.attributes('aria-pressed'))).toEqual(['true', 'false', 'false'])
    expect(plans[1].find('.usage-plan-mode').text()).toBe('最低1折')
    expect(wrapper.get('.usage-budget-heading h3').text()).toBe('用量与折扣')
    expect(wrapper.text()).toContain('最低1折')
    expect(wrapper.text()).not.toContain('模型与分组')
    expect(wrapper.text()).not.toContain('当前分组')
    expect(wrapper.text()).not.toContain('目录标准费率')
    expect(wrapper.findAll('a')).toHaveLength(0)
  })

  it('lets users switch the plan demonstration', async () => {
    const wrapper = render()
    const plans = wrapper.findAll('[data-testid="home-usage-plan"]')
    await plans[2].trigger('click')
    expect(plans[2].attributes('aria-pressed')).toBe('true')
  })

  it('uses one consistent, unlabelled schematic line per plan card', () => {
    const wrapper = render()
    const charts = wrapper.findAll('.usage-plan-visual')
    expect(charts).toHaveLength(3)
    for (const chart of charts) {
      expect(chart.attributes('viewBox')).toBe('0 0 220 64')
      expect(chart.findAll('path')).toHaveLength(1)
      expect(chart.find('.usage-plan-visual-guide').exists()).toBe(false)
      expect(chart.findAll('circle')).toHaveLength(0)
    }
  })

  it('keeps the chart responsive and shows only the confirmed discount endpoints', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(320)
    const wrapper = render()
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.usage-chart').attributes('viewBox')).toBe('0 0 320 280')
    expect(wrapper.findAll('.usage-chart-x').map(label => label.text())).toEqual(['原价', '最低价'])
    expect(wrapper.get('.usage-chart-current').attributes('d')).toBeTruthy()
    expect(wrapper.get('.usage-chart-baseline').attributes('d')).toBeTruthy()
    expect(wrapper.findAll('.usage-chart-y').map(label => label.text())).toEqual(['1折', '10折'])
    expect(wrapper.text()).not.toContain('$')
  })

  it('shows the same concise labels in English', () => {
    const wrapper = render('en')
    expect(wrapper.get('.usage-budget-heading h3').text()).toBe('Usage and discounts')
    expect(wrapper.text()).toContain('As low as 10%')
    expect(wrapper.findAll('[data-testid="home-usage-plan"]')[1].find('.usage-plan-mode').text()).toBe('As low as 10%')
    expect(wrapper.text()).not.toMatch(/[\u4e00-\u9fff]/)
  })
})
