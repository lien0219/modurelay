import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'

import AboutView from '../AboutView.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: {
    template: '<div data-testid="app-layout"><slot /></div>',
  },
}))

vi.mock('@/components/icons/Icon.vue', () => ({
  default: {
    props: ['name'],
    template: '<span data-testid="icon" :data-name="name" />',
  },
}))

const routerLinkStub = {
  props: ['to'],
  template: '<a :href="to"><slot /></a>',
}

const mountAboutView = () => mount(AboutView, { global: { stubs: { RouterLink: routerLinkStub } } })

enableAutoUnmount(afterEach)

describe('AboutView', () => {
  it('renders the enterprise overview and links support to the ticket center', () => {
    const wrapper = mountAboutView()

    expect(wrapper.get('[data-testid="about-page"]')).toBeTruthy()
    expect(wrapper.text()).toContain('about.title')
    expect(wrapper.text()).toContain('about.services.aiProduct.title')
    expect(wrapper.text()).toContain('about.services.knowledgeOrganization.title')
    expect(wrapper.text()).not.toContain('distilledResources')
    expect(wrapper.text()).toContain('about.industries.ecommerce')
    expect(wrapper.text()).toContain('about.ticketAction')
    expect(wrapper.get('a[href="/tickets"]').text()).toContain('about.ticketAction')
  })

  it('shows the ticket center as the only contact method', () => {
    const wrapper = mountAboutView()
    const contact = wrapper.get('.about-contact')

    expect(contact.get('a[href="/tickets"]').text()).toContain('about.ticketAction')
    expect(contact.find('a[href^="tel:"]').exists()).toBe(false)
    expect(contact.text()).not.toContain('about.phoneLabel')
    expect(contact.text()).not.toContain('about.wechatLabel')
    expect(contact.text()).not.toContain('13017739011')
  })
})
