import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ResourceCenterView from '../ResourceCenterView.vue'
import { setModalScrollLock } from '@/composables/modalScrollLock'

const mocks = vi.hoisted(() => ({
  listCategories: vi.fn(), listPosts: vi.fn(), listNotifications: vi.fn(),
  createPost: vi.fn(), push: vi.fn(), showError: vi.fn(), showSuccess: vi.fn()
}))

vi.mock('@/api/resourceCenter', () => ({ default: mocks }))
vi.mock('@/api/admin/resourceCenter', () => ({ default: {} }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 901 }, isAdmin: false }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('vue-router', async () => ({
  ...await vi.importActual<typeof import('vue-router')>('vue-router'),
  useRouter: () => ({ push: mocks.push })
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }) }))

const mounted: VueWrapper[] = []
const otherLock = Symbol('another dialog')

beforeEach(() => {
  vi.resetAllMocks()
  mocks.listCategories.mockResolvedValue([{ id: 1, name: 'General', sort_order: 0 }])
  mocks.listPosts.mockResolvedValue({ items: [], page: 1, page_size: 10, total: 0, has_more: false })
  mocks.listNotifications.mockResolvedValue([])
  mocks.push.mockResolvedValue(undefined)
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  setModalScrollLock(otherLock, false)
  document.body.innerHTML = ''
})

async function render() {
  const wrapper = mount(ResourceCenterView, {
    attachTo: document.body,
    global: { stubs: {
      AppLayout: { template: '<div><slot /></div>' }, Icon: true, Pagination: true,
      RouterLink: { template: '<a><slot /></a>' }
    } }
  })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function pressKey(key: string, options: KeyboardEventInit = {}) {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...options })
  document.activeElement!.dispatchEvent(event)
  return event
}

async function open(wrapper: VueWrapper, index = 0) {
  const trigger = wrapper.findAll('button').filter(button => button.text() === 'resourceCenter.newPost')[index]
  // A pointer click need not focus its button on every platform.
  document.body.focus()
  await trigger.trigger('click')
  await flushPromises()
  return trigger
}

describe('resource post composer keyboard lifecycle', () => {
  it('opens an identified modal, focuses its title field and locks background scrolling', async () => {
    const wrapper = await render()
    await open(wrapper)
    const dialog = wrapper.get('[role="dialog"][aria-modal="true"]')
    expect(document.getElementById(dialog.attributes('aria-labelledby'))?.textContent).toBe('resourceCenter.newPost')
    expect(document.activeElement).toBe(wrapper.get('.forum-composer input').element)
    expect(document.body.classList.contains('modal-open')).toBe(true)
  })

  it.each([
    { trigger: 0, close: 'cancel' }, { trigger: 1, close: 'close' },
    { trigger: 2, close: 'backdrop' }, { trigger: 2, close: 'Escape' }
  ])('returns focus to entry $trigger after $close, without posting', async ({ trigger: index, close }) => {
    const wrapper = await render()
    const trigger = await open(wrapper, index)
    ;(wrapper.get('.forum-composer input').element as HTMLInputElement).focus()
    if (close === 'Escape') pressKey('Escape')
    else await wrapper.get(close === 'cancel' ? '.forum-composer__cancel' : close === 'close'
      ? '.forum-composer__header > button' : '.forum-modal').trigger('click')
    await flushPromises()
    expect(wrapper.find('.forum-modal').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    expect(document.body.classList.contains('modal-open')).toBe(false)
    expect(mocks.createPost).not.toHaveBeenCalled()
  })

  it('wraps Tab at both boundaries and keeps the contenteditable editor in the normal keyboard path', async () => {
    const wrapper = await render()
    await open(wrapper)
    const first = wrapper.get<HTMLButtonElement>('.forum-composer__header > button')
    const last = wrapper.get<HTMLButtonElement>('.forum-composer__cancel')
    last.element.focus()
    expect(pressKey('Tab').defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(first.element)
    expect(pressKey('Tab', { shiftKey: true }).defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(last.element)
    const editor = wrapper.get<HTMLElement>('[contenteditable="true"]')
    editor.element.focus()
    expect(pressKey('Tab').defaultPrevented).toBe(false)
    expect(document.activeElement).toBe(editor.element)
  })

  it('ignores Escape during Chinese composition and legacy IME events', async () => {
    const wrapper = await render()
    await open(wrapper)
    ;(wrapper.get('.forum-composer input').element as HTMLInputElement).focus()
    pressKey('Escape', { isComposing: true })
    pressKey('Escape', { keyCode: 229 })
    await flushPromises()
    expect(wrapper.find('.forum-modal').exists()).toBe(true)
    pressKey('Escape')
    await flushPromises()
    expect(wrapper.find('.forum-modal').exists()).toBe(false)
  })

  it.each(['Tab', 'Escape'])('keeps %s working after the rich editor blurs on Ctrl+Enter', async key => {
    const wrapper = await render()
    const trigger = await open(wrapper)
    wrapper.get<HTMLElement>('[contenteditable="true"]').element.focus()
    expect(pressKey('Enter', { ctrlKey: true }).defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(document.body)
    expect(pressKey(key).defaultPrevented).toBe(true)
    await flushPromises()
    if (key === 'Escape') {
      expect(wrapper.find('.forum-modal').exists()).toBe(false)
      expect(document.activeElement).toBe(trigger.element)
    } else {
      expect(document.activeElement).toBe(wrapper.get('.forum-composer__header > button').element)
      expect(wrapper.find('.forum-modal').exists()).toBe(true)
    }
    expect(mocks.createPost).not.toHaveBeenCalled()
  })

  it('preserves an unpublished draft across cancellation and a different publish entry', async () => {
    const wrapper = await render()
    await open(wrapper)
    await wrapper.get('.forum-composer input').setValue('Draft title')
    const editor = wrapper.get('[contenteditable="true"]')
    editor.element.innerHTML = '<p>Unpublished draft</p>'
    await editor.trigger('input')
    await wrapper.get('.forum-composer__cancel').trigger('click')
    await flushPromises()
    const trigger = await open(wrapper, 2)
    expect(wrapper.get<HTMLInputElement>('.forum-composer input').element.value).toBe('Draft title')
    expect(wrapper.get('[contenteditable="true"]').text()).toBe('Unpublished draft')
    pressKey('Escape')
    await flushPromises()
    expect(document.activeElement).toBe(trigger.element)
    expect(mocks.createPost).not.toHaveBeenCalled()
  })

  it('keeps another overlay scroll lock and focus when the composer closes', async () => {
    const wrapper = await render()
    await open(wrapper)
    const other = document.createElement('button')
    other.textContent = 'Another dialog action'
    document.body.append(other)
    other.focus()
    setModalScrollLock(otherLock, true)
    await wrapper.get('.forum-composer__cancel').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(other)
    expect(document.body.classList.contains('modal-open')).toBe(true)
  })

  it('does not autofocus behind a dialog that opens before the queued focus callback', async () => {
    const wrapper = await render()
    wrapper.get<HTMLButtonElement>('.forum-hero__publish').element.click()
    const otherDialog = document.createElement('section')
    otherDialog.setAttribute('role', 'dialog')
    otherDialog.setAttribute('aria-modal', 'true')
    const otherInput = document.createElement('input')
    otherDialog.append(otherInput)
    document.body.append(otherDialog)
    otherInput.focus()
    await flushPromises()
    expect(document.activeElement).toBe(otherInput)
    const escape = pressKey('Escape')
    await flushPromises()
    expect(escape.defaultPrevented).toBe(false)
    expect(wrapper.find('.forum-modal').exists()).toBe(true)
  })

  it('releases scrolling on navigation without stealing focus from the next page', async () => {
    const wrapper = await render()
    await open(wrapper)
    wrapper.unmount()
    const nextPage = document.createElement('input')
    document.body.append(nextPage)
    nextPage.focus()
    await flushPromises()
    expect(document.activeElement).toBe(nextPage)
    expect(document.body.classList.contains('modal-open')).toBe(false)
  })

  it('retains the draft and modal after a failed publish, then preserves the successful payload and route', async () => {
    const wrapper = await render()
    await open(wrapper)
    await wrapper.get('.forum-composer input').setValue('  Release notes  ')
    const editor = wrapper.get('[contenteditable="true"]')
    editor.element.innerHTML = '<p>Original content</p>'
    await editor.trigger('input')
    mocks.createPost.mockRejectedValueOnce(new Error('Try again')).mockResolvedValueOnce({ id: 42 })
    await wrapper.get('.forum-composer').trigger('submit')
    await flushPromises()
    expect(wrapper.find('.forum-modal').exists()).toBe(true)
    expect(wrapper.get<HTMLInputElement>('.forum-composer input').element.value).toBe('  Release notes  ')
    expect(wrapper.get('[contenteditable="true"]').text()).toBe('Original content')
    expect(mocks.push).not.toHaveBeenCalled()
    await wrapper.get('.forum-composer').trigger('submit')
    await flushPromises()
    expect(mocks.createPost).toHaveBeenLastCalledWith({ category_id: 1, title: 'Release notes', content: '<p>Original content</p>' })
    expect(mocks.push).toHaveBeenCalledWith('/resource-center/posts/42')
    expect(wrapper.find('.forum-modal').exists()).toBe(false)
    expect(document.body.classList.contains('modal-open')).toBe(false)
  })
})
