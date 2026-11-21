import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import TotpSetupModal from '../TotpSetupModal.vue'
import TotpDisableDialog from '../TotpDisableDialog.vue'
import ProfilePasskeyCard from '../ProfilePasskeyCard.vue'
import ProfileSecurityDialog from '../ProfileSecurityDialog.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'

const mocks = vi.hoisted(() => ({
  showError: vi.fn(),
  showSuccess: vi.fn(),
  totpAPI: {
    getVerificationMethod: vi.fn(), sendVerifyCode: vi.fn(),
    initiateSetup: vi.fn(), enable: vi.fn(), disable: vi.fn()
  },
  passkeyAPI: {
    isSupported: vi.fn(), list: vi.fn(), register: vi.fn(), rename: vi.fn(), remove: vi.fn()
  }
}))
vi.mock('@/api', () => ({ totpAPI: mocks.totpAPI, passkeyAPI: mocks.passkeyAPI }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }) }))
vi.mock('qrcode', () => ({ default: { toDataURL: vi.fn().mockResolvedValue('data:image/png;base64,qr') } }))

const mounted: VueWrapper[] = []
const pressKey = (key: string, shiftKey = false) => document.activeElement?.dispatchEvent(
  new KeyboardEvent('keydown', { key, shiftKey, bubbles: true, cancelable: true })
)

beforeEach(() => {
  vi.resetAllMocks()
  mocks.totpAPI.getVerificationMethod.mockResolvedValue({ method: 'password' })
  mocks.passkeyAPI.isSupported.mockReturnValue(true)
  mocks.passkeyAPI.list.mockResolvedValue([{
    id: 1, name: 'My security key', created_at: '2026-11-17T00:00:00Z', backup: false
  }])
})

afterEach(() => {
  mounted.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
  document.body.classList.remove('modal-open')
})

describe.each([
  { name: 'TOTP setup', component: TotpSetupModal },
  { name: 'TOTP disable', component: TotpDisableDialog }
])('$name keyboard dialog', ({ component }) => {
  it('focuses the form, traps Tab, closes on Escape and restores the trigger', async () => {
    const Harness = defineComponent({
      components: { SecurityModal: component },
      setup: () => ({ open: ref(false) }),
      template: '<button data-testid="open" @click="open = true">Open</button><SecurityModal v-if="open" @close="open = false" />'
    })
    const wrapper = mount(Harness, { attachTo: document.body })
    mounted.push(wrapper)
    const trigger = wrapper.get('[data-testid="open"]')
    ;(trigger.element as HTMLButtonElement).focus()
    await trigger.trigger('click')
    await flushPromises()
    const input = wrapper.get('input[type="password"]').element as HTMLInputElement
    const cancel = wrapper.findAll('button').find((button) => button.text() === 'common.cancel')!.element
    expect(document.activeElement).toBe(input)
    expect(document.body.classList.contains('modal-open')).toBe(true)
    pressKey('Tab', true)
    expect(document.activeElement).toBe(cancel)
    pressKey('Tab')
    expect(document.activeElement).toBe(input)
    pressKey('Escape')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    expect(document.body.classList.contains('modal-open')).toBe(false)
  })
})

it('keeps passkey deletion keyboard-accessible while password verification stays required', async () => {
  const wrapper = mount(ProfilePasskeyCard, { props: { enabled: true }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  const trigger = wrapper.findAll('button').find((button) => button.text() === 'common.delete')!
  ;(trigger.element as HTMLButtonElement).focus()
  await trigger.trigger('click')
  await flushPromises()
  const input = wrapper.get('#passkey-delete-password')
  const submit = wrapper.get('[role="dialog"] button[type="submit"]')
  expect(document.activeElement).toBe(input.element)
  expect(submit.attributes('disabled')).toBeDefined()
  await input.setValue('current-password')
  expect(submit.attributes('disabled')).toBeUndefined()
  pressKey('Tab', true)
  expect(document.activeElement).toBe(submit.element)
  pressKey('Tab')
  expect(document.activeElement).toBe(input.element)
  pressKey('Escape')
  await flushPromises()
  expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  expect(document.activeElement).toBe(trigger.element)
  expect(document.body.classList.contains('modal-open')).toBe(false)
  expect(mocks.passkeyAPI.remove).not.toHaveBeenCalled()
})

function mountOverlappingDialogs() {
  const securityOpen = ref(false)
  const sharedOpen = ref(false)
  const Harness = defineComponent({
    components: { ProfileSecurityDialog, BaseDialog },
    setup: () => ({ securityOpen, sharedOpen }),
    template: `
      <button data-testid="open-security" @click="securityOpen = true">Open security</button>
      <ProfileSecurityDialog v-if="securityOpen" @close="securityOpen = false">
        <section role="dialog" aria-modal="true" aria-label="Security settings">
          <input data-testid="security-input" aria-label="Current password" />
          <button @click="sharedOpen = true">Open announcement</button>
        </section>
      </ProfileSecurityDialog>
      <BaseDialog :show="sharedOpen" title="Announcement" @close="sharedOpen = false">
        <button data-testid="announcement-action">Announcement action</button>
      </BaseDialog>
    `
  })
  const wrapper = mount(Harness, { attachTo: document.body })
  mounted.push(wrapper)
  return { wrapper, securityOpen, sharedOpen }
}

it('keeps the security scroll lock after a real BaseDialog closes', async () => {
  const { wrapper, securityOpen, sharedOpen } = mountOverlappingDialogs()
  await wrapper.get('[data-testid="open-security"]').trigger('click')
  await flushPromises()
  sharedOpen.value = true
  await flushPromises()
  sharedOpen.value = false
  await flushPromises()
  expect(wrapper.find('[aria-label="Security settings"]').exists()).toBe(true)
  expect(document.body.classList.contains('modal-open')).toBe(true)
  securityOpen.value = false
  await flushPromises()
  expect(document.body.classList.contains('modal-open')).toBe(false)
})

it('keeps focus in the covering BaseDialog when the security dialog unmounts', async () => {
  const { wrapper, securityOpen, sharedOpen } = mountOverlappingDialogs()
  const trigger = wrapper.get<HTMLButtonElement>('[data-testid="open-security"]')
  trigger.element.focus()
  await trigger.trigger('click')
  await flushPromises()
  sharedOpen.value = true
  await flushPromises()
  const coveringAction = document.querySelector<HTMLButtonElement>('[data-testid="announcement-action"]')!
  coveringAction.focus()
  securityOpen.value = false
  await flushPromises()
  expect(document.activeElement).toBe(coveringAction)
  expect(document.body.classList.contains('modal-open')).toBe(true)
  sharedOpen.value = false
  await flushPromises()
  expect(document.body.classList.contains('modal-open')).toBe(false)
})

it('hands focus to the remaining BaseDialog when a focused security form is removed', async () => {
  const { wrapper, securityOpen, sharedOpen } = mountOverlappingDialogs()
  await wrapper.get('[data-testid="open-security"]').trigger('click')
  await flushPromises()
  sharedOpen.value = true
  await flushPromises()
  wrapper.get<HTMLInputElement>('[data-testid="security-input"]').element.focus()
  securityOpen.value = false
  await flushPromises()
  expect(document.querySelector('.modal-overlay')?.contains(document.activeElement)).toBe(true)
  expect(document.body.classList.contains('modal-open')).toBe(true)
})

it.each([
  { name: 'composition flag', isComposing: true, keyCode: 0 },
  { name: 'legacy IME key code', isComposing: false, keyCode: 229 }
])('retains TOTP input when Escape dismisses an IME candidate ($name)', async ({ isComposing, keyCode }) => {
  const wrapper = mount(TotpSetupModal, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  const input = wrapper.get<HTMLInputElement>('input[type="password"]')
  await input.setValue('draft-password')
  input.element.dispatchEvent(new KeyboardEvent('keydown', {
    key: 'Escape', bubbles: true, cancelable: true, isComposing, keyCode
  }))
  await flushPromises()
  expect(wrapper.emitted('close')).toBeUndefined()
  expect(input.element.value).toBe('draft-password')
  expect(document.activeElement).toBe(input.element)
  pressKey('Escape')
  await flushPromises()
  expect(wrapper.emitted('close')).toHaveLength(1)
})

it.each([
  { name: 'composition flag', isComposing: true, keyCode: 0 },
  { name: 'legacy IME key code', isComposing: false, keyCode: 229 }
])('keeps both overlapping dialogs open during IME Escape ($name)', async ({ isComposing, keyCode }) => {
  const { wrapper, sharedOpen } = mountOverlappingDialogs()
  await wrapper.get('[data-testid="open-security"]').trigger('click')
  await flushPromises()
  sharedOpen.value = true
  await flushPromises()
  document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', {
    key: 'Escape', bubbles: true, cancelable: true, isComposing, keyCode
  }))
  await flushPromises()
  expect(wrapper.find('[aria-label="Security settings"]').exists()).toBe(true)
  expect(wrapper.getComponent(BaseDialog).props('show')).toBe(true)
  expect(wrapper.getComponent(BaseDialog).emitted('close')).toBeUndefined()
  pressKey('Escape')
  await flushPromises()
  expect(wrapper.getComponent(BaseDialog).props('show')).toBe(false)
  expect(wrapper.find('[aria-label="Security settings"]').exists()).toBe(true)
  expect(document.body.classList.contains('modal-open')).toBe(true)
})
