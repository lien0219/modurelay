import { afterEach, describe, expect, it } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import AuthAccessVisual from '../AuthAccessVisual.vue'

enableAutoUnmount(afterEach)

describe('AuthAccessVisual', () => {
  it('keeps the brand readable without making text part of the circular logo layout', () => {
    const name = 'ModuRelay'
    const wrapper = mount(AuthAccessVisual, {
      props: { name, logo: '/logo.svg', coreLabel: '路由核心' }
    })

    expect(wrapper.get('.auth-access-core img').attributes('src')).toBe('/logo.svg')
    expect(wrapper.get('.auth-access-core').text()).toBe('')
    expect(wrapper.get('.auth-access-caption').text()).toContain(name)
    expect(wrapper.get('.auth-access-caption').text()).toContain('路由核心')
    expect(wrapper.get('.auth-access-caption').text()).toContain('API')
    expect(wrapper.findAll('.auth-access-node').map(node => node.text())).toEqual(['GPT', 'CL', 'GE', 'DS'])
  })

  it('preserves custom brand and translated caption updates in the shared login and register visual', async () => {
    const wrapper = mount(AuthAccessVisual, {
      props: { name: 'ModuRelay', logo: '/logo.svg', coreLabel: '路由核心' }
    })
    const name = 'A custom relay workspace with a longer display name'
    await wrapper.setProps({ name, logo: '/custom-logo.svg', coreLabel: 'Routing core' })

    expect(wrapper.get('.auth-access-caption').text()).toContain(name)
    expect(wrapper.get('.auth-access-caption').text()).toContain('Routing core')
    expect(wrapper.get('.auth-access-core img').attributes('src')).toBe('/custom-logo.svg')
    expect(wrapper.get('.auth-access-visual').attributes('aria-hidden')).toBe('true')
  })
})
