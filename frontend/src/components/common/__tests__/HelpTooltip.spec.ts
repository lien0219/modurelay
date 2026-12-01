import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'

enableAutoUnmount(afterEach)

function getTooltipElement(): HTMLDivElement {
  const tooltip = document.body.querySelector('[role="tooltip"]')
  if (!(tooltip instanceof HTMLDivElement)) {
    throw new Error('tooltip element not found')
  }
  return tooltip
}

describe('HelpTooltip', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  it('keeps the existing hover interaction by default', async () => {
    const wrapper = mount(HelpTooltip, {
      attachTo: document.body,
      props: {
        content: 'hover details',
      },
    })

    const trigger = wrapper.get('.group')
    const triggerButton = wrapper.get('button[aria-label="hover details"]')
    const tooltip = getTooltipElement()

    expect(tooltip.style.display).toBe('none')
    expect(triggerButton.attributes('type')).toBe('button')

    await trigger.trigger('mouseenter')
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')

    await trigger.trigger('mouseleave')
    await nextTick()
    expect(tooltip.style.display).toBe('none')

    await triggerButton.trigger('focusin')
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')

  })

  it('keeps a hover tooltip open while the pointer moves between the trigger and the tooltip', async () => {
    const wrapper = mount(HelpTooltip, {
      attachTo: document.body,
      props: {
        content: 'copyable details',
      },
    })

    const trigger = wrapper.get('.group')
    const tooltip = getTooltipElement()

    await trigger.trigger('mouseenter')
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')

    await trigger.trigger('mouseleave', { relatedTarget: tooltip })
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')

    tooltip.dispatchEvent(new MouseEvent('mouseleave', { relatedTarget: trigger.element }))
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')

    tooltip.dispatchEvent(new MouseEvent('mouseleave', { relatedTarget: null }))
    await nextTick()
    expect(tooltip.style.display).toBe('none')
  })

  it('supports click-to-toggle details and closes on outside click', async () => {
    const wrapper = mount(HelpTooltip, {
      attachTo: document.body,
      props: {
        content: 'click details',
        trigger: 'click',
      },
    })

    const trigger = wrapper.get('.group')
    const tooltip = getTooltipElement()

    expect(tooltip.style.display).toBe('none')

    await trigger.trigger('click')
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')
    expect(tooltip.textContent).toContain('click details')

    const closeButton = tooltip.querySelector('button[aria-label="Close"]')
    if (!(closeButton instanceof HTMLButtonElement)) {
      throw new Error('close button not found')
    }
    closeButton.click()
    await nextTick()
    expect(tooltip.style.display).toBe('none')

    await trigger.trigger('click')
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')

    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await nextTick()
    expect(tooltip.style.display).toBe('none')
  })

  it('opens hover details when a keyboard trigger receives focus', async () => {
    const wrapper = mount(HelpTooltip, {
      attachTo: document.body,
      props: {
        content: 'keyboard details',
      },
      slots: {
        trigger: '<button type="button">Balance</button>',
      },
    })

    const trigger = wrapper.get('button')
    const tooltip = getTooltipElement()

    await trigger.trigger('focusin')
    await nextTick()
    expect(tooltip.style.display).not.toBe('none')

    await trigger.trigger('focusout')
    await nextTick()
    expect(tooltip.style.display).toBe('none')

  })

  it('positions the fixed tooltip in viewport coordinates after page scrolling', async () => {
    const wrapper = mount(HelpTooltip, {
      attachTo: document.body,
      props: { content: 'positioned details' },
    })
    vi.spyOn(window, 'scrollX', 'get').mockReturnValue(300)
    vi.spyOn(window, 'scrollY', 'get').mockReturnValue(500)
    vi.spyOn(wrapper.get('.group').element, 'getBoundingClientRect').mockReturnValue({
      x: 100,
      y: 200,
      top: 200,
      left: 100,
      right: 140,
      bottom: 220,
      width: 40,
      height: 20,
      toJSON: () => ({}),
    })

    await wrapper.get('.group').trigger('mouseenter')
    await nextTick()

    const tooltip = getTooltipElement()
    expect(tooltip.style.left).toBe('8px')
    expect(tooltip.style.top).toBe('192px')
  })

  it('flips below a top-edge trigger and clamps the panel to the visible right edge', async () => {
    vi.stubGlobal('visualViewport', { offsetLeft: 50, offsetTop: 100, width: 300, height: 400, addEventListener: vi.fn(), removeEventListener: vi.fn() })
    const wrapper = mount(HelpTooltip, { attachTo: document.body, props: { content: 'edge details' } })
    const tooltip = getTooltipElement()
    vi.spyOn(wrapper.get('.group').element, 'getBoundingClientRect').mockReturnValue({ top: 108, bottom: 128, left: 320, right: 340, width: 20, height: 20 } as DOMRect)
    vi.spyOn(tooltip, 'offsetWidth', 'get').mockReturnValue(256)
    vi.spyOn(tooltip, 'offsetHeight', 'get').mockReturnValue(100)
    await wrapper.get('.group').trigger('mouseenter')
    await nextTick()
    expect(tooltip.style.left).toBe('86px')
    expect(tooltip.style.top).toBe('136px')
    expect(tooltip.classList.contains('help-tooltip-below')).toBe(true)
  })

  it('keeps the tooltip inside a narrow mobile viewport', async () => {
    vi.stubGlobal('visualViewport', undefined)
    vi.stubGlobal('innerWidth', 375)
    vi.stubGlobal('innerHeight', 667)
    const wrapper = mount(HelpTooltip, { attachTo: document.body, props: { content: 'mobile edge details' } })
    const trigger = wrapper.get('.group')
    const tooltip = getTooltipElement()
    vi.spyOn(trigger.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(20, 40, 16, 16))
    vi.spyOn(tooltip, 'offsetWidth', 'get').mockReturnValue(256)
    vi.spyOn(tooltip, 'offsetHeight', 'get').mockReturnValue(80)

    await trigger.trigger('mouseenter')
    await nextTick()

    expect(tooltip.style.left).toBe('8px')
    expect(tooltip.style.top).toBe('64px')
    expect(tooltip.classList.contains('help-tooltip-below')).toBe(true)
  })

  it('keeps closed instances free of global viewport listeners and cleans an open instance', async () => {
    const add = vi.spyOn(window, 'addEventListener')
    const remove = vi.spyOn(window, 'removeEventListener')
    const wrapper = mount(HelpTooltip, { attachTo: document.body, props: { content: 'lifecycle details' } })
    expect(add.mock.calls.filter(call => call[0] === 'scroll' || call[0] === 'resize')).toHaveLength(0)
    await wrapper.get('.group').trigger('mouseenter')
    await nextTick()
    expect(add.mock.calls.filter(call => call[0] === 'scroll' || call[0] === 'resize')).toHaveLength(2)
    await wrapper.get('.group').trigger('mouseleave')
    await nextTick()
    expect(remove.mock.calls.filter(call => call[0] === 'scroll' || call[0] === 'resize')).toHaveLength(2)
  })

  it('reserves padding and borders when long content must scroll inside the panel', async () => {
    vi.stubGlobal('visualViewport', { offsetLeft: 0, offsetTop: 0, width: 390, height: 300, addEventListener: vi.fn(), removeEventListener: vi.fn() })
    const wrapper = mount(HelpTooltip, { attachTo: document.body, props: { content: 'long details' } })
    const tooltip = getTooltipElement()
    tooltip.style.padding = '12px'
    tooltip.style.border = '1px solid'
    vi.spyOn(wrapper.get('.group').element, 'getBoundingClientRect').mockReturnValue({ top: 140, bottom: 160, left: 100, right: 120, width: 20, height: 20 } as DOMRect)
    vi.spyOn(tooltip.querySelector('.help-tooltip-content')!, 'scrollHeight', 'get').mockReturnValue(500)
    await wrapper.get('.group').trigger('mouseenter')
    await nextTick()
    expect(tooltip.style.maxHeight).toBe('124px')
    expect(tooltip.style.getPropertyValue('--help-tooltip-content-height')).toBe('98px')
    expect(tooltip.style.top).toBe('8px')
  })

  it.each(['window scroll', 'nested scroll', 'resize'] as const)(
    'recalculates viewport coordinates for an open tooltip on %s',
    async (change) => {
      const container = document.createElement('div')
      document.body.appendChild(container)
      const wrapper = mount(HelpTooltip, { attachTo: container, props: { content: 'moving details', trigger: 'click' } })
      const trigger = wrapper.get('.group')
      const getBoundingClientRect = vi.spyOn(trigger.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(80, 160, 24, 24))
      vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => { callback(0); return 0 })
      await trigger.trigger('click')
      await nextTick()
      const tooltip = getTooltipElement()
      expect(tooltip.style.left).toBe('8px')
      expect(tooltip.style.top).toBe('152px')
      vi.stubGlobal('scrollX', 120)
      vi.stubGlobal('scrollY', 240)
      getBoundingClientRect.mockReturnValue(new DOMRect(40, 100, 32, 24))
      if (change === 'nested scroll') {
        container.dispatchEvent(new Event('scroll', { bubbles: false }))
      } else {
        window.dispatchEvent(new Event(change === 'resize' ? 'resize' : 'scroll'))
      }
      await nextTick()
      expect(tooltip.style.display).not.toBe('none')
      expect(getBoundingClientRect).toHaveBeenCalledTimes(2)
      expect(tooltip.style.left).toBe('8px')
      expect(tooltip.style.top).toBe('92px')
    },
  )
})
