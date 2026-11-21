import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'

import HomeView from '../HomeView.vue'

const { appStore, authStore, localeState } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    backendModeEnabled: false,
    fetchPublicSettings: vi.fn()
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn()
  },
  localeState: { value: 'en' as 'en' | 'zh' }
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key, locale: localeState })
  }
})

enableAutoUnmount(afterEach)

function mockMatchMedia(matches = false) {
  vi.spyOn(window, 'matchMedia').mockReturnValue({
    matches,
    media: '(prefers-reduced-motion: reduce)',
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(() => true)
  } as unknown as MediaQueryList)
}

function mountHome(settings: Record<string, unknown> = {}, attachTo?: Element) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings
  }

  return mount(HomeView, {
    attachTo,
    global: {
      stubs: {
        HomeAmbientField: true,
        HomeModelSpectrum: { props: ['locale'], template: '<div data-testid="home-model-spectrum" />' },
        HomeUsagePlans: { props: ['locale'], template: '<div data-testid="home-usage-plans" />' },
        HomeProcurement: { props: ['locale'], template: '<div data-testid="home-procurement" />' },
        RouterLink: RouterLinkStub,
        LocaleSwitcher: {
          props: ['placement'],
          template: '<div data-testid="locale-switcher" :data-placement="placement" />'
        },
        Icon: { template: '<span data-testid="icon" />' }
      }
    }
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.get('[data-testid="compact-home"]').findComponent(RouterLinkStub).props('to')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.props('to') === '/model-plaza')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(() => {
    localeState.value = 'en'
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    appStore.backendModeEnabled = false
    localStorage.clear()
    window.history.replaceState({}, '', '/home')
    mockMatchMedia()
    vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>'
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home '
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('.home-page').exists()).toBe(true)
  })

  it('owns the viewport particle layer outside the hero clipping boundary', () => {
    const wrapper = mountHome()
    const particles = wrapper.get('home-ambient-field-stub')
    expect(particles.element.parentElement).toBe(wrapper.get('.prism-home').element)
    expect(wrapper.get('.prism-hero-stage').find('home-ambient-field-stub').exists()).toBe(false)
  })

  it.each([
    { compact_home_enabled: true },
    { home_content: '<section>Custom home</section>' },
    { home_content: 'https://example.com/home' }
  ])('keeps homepage particle and showcase effects out of other home modes: %j', (settings) => {
    const wrapper = mountHome(settings)
    expect(wrapper.find('home-ambient-field-stub').exists()).toBe(false)
    expect(wrapper.find('.prism-canvas-preview').exists()).toBe(false)
    expect(wrapper.find('.home-integration-demo').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-model-spectrum"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-usage-plans"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-procurement"]').exists()).toBe(false)
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it('links authenticated users to their dashboard', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/dashboard')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('keeps model plaza shortcuts out of the official homepage', () => {
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('hides the model plaza link when the feature is disabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('renders all original sections in a normally scrolling homepage', () => {
    const wrapper = mountHome({ canvas_enabled: true })
    expect(wrapper.get('.home-page.prism-home').exists()).toBe(true)
    expect(
      wrapper.findAll('[data-home-section]').map((section) => section.attributes('id'))
    ).toEqual(['home', 'models', 'about', 'canvas', 'relay', 'plans', 'enterprise', 'contact'])
    for (const section of wrapper.findAll('[data-home-section]')) {
      expect(section.attributes('inert')).toBeUndefined()
      expect(section.attributes('aria-hidden')).not.toBe('true')
    }
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-hero-scene"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-ambient-effects"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="home-model-spectrum"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="home-usage-plans"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="home-procurement"]').exists()).toBe(true)
    for (const text of [
      'From AI capability to digital products',
      'AI knowledge organization',
      'Custom enterprise SaaS',
      'Cross-border'
    ]) {
      expect(wrapper.get('#about').text()).toContain(text)
    }
    expect(wrapper.findComponent('.prism-canvas-cta').props('to')).toBe('/canvas')
    expect(
      wrapper.get('.prism-footer [data-testid="locale-switcher"]').attributes('data-placement')
    ).toBe('top-end')
  })

  it('shows service boundaries and opens the fixed responsibility details in a modal', async () => {
    localeState.value = 'zh'
    const wrapper = mountHome()
    const section = wrapper.get('[data-testid="home-service-responsibility"]')

    expect(section.findAll('[data-responsibility-item]')).toHaveLength(4)
    expect(section.text()).toContain('不向中国大陆及平台列明的受限地区提供服务')

    await section.get('[data-testid="home-responsibility-details"]').trigger('click')

    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain(
      '服务提供方政策与可用性'
    )
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain(
      '本说明仅作概述。平台服务及相关模型的使用还须遵守适用法律'
    )
  })

  it('retains the complete Chinese introduction, service directory and product descriptions', () => {
    localeState.value = 'zh'
    const wrapper = mountHome({ canvas_enabled: true })
    expect(wrapper.findAll('.prism-hero-tagline span').map((line) => line.text())).toEqual([
      '企业 AI 采购、接入与治理',
      '由一个平台统一承载'
    ])
    expect(wrapper.get('.prism-hero-copy .prism-description').text()).toBe(
      '已为 10+ 企业提供 AI 服务与采购支持，集中管理模型接入、智能路由、成本与用量审计，构建可靠、可控、可扩展的 AI 服务基础'
    )
    expect(wrapper.get('#about .prism-description').text()).toBe(
      '提供产品定义、工程研发与持续运营服务，将 AI、业务自动化与数字产品融入生产流程，支持新产品从 0 到 1 落地及现有系统升级，以可交付、可扩展、可治理为标准'
    )
    expect(wrapper.findAll('.prism-service-panel li').map((item) => item.text())).toEqual([
      'AI 产品开发',
      'AI 自动化产品',
      'AI 提效产品',
      'AI 工作流',
      'AI 知识整理服务',
      'Token 资产管理',
      '企业 SaaS 软件定制',
      '企业知识库搭建',
      '软件定制',
      'App 与小程序定制',
      '游戏开发'
    ])
    expect(wrapper.findAll('.prism-industries li').map((item) => item.text())).toEqual([
      'AI',
      '电商',
      '直播',
      '元宇宙',
      '互联网',
      '教育',
      '跨境',
      '支付'
    ])
    expect(wrapper.get('#canvas .prism-description').text()).toBe(
      '集中管理提示词、参考素材与生成结果，连接图像和视频工作流，持续保留创作上下文'
    )
    expect(wrapper.get('#relay .prism-description').text()).toBe(
      '沿用现有 SDK 与请求结构，通过已配置的策略分配模型线路，统一记录调用与用量'
    )
    expect(wrapper.get('#contact .prism-description').text()).toBe(
      '创建密钥、选择模型，在同一平台开展创作并管理 API 调用'
    )
    expect(wrapper.get('.prism-footer').text()).toContain('RELAY SYSTEMS')
  })

  it('leaves scrolling and keyboard defaults available without locking the document', async () => {
    const wrapper = mountHome()
    await wrapper.vm.$nextTick()
    const wheel = new WheelEvent('wheel', { deltaY: 100, cancelable: true })
    wrapper.element.dispatchEvent(wheel)
    const key = new KeyboardEvent('keydown', { key: 'End', cancelable: true })
    window.dispatchEvent(key)
    expect(wheel.defaultPrevented).toBe(false)
    expect(key.defaultPrevented).toBe(false)
    expect(document.documentElement.style.overflow).not.toBe('hidden')
    expect(wrapper.get('.prism-nav a[href="#about"]').text()).toBe('Services')
  })

  it('preserves configured branding, endpoint and authenticated destinations', () => {
    authStore.isAuthenticated = true
    const wrapper = mountHome({
      api_base_url: 'https://relay.example.com/',
      model_plaza_enabled: true,
      canvas_enabled: true
    })
    expect(wrapper.get('.prism-hero-copy h1').text()).toBe(
      'Source, connect and govern enterprise AI on one platform'
    )
    expect(wrapper.get('.prism-hero-brand').text()).toBe('Test site')
    expect(wrapper.get('.prism-header .prism-brand strong').text()).toBe('Test site')
    expect(wrapper.get('.prism-hero-eyebrow').text()).toBe(
      'Enterprise AI aggregation and procurement'
    )
    expect(wrapper.get('.prism-endpoint').text()).toContain('https://relay.example.com/v1')
    expect(wrapper.findComponent('.prism-login-link').props('to')).toBe('/dashboard')
    expect(wrapper.findComponent('.prism-hero-primary').props('to')).toBe('/dashboard')
    expect(wrapper.get('.prism-hero-secondary').attributes('href')).toBe('#canvas')
    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('prioritizes product navigation and keeps quick start available without a configured docs URL', () => {
    const wrapper = mountHome({
      canvas_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false
    })
    const navigation = wrapper.get('.prism-nav')
    expect(navigation.findAll('a').map((link) => link.text())).toEqual([
      'Models',
      'Services',
      'Infinite canvas',
      'AI Gateway',
      'Usage plans',
      'Procurement',
      'View quick start'
    ])
    expect(navigation.findAllComponents(RouterLinkStub).map((link) => link.props('to'))).toEqual([
      '/quick-start'
    ])
  })

  it('expands the mobile navigation and closes it after a section link is selected', async () => {
    const wrapper = mountHome({ canvas_enabled: true })
    const toggle = wrapper.get('[data-testid="home-menu-toggle"]')
    const navigation = wrapper.get('#home-navigation')
    const header = wrapper.get('.prism-header')
    expect(toggle.attributes('aria-controls')).toBe('home-navigation')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(navigation.classes()).not.toContain('is-open')

    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(navigation.classes()).toContain('is-open')
    expect(header.classes()).toContain('is-menu-open')

    await navigation.get('a[href="#about"]').trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(navigation.classes()).not.toContain('is-open')
    expect(header.classes()).not.toContain('is-menu-open')
  })

  it.each([false, true])('keeps the model showcase focused and usage plans in place: %s', (enabled) => {
    const wrapper = mountHome({ model_plaza_enabled: enabled, plan_catalog_enabled: enabled })
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/model-plaza')).toBe(false)
    expect(wrapper.getComponent('[data-testid="home-model-spectrum"]').props()).toEqual({ locale: 'en' })
    expect(wrapper.getComponent('[data-testid="home-usage-plans"]').props()).toEqual({ locale: 'en' })
  })

  it('keeps restricted model catalog access hidden and business demos local', () => {
    const wrapper = mountHome({
      model_plaza_enabled: true, model_plaza_require_auth: true,
      telegram_support_username: 'business_team', payment_enabled: true, purchase_subscription_enabled: false
    })
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/model-plaza')).toBe(false)
    expect(wrapper.getComponent('[data-testid="home-model-spectrum"]').props()).toEqual({ locale: 'en' })
    expect(wrapper.getComponent('[data-testid="home-usage-plans"]').props()).toEqual({ locale: 'en' })
    expect(wrapper.getComponent('[data-testid="home-procurement"]').props()).toEqual({ locale: 'en' })
  })

  it('does not wire payment shortcuts into the procurement demo', () => {
    const wrapper = mountHome({ payment_enabled: true, purchase_subscription_enabled: true })
    expect(wrapper.getComponent('[data-testid="home-procurement"]').props()).toEqual({ locale: 'en' })
  })

  it('returns keyboard focus to the menu control when Escape closes navigation', async () => {
    const host = document.createElement('div')
    document.body.append(host)
    const wrapper = mountHome({}, host)
    try {
      const toggle = wrapper.get('[data-testid="home-menu-toggle"]')
      await toggle.trigger('click')
      expect(document.activeElement).toBe(wrapper.get('.prism-nav a').element)
      const link = wrapper.get<HTMLAnchorElement>('.prism-nav a[href="#relay"]')
      link.element.focus()
      expect(document.activeElement).toBe(link.element)

      await link.trigger('keydown', { key: 'Escape' })
      expect(toggle.attributes('aria-expanded')).toBe('false')
      expect(document.activeElement).toBe(toggle.element)
    } finally {
      wrapper.unmount()
      host.remove()
    }
  })

  it('keeps the header visible while linking its collapse, section navigation and reading progress to scroll', async () => {
    let scrollY = 0
    let frameId = 0
    let frameTime = 0
    const originalScrollY = Object.getOwnPropertyDescriptor(window, 'scrollY')!
    const originalInnerHeight = Object.getOwnPropertyDescriptor(window, 'innerHeight')!
    const frames = new Map<number, FrameRequestCallback>()
    Object.defineProperty(window, 'scrollY', { configurable: true, get: () => scrollY })
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 1000 })
    vi.spyOn(document.documentElement, 'scrollHeight', 'get').mockReturnValue(4600)
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
      frames.set(++frameId, callback)
      return frameId
    })
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => {
      frames.delete(id)
    })
    const flushFrame = async (elapsed = 16) => {
      frameTime += elapsed
      const callbacks = [...frames.values()]
      frames.clear()
      callbacks.forEach((callback) => callback(frameTime))
      await wrapper.vm.$nextTick()
    }
    const scrollTo = async (position: number) => {
      scrollY = position
      window.dispatchEvent(new Event('scroll'))
      await flushFrame()
    }
    const wrapper = mountHome({ canvas_enabled: true })
    try {
      wrapper.findAll('[data-home-section]').forEach((section, index) => {
        vi.spyOn(section.element, 'getBoundingClientRect').mockImplementation(() => ({
          top: index * 900 - scrollY,
          bottom: (index + 1) * 900 - scrollY,
          height: 900,
          left: 0,
          right: 1200,
          width: 1200,
          x: 0,
          y: index * 900 - scrollY,
          toJSON: () => ({})
        }))
      })
      await flushFrame()
      const header = wrapper.get<HTMLElement>('.prism-header')
      const about = wrapper.get('.prism-nav a[href="#about"]')
      const canvas = wrapper.get('.prism-nav a[href="#canvas"]')
      const progress = wrapper.get<HTMLElement>('.prism-reading-track > span')
      expect(header.classes()).not.toContain('is-compact')
      expect(header.classes()).not.toContain('is-hidden')
      expect(header.element.style.getPropertyValue('--nav-collapse')).toBe('0')
      expect(about.attributes('aria-current')).toBeUndefined()
      expect(progress.element.style.transform).toBe('scaleX(0)')

      await scrollTo(80)
      expect(header.classes()).toContain('is-compact')
      expect(header.classes()).not.toContain('is-hidden')
      expect(header.element.style.getPropertyValue('--nav-collapse')).toBe('0')
      await flushFrame(280)
      const halfScrollTransition = Number(header.element.style.getPropertyValue('--nav-collapse'))
      expect(halfScrollTransition).toBeGreaterThan(0)
      expect(halfScrollTransition).toBeLessThan(0.5)
      await flushFrame(280)
      expect(header.element.style.getPropertyValue('--nav-collapse')).toBe('0.5')

      await scrollTo(1500)
      expect(header.classes()).toContain('is-compact')
      expect(header.classes()).not.toContain('is-hidden')
      expect(header.element.style.getPropertyValue('--nav-collapse')).toBe('0.5')
      await flushFrame(280)
      const fullScrollTransition = Number(header.element.style.getPropertyValue('--nav-collapse'))
      expect(fullScrollTransition).toBeGreaterThan(0.5)
      expect(fullScrollTransition).toBeLessThan(1)
      await flushFrame(280)
      expect(header.element.style.getPropertyValue('--nav-collapse')).toBe('1')
      expect(about.attributes('aria-current')).toBe('location')
      expect(canvas.attributes('aria-current')).toBeUndefined()
      expect(progress.element.style.transform).toBe('scaleX(' + 1500 / 3600 + ')')

      await header.trigger('focusin')
      expect(header.classes()).not.toContain('is-hidden')
      expect(window.scrollY).toBe(1500)

      await scrollTo(2700)
      expect(header.classes()).not.toContain('is-hidden')
      expect(about.attributes('aria-current')).toBeUndefined()
      expect(canvas.attributes('aria-current')).toBe('location')
      expect(progress.element.style.transform).toBe('scaleX(0.75)')

      await scrollTo(2680)
      expect(header.classes()).not.toContain('is-hidden')

      const toggle = wrapper.get('[data-testid="home-menu-toggle"]')
      await toggle.trigger('click')
      await scrollTo(2200)
      expect(toggle.attributes('aria-expanded')).toBe('true')
      expect(header.classes()).toContain('is-menu-open')
      expect(header.classes()).not.toContain('is-hidden')

      await toggle.trigger('click')
      await scrollTo(40)
      expect(header.classes()).not.toContain('is-hidden')
      expect(header.classes()).toContain('is-compact')
      await flushFrame(280)
      const expanding = Number(header.element.style.getPropertyValue('--nav-collapse'))
      expect(expanding).toBeGreaterThan(0.25)
      expect(expanding).toBeLessThan(1)
      await flushFrame(280)
      expect(header.element.style.getPropertyValue('--nav-collapse')).toBe('0.25')
      await scrollTo(32)
      expect(header.classes()).not.toContain('is-compact')
      await flushFrame(560)
      await scrollTo(0)
      expect(Number(header.element.style.getPropertyValue('--nav-collapse'))).toBeGreaterThan(0)
      await flushFrame(560)
      expect(header.element.style.getPropertyValue('--nav-collapse')).toBe('0')
    } finally {
      wrapper.unmount()
      Object.defineProperty(window, 'scrollY', originalScrollY)
      Object.defineProperty(window, 'innerHeight', originalInnerHeight)
    }
  })

  it('waits for the asynchronous sections before restoring a cold-start fragment', async () => {
    // Settle prior anchor clicks before establishing the direct-entry URL.
    await vi.dynamicImportSettled()
    await flushPromises()
    window.history.replaceState({}, '', '/home#plans')
    const frames: FrameRequestCallback[] = []
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
      frames.push(callback)
      return frames.length
    })
    const wrapper = mountHome()
    const scroll = vi.fn()
    Object.defineProperty(wrapper.get('#plans').element, 'scrollIntoView', { value: scroll })

    frames.splice(0).forEach((callback) => callback(0))
    expect(scroll).not.toHaveBeenCalled()

    await vi.dynamicImportSettled()
    await flushPromises()
    frames.splice(0).forEach((callback) => callback(0))
    expect(scroll).toHaveBeenCalledWith({ block: 'start', behavior: 'instant' })
  })

  it.each(['canvas', 'models', 'plans', 'enterprise'])('positions the direct %s section URL after the homepage mounts', async (id) => {
    window.history.replaceState({}, '', '/home#' + id)
    const frames: FrameRequestCallback[] = []
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
      frames.push(callback)
      return frames.length
    })
    const wrapper = mountHome({ canvas_enabled: true })
    const scroll = vi.fn()
    Object.defineProperty(wrapper.get('#' + id).element, 'scrollIntoView', { value: scroll })
    await vi.dynamicImportSettled()
    await flushPromises()
    frames.splice(0).forEach((callback) => callback(0))
    expect(scroll).toHaveBeenCalledWith({ block: 'start', behavior: 'instant' })
  })

  it('restores only the latest fragment when hashes change while sections load', async () => {
    window.history.replaceState({}, '', '/home#plans')
    const frames = new Map<number, FrameRequestCallback>()
    let frameId = 0
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
      frames.set(++frameId, callback)
      return frameId
    })
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => { frames.delete(id) })
    const wrapper = mountHome()
    const plansScroll = vi.fn()
    const enterpriseScroll = vi.fn()
    const modelsScroll = vi.fn()
    Object.defineProperty(wrapper.get('#plans').element, 'scrollIntoView', { value: plansScroll })
    Object.defineProperty(wrapper.get('#enterprise').element, 'scrollIntoView', { value: enterpriseScroll })
    Object.defineProperty(wrapper.get('#models').element, 'scrollIntoView', { value: modelsScroll })

    for (const id of ['enterprise', 'models']) {
      window.history.replaceState({}, '', '/home#' + id)
      window.dispatchEvent(new HashChangeEvent('hashchange'))
    }
    await vi.dynamicImportSettled()
    await flushPromises()
    const callbacks = [...frames.values()]
    frames.clear()
    callbacks.forEach((callback) => callback(0))

    expect(plansScroll).not.toHaveBeenCalled()
    expect(enterpriseScroll).not.toHaveBeenCalled()
    expect(modelsScroll).toHaveBeenCalledOnce()
    expect(modelsScroll).toHaveBeenCalledWith({ block: 'start', behavior: 'smooth' })
  })

  it('does not schedule a late fragment restore after the homepage unmounts', async () => {
    window.history.replaceState({}, '', '/home#plans')
    const requestFrame = vi.spyOn(window, 'requestAnimationFrame').mockReturnValue(1)
    const wrapper = mountHome()
    const scroll = vi.fn()
    Object.defineProperty(wrapper.get('#plans').element, 'scrollIntoView', { value: scroll })
    wrapper.unmount()
    const requestedBeforeResolution = requestFrame.mock.calls.length

    await vi.dynamicImportSettled()
    await flushPromises()

    expect(requestFrame).toHaveBeenCalledTimes(requestedBeforeResolution)
    expect(scroll).not.toHaveBeenCalled()
  })

  it('keeps fragment navigation usable with reduced motion and removes its listener on unmount', async () => {
    mockMatchMedia(true)
    const frames: FrameRequestCallback[] = []
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
      frames.push(callback)
      return frames.length
    })
    const wrapper = mountHome()
    const scroll = vi.fn()
    Object.defineProperty(wrapper.get('#about').element, 'scrollIntoView', { value: scroll })
    frames.splice(0).forEach((callback) => callback(0))
    window.history.replaceState({}, '', '/home#about')
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    await vi.dynamicImportSettled()
    await flushPromises()
    frames.splice(0).forEach((callback) => callback(0))
    expect(scroll).toHaveBeenCalledWith({ block: 'start', behavior: 'instant' })
    wrapper.unmount()
    scroll.mockClear()
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    frames.splice(0).forEach((callback) => callback(0))
    expect(scroll).not.toHaveBeenCalled()
  })

  it('keeps disabled canvas links hidden while retaining its description', () => {
    const wrapper = mountHome({ canvas_enabled: false, model_plaza_enabled: false })
    expect(wrapper.find('.prism-canvas-cta').exists()).toBe(false)
    expect(wrapper.get('#canvas').text()).toContain(
      'Organize prompts, reference assets and generated results'
    )
    expect(wrapper.findComponent('.prism-relay-cta').props('to')).toBe('/key-usage')
    expect(wrapper.findComponent('.prism-primary-cta').props('to')).toBe('/login')
  })

  it('switches and persists both themes through the homepage control', async () => {
    document.documentElement.classList.remove('dark')
    const wrapper = mountHome()
    const toggle = wrapper.get('[data-testid="home-theme-toggle"]')
    await toggle.trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    await toggle.trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(localStorage.getItem('theme')).toBe('light')
    expect(toggle.attributes('aria-pressed')).toBe('false')
  })

  it('switches the real canvas workspace image for both themes while keeping deferred decoding and dimensions', async () => {
    document.documentElement.classList.remove('dark')
    const wrapper = mountHome({ canvas_enabled: true })
    const image = wrapper.get('.prism-canvas-preview img')
    const toggle = wrapper.get('[data-testid="home-theme-toggle"]')
    expect(image.attributes('src')).toBe('/images/home/canvas-workspace-light.webp')
    expect(image.attributes('alt')).toBe(
      'Infinite canvas workspace with text nodes, image assets and workflow connections'
    )
    expect(image.attributes('loading')).toBe('lazy')
    expect(image.attributes('decoding')).toBe('async')
    expect(image.attributes('width')).toBe('1600')
    expect(image.attributes('height')).toBe('1000')
    expect(wrapper.find('.prism-canvas-preview figcaption').exists()).toBe(false)
    expect(wrapper.find('.home-flow-controls').exists()).toBe(false)
    expect(wrapper.find('.home-flow-hint').exists()).toBe(false)
    expect(wrapper.find('.home-provider-playback').exists()).toBe(false)

    await toggle.trigger('click')
    expect(image.attributes('src')).toBe('/images/home/canvas-workspace-dark.webp')
    expect(image.attributes('loading')).toBe('lazy')
    await toggle.trigger('click')
    expect(image.attributes('src')).toBe('/images/home/canvas-workspace-light.webp')
  })
})
