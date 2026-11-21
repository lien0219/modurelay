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

  it('explains the plan stages and gateway capabilities in Chinese and English', () => {
    const zh = render()
    expect(zh.findAll('.usage-plan-description').map(item => item.text())).toEqual([
      '适合功能验证与早期接入，按实际调用灵活使用。',
      '面向持续增长的生产用量，可评估适用的规模折扣。',
      '结合组织采购与业务需求，沟通定制方案。'
    ])
    expect(zh.get('.usage-value-panel h4').text()).toBe('更顺畅的模型接入与用量管理')
    expect(zh.findAll('.usage-value-point strong').map(item => item.text())).toEqual(['兼容 API', '策略路由', '用量记录'])
    expect(zh.get('.usage-chart-context').text()).toContain('区间示意')

    const en = render('en')
    expect(en.findAll('.usage-plan-description').map(item => item.text())).toEqual([
      'Validate integrations with flexible, usage-based access.',
      'Evaluate volume discounts as production usage grows.',
      'Coordinate procurement around your organization’s needs.'
    ])
    expect(en.get('.usage-value-panel h4').text()).toBe('A clearer path from access to usage management')
    expect(en.findAll('.usage-value-point strong').map(item => item.text())).toEqual(['Compatible API', 'Policy routing', 'Usage records'])
    expect(en.get('.usage-chart-context').text()).toContain('Schematic')
  })

  it('lets users switch the plan demonstration', async () => {
    const wrapper = render()
    const plans = wrapper.findAll('[data-testid="home-usage-plan"]')
    await plans[2].trigger('click')
    expect(plans[2].attributes('aria-pressed')).toBe('true')
  })

  it('keeps decorative water ripples inside each plan visual', () => {
    const wrapper = render()
    const charts = wrapper.findAll('.usage-plan-visual')
    expect(charts).toHaveLength(3)
    for (const chart of charts) {
      expect(chart.attributes('viewBox')).toBe('0 0 220 64')
      expect(chart.attributes('aria-hidden')).toBe('true')
      expect(chart.findAll('path')).toHaveLength(0)
      const rings = chart.findAll('ellipse')
      expect(rings.length).toBeGreaterThanOrEqual(2)
      for (const ring of rings) {
        const cx = Number(ring.attributes('cx'))
        const cy = Number(ring.attributes('cy'))
        const rx = Number(ring.attributes('rx'))
        const ry = Number(ring.attributes('ry'))
        expect(cx - rx).toBeGreaterThan(0)
        expect(cx + rx).toBeLessThan(220)
        expect(cy - ry).toBeGreaterThan(0)
        expect(cy + ry).toBeLessThan(64)
      }
    }
  })

  it.each([260, 320, 760, 960])('keeps every bar inside the plot at width %i', async width => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width)
    const wrapper = render()
    await wrapper.vm.$nextTick()
    const grid = wrapper.findAll('.usage-chart-grid line')
    const left = Number(grid[0].attributes('x1'))
    const right = Number(grid[0].attributes('x2'))
    const top = Number(grid[0].attributes('y1'))
    const bottom = Number(grid[grid.length - 1].attributes('y1'))
    for (const bar of wrapper.findAll('.usage-chart-bar')) {
      const x = Number(bar.attributes('x'))
      const y = Number(bar.attributes('y'))
      expect(x).toBeGreaterThan(left)
      expect(x + Number(bar.attributes('width'))).toBeLessThan(right)
      expect(y).toBeGreaterThanOrEqual(top)
      expect(y + Number(bar.attributes('height'))).toBeCloseTo(bottom)
    }
  })

  it('keeps the responsive discount chart as a bar progression with confirmed endpoints', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(320)
    const wrapper = render()
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.usage-chart').attributes('viewBox')).toBe('0 0 320 280')
    expect(wrapper.findAll('.usage-chart-x').map(label => label.text())).toEqual(['原价', '最低价'])
    const bars = wrapper.findAll('.usage-chart-bar')
    expect(bars).toHaveLength(10)
    expect(bars.every(bar => Number(bar.attributes('height')) > 0)).toBe(true)
    expect(Number(bars[0].attributes('height'))).toBeLessThan(Number(bars[9].attributes('height')))
    expect(bars[0].classes()).toContain('usage-chart-bar--context')
    expect(bars[5].classes()).toContain('usage-chart-bar--forest')
    expect(bars[7].classes()).toContain('usage-chart-bar--teal')
    expect(bars[9].classes()).toContain('usage-chart-bar--minimum')
    expect(wrapper.get('.usage-chart').attributes('aria-label')).toContain('10根柱形')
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
