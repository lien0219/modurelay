import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import HomeServiceShowcase from '../HomeServiceShowcase.vue'

const groups = [
  {
    title: 'AI 产品与效率引擎',
    items: [
      'AI 产品开发',
      'AI 自动化产品',
      'AI 提效产品',
      'AI 工作流',
      'AI 知识整理服务',
      'Token 资产管理'
    ]
  },
  {
    title: '企业软件与数字交付',
    items: ['企业 SaaS 软件定制', '企业知识库搭建', '软件定制', 'App 与小程序定制', '游戏开发']
  }
]
const wrappers: VueWrapper[] = []
let intersectionCallback: IntersectionObserverCallback | undefined
let media: MediaQueryList
let motionListeners: Set<(event: MediaQueryListEvent) => void>
let visibility: DocumentVisibilityState
let disconnect: ReturnType<typeof vi.fn>
let observedCards: Element[]

function mountShowcase(overrides: { locale?: 'zh' | 'en'; groups?: typeof groups } = {}) {
  const wrapper = mount(HomeServiceShowcase, { props: { groups, ...overrides } })
  wrappers.push(wrapper)
  return wrapper
}

async function setVisible(visible: boolean, indexes = [0, 1, 2, 3]) {
  intersectionCallback?.(
    indexes.map((index) => ({
      target: observedCards[index],
      isIntersecting: visible,
      intersectionRatio: visible ? 1 : 0
    })) as IntersectionObserverEntry[],
    {} as IntersectionObserver
  )
  await nextTick()
}

async function setReducedMotion(reduced: boolean) {
  Object.defineProperty(media, 'matches', { configurable: true, value: reduced })
  motionListeners.forEach((listener) => listener({ matches: reduced } as MediaQueryListEvent))
  await nextTick()
}

function selectedVariants(wrapper: VueWrapper) {
  return wrapper
    .findAll('.home-service-scene-body:not([aria-hidden])')
    .map((scene) => scene.attributes('data-variant'))
}

beforeEach(() => {
  vi.useFakeTimers()
  visibility = 'visible'
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  motionListeners = new Set()
  media = {
    matches: false,
    addEventListener: vi.fn((_event, listener) => motionListeners.add(listener)),
    removeEventListener: vi.fn((_event, listener) => motionListeners.delete(listener))
  } as unknown as MediaQueryList
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => media)
  )
  disconnect = vi.fn()
  observedCards = []
  intersectionCallback = undefined
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(callback: IntersectionObserverCallback) {
        intersectionCallback = callback
      }
      observe = vi.fn((element: Element) => observedCards.push(element))
      disconnect = disconnect
    }
  )
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeServiceShowcase', () => {
  it('keeps every original service and group title visible in its original order', () => {
    const wrapper = mountShowcase()
    expect(wrapper.findAll('.home-service-card')).toHaveLength(4)
    expect(wrapper.findAll('.prism-service-panel')).toHaveLength(2)
    expect(wrapper.findAll('.prism-service-panel li').map((item) => item.text())).toEqual(
      groups.flatMap((group) => group.items)
    )
    expect(wrapper.findAll('.home-service-directory h4').map((title) => title.text())).toEqual(
      groups.map((group) => group.title)
    )
    expect(
      wrapper.findAll('.home-service-tabs').map((tabs) => tabs.findAll('button').length)
    ).toEqual([3, 2, 3, 2])
    for (const description of wrapper.findAll('.home-service-card-content > p')) {
      expect(description.text()).not.toMatch(/[。.!！?？;；,，:：]$/)
    }
    expect(wrapper.get('[role="status"]').text()).toBe('')
    expect(
      wrapper.findAll('button').every((button) => button.attributes('type') === 'button')
    ).toBe(true)
  })

  it('switches each product sketch through buttons named after the actual services', async () => {
    const wrapper = mountShowcase()
    const cards = wrapper.findAll('.home-service-card')
    for (const card of cards) {
      const second = card.findAll('.home-service-tabs button')[1]
      await second.trigger('click')
      expect(second.attributes('aria-pressed')).toBe('true')
      expect(card.get('.home-service-scene-body').attributes('data-variant')).toBe('1')
      expect(wrapper.get('[role="status"]').text()).toBe(second.text())
    }
    expect(cards[0].text()).toContain('输入资料')
    expect(cards[1].text()).toContain('项目访问范围')
    expect(cards[1].text()).toContain('sk-')
    expect(cards[2].text()).toContain('团队知识库')
    expect(cards[3].text()).toContain('灵感迷宫')
    expect(wrapper.emitted()).not.toHaveProperty('request')
    expect(wrapper.find('.home-service-playback').exists()).toBe(false)
  })

  it('rotates one card at a time only after entering the viewport', async () => {
    const wrapper = mountShowcase()
    await vi.advanceTimersByTimeAsync(14400)
    expect(vi.getTimerCount()).toBe(0)
    expect(selectedVariants(wrapper)).toEqual(['0', '0', '0', '0'])

    await setVisible(true)
    expect(observedCards).toHaveLength(4)
    expect(vi.getTimerCount()).toBe(1)
    expect(wrapper.classes()).toContain('is-playing')
    for (const card of wrapper.findAll('.home-service-card')) {
      expect(card.classes()).toContain('is-motion-enabled')
      expect(card.attributes('style')).toContain('--service-play-state: running')
    }
    await vi.advanceTimersByTimeAsync(3599)
    expect(selectedVariants(wrapper)).toEqual(['0', '0', '0', '0'])
    await vi.advanceTimersByTimeAsync(1)
    expect(selectedVariants(wrapper)).toEqual(['1', '0', '0', '0'])
    await vi.advanceTimersByTimeAsync(10800)
    expect(selectedVariants(wrapper)).toEqual(['1', '1', '1', '1'])
    expect(wrapper.get('[role="status"]').text()).toBe('')
    expect(wrapper.findAll('.prism-service-panel li').map((item) => item.text())).toEqual(
      groups.flatMap((group) => group.items)
    )
  })

  it('restarts the delay after manual selection without rotating unrelated cards', async () => {
    const wrapper = mountShowcase()
    await setVisible(true)
    await vi.advanceTimersByTimeAsync(3000)
    const thirdAiTab = wrapper.findAll('.home-service-tabs')[0].findAll('button')[2]
    await thirdAiTab.trigger('click')
    await vi.advanceTimersByTimeAsync(3599)
    expect(selectedVariants(wrapper)).toEqual(['2', '0', '0', '0'])
    await vi.advanceTimersByTimeAsync(1)
    expect(selectedVariants(wrapper)).toEqual(['0', '0', '0', '0'])
    expect(wrapper.get('[role="status"]').text()).toBe('AI 工作流')
  })

  it('keeps playing while the pointer rests over the section or a noninteractive sketch', async () => {
    const wrapper = mountShowcase()
    await setVisible(true)
    await wrapper.trigger('pointerenter', { pointerType: 'mouse' })
    expect(vi.getTimerCount()).toBe(1)
    await wrapper.get('.home-service-scene').trigger('pointerenter', { pointerType: 'mouse' })
    expect(wrapper.findAll('.home-service-card.is-playing')).toHaveLength(4)
    await vi.advanceTimersByTimeAsync(3600)
    expect(selectedVariants(wrapper)).toEqual(['1', '0', '0', '0'])
  })

  it('pauses only the card whose button is hovered while other visible cards keep rotating', async () => {
    const wrapper = mountShowcase()
    await setVisible(true)
    const card = wrapper.get('.home-service-card')
    const button = card.get('button')
    await button.trigger('pointerenter', { pointerType: 'mouse' })
    expect(card.classes()).not.toContain('is-playing')
    expect(card.attributes('style')).toContain('--service-play-state: paused')
    expect(wrapper.findAll('.home-service-card.is-playing')).toHaveLength(3)
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(10800)
    expect(selectedVariants(wrapper)).toEqual(['0', '1', '1', '1'])
    await button.trigger('pointerleave')
    expect(card.classes()).toContain('is-playing')
    await vi.advanceTimersByTimeAsync(3600)
    expect(selectedVariants(wrapper)).toEqual(['1', '1', '1', '1'])
  })

  it('retains the focused card pause between its buttons without pausing unrelated cards', async () => {
    const wrapper = mountShowcase()
    await setVisible(true, [0])
    const card = wrapper.get('.home-service-card')
    const buttons = card.findAll('button')
    await buttons[0].trigger('focus')
    expect(vi.getTimerCount()).toBe(0)
    await buttons[0].trigger('blur', { relatedTarget: buttons[1].element })
    expect(vi.getTimerCount()).toBe(0)
    expect(card.attributes('style')).toContain('--service-play-state: paused')
    await setVisible(true, [2])
    expect(vi.getTimerCount()).toBe(1)
    expect(wrapper.findAll('.home-service-card')[2].classes()).toContain('is-playing')
    await vi.advanceTimersByTimeAsync(3600)
    expect(selectedVariants(wrapper)).toEqual(['0', '0', '1', '0'])
    await buttons[1].trigger('blur', { relatedTarget: null })
    expect(card.classes()).toContain('is-playing')
    expect(vi.getTimerCount()).toBe(1)
  })

  it('does not leave touch interactions stuck in hover pause', async () => {
    const wrapper = mountShowcase()
    await setVisible(true)
    await wrapper.get('button').trigger('pointerenter', { pointerType: 'touch' })
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(3600)
    expect(selectedVariants(wrapper)).toEqual(['1', '0', '0', '0'])
  })

  it('stops in the background and offscreen, then resumes a full delay', async () => {
    const wrapper = mountShowcase()
    await setVisible(true)
    await setVisible(false)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.findAll('.home-service-card.is-motion-enabled')).toHaveLength(0)
    await vi.advanceTimersByTimeAsync(14400)
    expect(selectedVariants(wrapper)).toEqual(['0', '0', '0', '0'])
    await setVisible(true)
    visibility = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.findAll('.home-service-card.is-motion-enabled')).toHaveLength(0)
    visibility = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(3600)
    expect(selectedVariants(wrapper)).toEqual(['1', '0', '0', '0'])
  })

  it('starts internal motion immediately for each visible card and skips cards that scroll away', async () => {
    const wrapper = mountShowcase()
    const cards = wrapper.findAll('.home-service-card')
    await setVisible(true, [1])
    expect(cards[0].classes()).not.toContain('is-motion-enabled')
    expect(cards[1].classes()).toContain('is-motion-enabled')
    expect(cards[1].attributes('style')).toContain('--service-play-state: running')
    expect(selectedVariants(wrapper)).toEqual(['0', '0', '0', '0'])
    await vi.advanceTimersByTimeAsync(3600)
    expect(selectedVariants(wrapper)).toEqual(['0', '1', '0', '0'])
    await setVisible(false, [1])
    expect(cards[1].classes()).not.toContain('is-motion-enabled')
    expect(vi.getTimerCount()).toBe(0)
    await setVisible(true, [3])
    expect(cards[3].classes()).toContain('is-playing')
    await vi.advanceTimersByTimeAsync(3600)
    expect(selectedVariants(wrapper)).toEqual(['0', '1', '0', '1'])
  })

  it('keeps manual selections available with reduced motion and responds to preference changes', async () => {
    await setReducedMotion(true)
    const wrapper = mountShowcase()
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.findAll('.home-service-card.is-motion-enabled')).toHaveLength(0)
    await wrapper.findAll('.home-service-tabs')[1].findAll('button')[1].trigger('click')
    expect(selectedVariants(wrapper)).toEqual(['0', '1', '0', '0'])
    expect(vi.getTimerCount()).toBe(0)
    await setReducedMotion(false)
    expect(vi.getTimerCount()).toBe(1)
    expect(wrapper.findAll('.home-service-card.is-motion-enabled')).toHaveLength(4)
    await setReducedMotion(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.findAll('.home-service-card.is-motion-enabled')).toHaveLength(0)
  })

  it('updates localized scenes while preserving supplied custom service text', async () => {
    const wrapper = mountShowcase()
    const customGroups = [
      { title: 'Configured services', items: ['A supplied service', 'Another supplied service'] }
    ]
    await wrapper.setProps({ locale: 'en', groups: customGroups })
    for (const description of wrapper.findAll('.home-service-card-content > p')) {
      expect(description.text()).not.toMatch(/[。.!！?？;；,，:：]$/)
    }
    expect(wrapper.text()).toContain('AI products & automation')
    expect(wrapper.text()).toContain('Turn meeting notes into action items')
    expect(wrapper.findAll('.prism-service-panel li').map((item) => item.text())).toEqual(
      customGroups[0].items
    )
    expect(wrapper.findAll('.home-service-tabs')[0].findAll('button')[0].text()).toBe(
      'A supplied service'
    )
    await wrapper.setProps({ groups: [] })
    expect(wrapper.find('.home-service-directory').exists()).toBe(false)
    expect(wrapper.findAll('.home-service-card')).toHaveLength(4)
  })

  it('cleans up the timer, observer, visibility and media listeners', async () => {
    const removeEventListener = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountShowcase()
    await setVisible(true)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
    expect(disconnect).toHaveBeenCalledOnce()
    expect(media.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function))
    expect(removeEventListener).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
  })

  it.each([undefined, null])(
    'keeps a static, manually usable showcase when observation is %s',
    async (observer) => {
      vi.stubGlobal('IntersectionObserver', observer)
      const wrapper = mountShowcase()
      expect(vi.getTimerCount()).toBe(0)
      expect(wrapper.classes()).not.toContain('is-playing')
      const tab = wrapper.findAll('.home-service-tabs')[0].findAll('button')[1]
      await tab.trigger('click')
      expect(tab.attributes('aria-pressed')).toBe('true')
      expect(selectedVariants(wrapper)).toEqual(['1', '0', '0', '0'])
      await vi.advanceTimersByTimeAsync(14400)
      expect(vi.getTimerCount()).toBe(0)
      expect(selectedVariants(wrapper)).toEqual(['1', '0', '0', '0'])
    }
  )
})
