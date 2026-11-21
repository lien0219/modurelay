import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { h, nextTick } from 'vue'
import BaseDialog from '../BaseDialog.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

describe('BaseDialog', () => {
  afterEach(() => {
    document.body.innerHTML = ''
    document.body.classList.remove('modal-open')
  })

  it('resets body scroll position when reopened', async () => {
    const wrapper = mount(BaseDialog, {
      attachTo: document.body,
      props: { show: false, title: 'Details' },
      slots: { default: '<div style="height: 2000px">content</div>' },
      global: { stubs: { Icon: true } }
    })

    await wrapper.setProps({ show: true })
    await nextTick()
    const body = document.body.querySelector<HTMLElement>('.modal-body')
    expect(body).not.toBeNull()
    body!.scrollTop = 480

    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await nextTick()

    expect(document.body.querySelector<HTMLElement>('.modal-body')?.scrollTop).toBe(0)
    wrapper.unmount()
  })

  it('uses stable surfaces for the viewport scrim and scrollable panel', async () => {
    const wrapper = mount(BaseDialog, {
      attachTo: document.body,
      props: { show: true, title: 'Details' },
      slots: { default: '<div>content</div>' },
      global: { stubs: { Icon: true } }
    })

    await nextTick()

    expect(document.body.querySelector('.modal-overlay')?.classList).toContain('viewport-scrim')
    expect(document.body.querySelector('.modal-content')?.classList).not.toContain('glass-panel')
    wrapper.unmount()
  })

  it('renders a custom header with the dialog accessible title id', async () => {
    const wrapper = mount(BaseDialog, {
      attachTo: document.body,
      props: { show: true, title: 'Fallback title' },
      slots: {
        header: ({ titleId }: { titleId: string }) =>
          h('h2', { id: titleId }, 'Custom dialog heading')
      },
      global: { stubs: { Icon: true } }
    })

    await nextTick()

    const dialog = document.body.querySelector<HTMLElement>('[role="dialog"]')
    const heading = document.body.querySelector<HTMLElement>('[id^="modal-title-"]')
    expect(dialog?.textContent).toContain('Custom dialog heading')
    expect(dialog?.getAttribute('aria-labelledby')).toBe(heading?.id)

    wrapper.unmount()
  })

  it('teleports into an explicit target when one is provided', async () => {
    const target = document.createElement('div')
    target.id = 'dialog-theme-root'
    document.body.append(target)

    const wrapper = mount(BaseDialog, {
      props: { show: true, title: 'Details', teleportTarget: '#dialog-theme-root' },
      global: { stubs: { Icon: true } }
    })

    await nextTick()

    expect(target.querySelector('[role="dialog"]')).not.toBeNull()
    wrapper.unmount()
    target.remove()
  })

  it('marks an explicitly permitted public overlay with its allowlisted class', async () => {
    const wrapper = mount(BaseDialog, {
      attachTo: document.body,
      props: {
        show: true,
        title: 'Details',
        overlayClass: 'home-responsibility-dialog-overlay'
      },
      global: { stubs: { Icon: true } }
    })

    await nextTick()

    expect(document.body.querySelector('.home-responsibility-dialog-overlay')).not.toBeNull()
    wrapper.unmount()
  })
})
