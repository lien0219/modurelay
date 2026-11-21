import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AccountGroupsCell from '../AccountGroupsCell.vue'
import type { Group } from '@/types'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

let wrapper: VueWrapper | undefined
let anchorTop = 320
const groups = Array.from({ length: 10 }, (_, index) => ({ id: index + 1, name: `Group ${index + 1}`, platform: 'openai' } as Group))

const openGroups = async () => {
  wrapper = mount(AccountGroupsCell, {
    props: { groups }, attachTo: document.body,
    global: { stubs: { GroupBadge: { props: ['name'], template: '<span class="group-name">{{ name }}</span>' }, transition: true } }
  })
  await wrapper.get('button').trigger('click')
  await nextTick()
  await nextTick()
  return document.body.querySelector<HTMLElement>('.account-groups-popover')!
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('innerWidth', 390)
  vi.stubGlobal('innerHeight', 700)
  anchorTop = 320
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    return { top: anchorTop, bottom: anchorTop + 20, left: 150, right: 176, width: 26, height: 20 } as DOMRect
  })
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return this.classList.contains('account-groups-popover') ? 384 : 0
  })
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function (this: HTMLElement) {
    return this.classList.contains('account-groups-popover') ? 306 : 0
  })
  vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockReturnValue(0)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('AccountGroupsCell viewport positioning', () => {
  it('preserves group order and keeps a mobile popover inside both horizontal gutters', async () => {
    const popover = await openGroups()
    expect(popover).not.toBeNull()
    expect(popover.style.left).toBe('8px')
    expect(popover.style.maxWidth).toBe('374px')
    expect(popover.style.top).toBe('348px')
    expect(Array.from(popover.querySelectorAll('.group-name')).map(node => node.textContent)).toEqual(groups.map(group => group.name))
    expect(wrapper!.get('button').text()).toBe('+7')
  })

  it('follows a scrolled ancestor and keeps its frame bounded after resize', async () => {
    const popover = await openGroups()
    anchorTop = 240
    window.dispatchEvent(new Event('scroll'))
    await vi.advanceTimersByTimeAsync(20)
    expect(popover.style.top).toBe('268px')
    vi.stubGlobal('innerWidth', 320)
    vi.stubGlobal('innerHeight', 550)
    window.dispatchEvent(new Event('resize'))
    await vi.advanceTimersByTimeAsync(20)
    expect(popover.style.maxWidth).toBe('304px')
    expect(popover.style.maxHeight).toBe('274px')
    expect(Number.parseFloat(popover.style.top) + Number.parseFloat(popover.style.maxHeight)).toBe(542)
  })

  it('uses keyboard-reduced viewport bounds and releases listeners on close', async () => {
    const viewport = Object.assign(new EventTarget(), { offsetTop: 80, offsetLeft: 50, width: 280, height: 360 })
    const remove = vi.spyOn(viewport, 'removeEventListener')
    vi.stubGlobal('visualViewport', viewport)
    const popover = await openGroups()
    expect(popover.style.left).toBe('58px')
    expect(popover.style.maxWidth).toBe('264px')
    expect(popover.style.top).toBe('88px')
    expect(popover.style.maxHeight).toBe('224px')
    await wrapper!.get('button').trigger('click')
    expect(remove.mock.calls.map(call => call[0])).toEqual(expect.arrayContaining(['resize', 'scroll']))
  })

  it('reduces its minimum width when a zoomed viewport is narrower than the desktop minimum', async () => {
    vi.stubGlobal('visualViewport', Object.assign(new EventTarget(), { offsetTop: 0, offsetLeft: 0, width: 160, height: 700 }))
    const popover = await openGroups()
    expect(popover.style.left).toBe('8px')
    expect(popover.style.minWidth).toBe('144px')
    expect(popover.style.maxWidth).toBe('144px')
  })
})
