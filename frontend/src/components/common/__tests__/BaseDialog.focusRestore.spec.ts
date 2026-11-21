import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, nextTick, onMounted, ref } from 'vue'
import BaseDialog from '../BaseDialog.vue'

const mounted: VueWrapper[] = []

afterEach(() => {
  mounted.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
  document.body.classList.remove('modal-open')
})

function mountHost(unmountOnClose: boolean) {
  const open = ref(false)
  const Host = defineComponent({
    components: { BaseDialog },
    setup: () => ({ open }),
    template: `
      <button data-testid="trigger" @click="open = true">Open details</button>
      <button data-testid="outside">Other task</button>
      <BaseDialog ${unmountOnClose ? 'v-if="open"' : ''} :show="open" title="Details" @close="open = false">
        <input aria-label="Details" />
      </BaseDialog>
    `
  })
  const wrapper = mount(Host, { attachTo: document.body })
  mounted.push(wrapper)
  return { wrapper, open }
}

describe.each([false, true])('BaseDialog focus return (v-if=%s)', unmountOnClose => {
  it('restores the connected trigger after closing and releases its scroll lock', async () => {
    const { wrapper, open } = mountHost(unmountOnClose)
    const trigger = wrapper.get<HTMLButtonElement>('[data-testid="trigger"]')
    trigger.element.focus()
    await trigger.trigger('click')
    await flushPromises()
    expect(document.querySelector('.modal-content')?.contains(document.activeElement)).toBe(true)
    open.value = false
    await flushPromises()
    expect(document.activeElement).toBe(trigger.element)
    expect(document.body.classList.contains('modal-open')).toBe(false)
  })

  it('preserves an intentional focus move outside the closing dialog', async () => {
    const { wrapper, open } = mountHost(unmountOnClose)
    const trigger = wrapper.get<HTMLButtonElement>('[data-testid="trigger"]')
    trigger.element.focus()
    await trigger.trigger('click')
    await flushPromises()
    const outside = wrapper.get<HTMLButtonElement>('[data-testid="outside"]')
    outside.element.focus()
    open.value = false
    await flushPromises()
    expect(document.activeElement).toBe(outside.element)
  })
})

function mountStack() {
  const lowerOpen = ref(false)
  const upperOpen = ref(false)
  const Host = defineComponent({
    components: { BaseDialog },
    setup: () => ({ lowerOpen, upperOpen }),
    template: `
      <button data-testid="page-trigger" @click="lowerOpen = true">Open details</button>
      <BaseDialog v-if="lowerOpen" :show="true" title="Details">
        <button data-testid="nested-trigger" @click="upperOpen = true">Open confirmation</button>
      </BaseDialog>
      <BaseDialog v-if="upperOpen" :show="true" title="Confirmation">
        <button data-testid="upper-action">Confirm later</button>
      </BaseDialog>
    `
  })
  const wrapper = mount(Host, { attachTo: document.body })
  mounted.push(wrapper)
  return { wrapper, lowerOpen, upperOpen }
}

it('does not move focus out of a covering dialog when the lower dialog unmounts', async () => {
  const { wrapper, lowerOpen } = mountStack()
  const pageTrigger = wrapper.get<HTMLButtonElement>('[data-testid="page-trigger"]')
  pageTrigger.element.focus()
  await pageTrigger.trigger('click')
  await flushPromises()
  const nested = document.querySelector<HTMLButtonElement>('[data-testid="nested-trigger"]')!
  nested.focus()
  nested.click()
  await flushPromises()
  const upperAction = document.querySelector<HTMLButtonElement>('[data-testid="upper-action"]')!
  upperAction.focus()
  lowerOpen.value = false
  await flushPromises()
  expect(document.activeElement).toBe(upperAction)
  expect(document.body.classList.contains('modal-open')).toBe(true)
})

it('returns focus to the lower dialog trigger when the covering dialog unmounts', async () => {
  const { wrapper, upperOpen } = mountStack()
  const pageTrigger = wrapper.get<HTMLButtonElement>('[data-testid="page-trigger"]')
  pageTrigger.element.focus()
  await pageTrigger.trigger('click')
  await flushPromises()
  const nested = document.querySelector<HTMLButtonElement>('[data-testid="nested-trigger"]')!
  nested.focus()
  nested.click()
  await flushPromises()
  upperOpen.value = false
  await flushPromises()
  expect(document.activeElement).toBe(nested)
  expect(document.body.classList.contains('modal-open')).toBe(true)
})

it('hands focus to the remaining dialog if the removed lower dialog still held it', async () => {
  const { wrapper, lowerOpen } = mountStack()
  const pageTrigger = wrapper.get<HTMLButtonElement>('[data-testid="page-trigger"]')
  pageTrigger.element.focus()
  await pageTrigger.trigger('click')
  await flushPromises()
  const nested = document.querySelector<HTMLButtonElement>('[data-testid="nested-trigger"]')!
  nested.focus()
  nested.click()
  await flushPromises()
  nested.focus()
  lowerOpen.value = false
  await flushPromises()
  const upperAction = document.querySelector<HTMLElement>('[data-testid="upper-action"]')!
  expect(upperAction.closest('.modal-content')?.contains(document.activeElement)).toBe(true)
  expect(document.body.classList.contains('modal-open')).toBe(true)
})

it('does not focus a detached trigger when the dialog closes', async () => {
  const { wrapper, open } = mountHost(true)
  const trigger = wrapper.get<HTMLButtonElement>('[data-testid="trigger"]')
  trigger.element.focus()
  await trigger.trigger('click')
  await flushPromises()
  trigger.element.remove()
  open.value = false
  await flushPromises()
  expect(document.activeElement).toBe(document.body)
  expect(document.body.classList.contains('modal-open')).toBe(false)
})

it('leaves a newly focused page control alone when the dialog and its trigger are removed together', async () => {
  const { wrapper } = mountHost(true)
  const trigger = wrapper.get<HTMLButtonElement>('[data-testid="trigger"]')
  trigger.element.focus()
  await trigger.trigger('click')
  await flushPromises()
  const replacement = document.createElement('button')
  replacement.textContent = 'New page'
  document.body.append(replacement)
  wrapper.unmount()
  replacement.focus()
  await flushPromises()
  expect(document.activeElement).toBe(replacement)
  expect(document.body.classList.contains('modal-open')).toBe(false)
})

it('does not focus the opening lower dialog after a covering dialog has mounted', async () => {
  const upperOpen = ref(false)
  const OpenCover = defineComponent({
    setup() {
      onMounted(() => { upperOpen.value = true })
      return () => null
    }
  })
  const Host = defineComponent({
    components: { BaseDialog, OpenCover },
    setup: () => ({ upperOpen }),
    template: `
      <BaseDialog :show="true" title="Lower"><OpenCover /></BaseDialog>
      <BaseDialog v-if="upperOpen" :show="true" title="Covering"><button>Upper action</button></BaseDialog>
    `
  })
  const focused: string[] = []
  const recordFocus = (event: FocusEvent) => {
    const element = event.target as HTMLElement
    const overlay = element.closest('[role="dialog"]')
    if (overlay) focused.push(overlay.getAttribute('aria-labelledby') ?? '')
  }
  document.addEventListener('focusin', recordFocus)
  try {
    const wrapper = mount(Host, { attachTo: document.body })
    mounted.push(wrapper)
    await flushPromises()
    const overlays = Array.from(document.querySelectorAll<HTMLElement>('[role="dialog"]'))
    expect(overlays).toHaveLength(2)
    expect(focused).not.toContain(overlays[0].getAttribute('aria-labelledby'))
    expect(overlays[1].contains(document.activeElement)).toBe(true)
  } finally {
    document.removeEventListener('focusin', recordFocus)
  }
})

it('does not let a pending open focus a dialog closed during mount', async () => {
  const open = ref(true)
  const CloseOnMount = defineComponent({
    setup() {
      onMounted(() => { open.value = false })
      return () => null
    }
  })
  const Host = defineComponent({
    components: { BaseDialog, CloseOnMount },
    setup: () => ({ open }),
    template: '<button data-testid="stable">Stable task</button><BaseDialog :show="open" title="Transient"><CloseOnMount /></BaseDialog>'
  })
  const focusedDialogs: HTMLElement[] = []
  const recordFocus = (event: FocusEvent) => {
    const target = event.target as HTMLElement
    if (target.closest('[role="dialog"]')) focusedDialogs.push(target)
  }
  document.addEventListener('focusin', recordFocus)
  try {
    const wrapper = mount(Host, { attachTo: document.body })
    mounted.push(wrapper)
    await nextTick()
    await flushPromises()
    expect(open.value).toBe(false)
    expect(focusedDialogs).toHaveLength(0)
  } finally {
    document.removeEventListener('focusin', recordFocus)
  }
})
