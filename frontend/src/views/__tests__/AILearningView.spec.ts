import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AILearningView from '../AILearningView.vue'

const state = vi.hoisted(() => ({
  locale: { value: 'zh' },
  auth: { isAuthenticated: false },
  app: {
    cachedPublicSettings: { site_name: 'ModuRelay', site_logo: '', model_plaza_enabled: true },
    siteName: 'ModuRelay', siteLogo: '', fetchPublicSettings: vi.fn().mockResolvedValue(undefined),
  },
  toggleTheme: vi.fn((dark: boolean) => !dark),
  scrollIntoView: vi.fn(),
}))

vi.mock('vue-i18n', async () => {
  const { ref } = await import('vue')
  state.locale = ref('zh')
  return { useI18n: () => ({ locale: state.locale }) }
})
vi.mock('@/stores', async () => {
  const { reactive } = await import('vue')
  state.auth = reactive(state.auth)
  state.app = reactive(state.app)
  return { useAuthStore: () => state.auth, useAppStore: () => state.app }
})
vi.mock('@/utils/featureFlags', () => ({
  FeatureFlags: { modelPlaza: 'modelPlaza' },
  isFeatureFlagEnabled: () => state.app.cachedPublicSettings.model_plaza_enabled,
}))
vi.mock('@/utils/themeTransition', () => ({ toggleThemeWithTransition: state.toggleTheme }))
vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { template: '<div data-testid="app-layout"><slot /></div>' },
}))
vi.mock('@/components/common/LocaleSwitcher.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/components/common/CopyButton.vue', () => ({
  default: { props: ['text', 'label'], template: '<button type="button" :data-copy="text" :aria-label="label">Copy</button>' },
}))
const originalScrollIntoView = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'scrollIntoView')
enableAutoUnmount(afterEach)

beforeEach(() => {
  state.locale.value = 'zh'
  state.auth.isAuthenticated = false
  Object.assign(state.app.cachedPublicSettings, { site_name: 'ModuRelay', site_logo: '', model_plaza_enabled: true })
  state.app.siteName = 'ModuRelay'
  state.app.siteLogo = ''
  state.scrollIntoView.mockClear()
  state.toggleTheme.mockClear()
  document.documentElement.classList.remove('dark')
  Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { configurable: true, value: state.scrollIntoView })
  vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
    matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
    addListener: vi.fn(), removeListener: vi.fn(), dispatchEvent: vi.fn(), onchange: null,
  })))
})

afterEach(() => {
  if (originalScrollIntoView) Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', originalScrollIntoView)
  else Reflect.deleteProperty(HTMLElement.prototype, 'scrollIntoView')
  document.documentElement.classList.remove('dark')
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

async function mountView() {
  const wrapper = mount(AILearningView, {
    attachTo: document.body,
    global: {
      stubs: {
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
        // Exercise topic content changes without relying on CSS transition timing in jsdom.
        Transition: { template: '<div><slot /></div>' },
      },
    },
  })
  await flushPromises()
  return wrapper
}

const topics = [
  {
    id: 'agent', label: 'Agent 设计', caption: '任务拆解与协作',
    summary: '设计角色分工、执行步骤与任务闭环',
    tags: ['任务拆解', '多 Agent 协作', '执行闭环'],
    points: ['主 Agent 与专业 Agent 分工', '任务步骤与检查点设计', '执行经验沉淀与复用'],
  },
  {
    id: 'workflow', label: 'AI 工作流', caption: '流程设计与交付',
    summary: '串联调研、创作、审核与交付',
    tags: ['流程设计', '工具协作', '持续改进'],
    points: ['定义各环节的输入与产出', '结合工具、规则与模板', '复盘流程并持续改进'],
  },
  {
    id: 'memory', label: '记忆与反馈', caption: '上下文与评估',
    summary: '管理任务上下文，以反馈改进执行',
    tags: ['上下文', '反馈机制', '结果评估'],
    points: ['保留长期任务的关键上下文', '将错误反馈转化为改进动作', '制定清晰的结果评估标准'],
  },
  {
    id: 'embodied', label: '具身智能', caption: '感知、规划与执行',
    summary: '结合视觉、规划与机器人完成现场任务',
    tags: ['真实场景', '视觉与规划', '产品落地'],
    points: ['以仓储任务验证应用效果', '协同感知、规划与执行', '平衡技术实现与产品价值'],
  },
]

describe('AILearningView', () => {
  it('keeps concise learning headings, four statistics, three projects and three methods', async () => {
    const wrapper = await mountView()
    expect(wrapper.get('h1').text()).toBe('AI 学习')
    expect(wrapper.get('.study-subtitle').text()).toBe('Agent 设计、工作流与具身智能实践')
    for (const content of [
      '合作讲师',
      'AI 产品与系统实践', 'Mojo 核心团队', '具身智能团队', 'AI 数据运营团队',
    ]) expect(wrapper.text()).toContain(content)
    expect(wrapper.get('#learning-map-title').text()).toBe('学习主题')
    expect(wrapper.get('#learning-projects-title').text()).toBe('项目实践')
    expect(wrapper.get('#learning-method-title').text()).toBe('实践方法')
    const headings = wrapper.findAll('h3').map(heading => heading.text())
    for (const title of ['Mojo AIGC 智能体平台', '“墨工”具身智能机器人', '晓悟智能助手', '讲清楚', '做出来', '复盘提升']) {
      expect(headings.filter(heading => heading === title)).toHaveLength(1)
    }
    expect(wrapper.findAll('.study-statistics dd').map(stat => stat.text())).toEqual(['8+', '7', '15', '32'])
    expect(wrapper.get('#learning-projects').findAll('article')).toHaveLength(3)
    expect(wrapper.get('#learning-method').findAll('ol > li')).toHaveLength(3)
    expect(wrapper.find('[role="group"][aria-label="学习资源"]').exists()).toBe(false)
  })

  it.each(['zh', 'en'])('removes duplicate introductory and privacy explanations from the %s learning page', async (locale) => {
    state.locale.value = locale
    const wrapper = await mountView()
    for (const selector of ['.study-description', '.study-scope', '.study-section-description', '.study-map-caption', '.study-content-status', '.study-topic-technical', '.study-detail-kicker']) {
      expect(wrapper.find(selector).exists(), selector).toBe(false)
    }
    for (const text of ['公开职业摘要', '隐私信息已排除', '学习内容已整理', '点击任意主题开始了解', 'LEARNING CORE', 'Built with care for privacy']) {
      expect(wrapper.text()).not.toContain(text)
    }
    expect(wrapper.get('.study-footer').text()).toBe('© ' + new Date().getFullYear() + ' ModuRelay')
  })

  it('connects the four topic tabs to one accessible stable panel', async () => {
    const wrapper = await mountView()
    expect(wrapper.get('[role="tablist"]').attributes('aria-orientation')).toBe('horizontal')
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(4)
    for (const id of ['agent', 'workflow', 'memory', 'embodied']) {
      const tab = wrapper.get(`#learning-tab-${id}`)
      expect(tab.attributes('aria-controls')).toBe('learning-module-panel')
      expect(tab.attributes('aria-selected')).toBe(String(id === 'agent'))
      expect(tab.attributes('tabindex')).toBe(id === 'agent' ? '0' : '-1')
    }
    const panel = wrapper.get('#learning-module-panel')
    expect(panel.attributes('role')).toBe('tabpanel')
    expect(panel.attributes('aria-labelledby')).toBe('learning-tab-agent')
    expect(panel.attributes('tabindex')).toBe('0')
  })

  it('changes the topic without scrolling and retains the panel element', async () => {
    const wrapper = await mountView()
    const panel = wrapper.get('[role="tabpanel"]').element
    await wrapper.findAll('[role="tab"]')[1]!.trigger('click')
    await flushPromises()
    expect(state.scrollIntoView).not.toHaveBeenCalled()
    expect(wrapper.get('[role="tabpanel"]').element).toBe(panel)
    expect(wrapper.get('[role="tabpanel"]').text()).toContain('串联调研、创作、审核与交付')
  })

  it.each(topics)('selects $id and renders its concise description, tags and practice points', async (topic) => {
    const wrapper = await mountView()
    const tab = wrapper.get(`#learning-tab-${topic.id}`)
    expect(tab.text()).toContain(topic.label)
    expect(tab.text()).toContain(topic.caption)
    expect(tab.find('.study-topic-technical').exists()).toBe(false)
    await tab.trigger('click')
    const panel = wrapper.get('#learning-module-panel')
    expect(panel.get('h3').text()).toBe(topic.label)
    expect(panel.text()).toContain(topic.summary)
    expect(panel.findAll('ul li').map(tag => tag.text())).toEqual(topic.tags)
    expect(panel.findAll('ol li p').map(point => point.text())).toEqual(topic.points)
    expect(panel.attributes('aria-labelledby')).toBe(`learning-tab-${topic.id}`)
    expect(wrapper.findAll('[role="tab"][tabindex="0"]')).toHaveLength(1)
    expect(tab.attributes('aria-selected')).toBe('true')
  })

  it('wraps keyboard selection and supports Home/End while keeping page scroll stable', async () => {
    const wrapper = await mountView()
    const focus = vi.spyOn(HTMLElement.prototype, 'focus')
    let currentId = 'agent'
    for (const [key, nextId] of [
      ['End', 'embodied'], ['ArrowRight', 'agent'], ['ArrowLeft', 'embodied'],
      ['Home', 'agent'], ['ArrowRight', 'workflow'], ['ArrowRight', 'memory'],
    ]) {
      const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })
      wrapper.get(`#learning-tab-${currentId}`).element.dispatchEvent(event)
      await nextTick()
      const activeTab = wrapper.get(`#learning-tab-${nextId}`)
      expect(activeTab.attributes('aria-selected')).toBe('true')
      expect(activeTab.attributes('tabindex')).toBe('0')
      expect(document.activeElement).toBe(activeTab.element)
      expect(event.defaultPrevented).toBe(true)
      expect(focus).toHaveBeenLastCalledWith({ preventScroll: true })
      currentId = nextId!
    }
    expect(state.scrollIntoView).not.toHaveBeenCalled()
  })

  it('does not intercept keys outside horizontal tab navigation', async () => {
    const wrapper = await mountView()
    const event = new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true })
    wrapper.get('#learning-tab-agent').element.dispatchEvent(event)
    await nextTick()
    expect(event.defaultPrevented).toBe(false)
    expect(wrapper.get('#learning-tab-agent').attributes('aria-selected')).toBe('true')
    expect(state.scrollIntoView).not.toHaveBeenCalled()
  })

  it('retains the selected topic when switching locale at runtime', async () => {
    const wrapper = await mountView()
    await wrapper.get('#learning-tab-memory').trigger('click')
    state.locale.value = 'en'
    await nextTick()
    expect(wrapper.get('#learning-tab-memory').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#learning-tab-memory').text()).toContain('Memory & feedback')
    const panel = wrapper.get('#learning-module-panel')
    expect(panel.text()).toContain('Manage task context and improve execution with feedback')
    expect(panel.text()).toContain('Outcome review')
    expect(panel.findAll('ol li p').map(point => point.text())).toEqual([
      'Retain key context for ongoing tasks',
      'Turn error feedback into improvements',
      'Define clear evaluation criteria',
    ])
    expect(wrapper.get('h1').text()).toBe('AI Learning')
    expect(wrapper.text()).toContain('Jianhao Xie / Ango')
    expect(wrapper.text()).toContain('Mojo AIGC Agent platform')
    expect(wrapper.text()).toContain('Mogong embodied robot')
    expect(wrapper.text()).toContain('Xiaowu intelligent assistant')
    expect(wrapper.text()).toContain('Make it clear')
    expect(wrapper.text()).toContain('Make it work')
    expect(wrapper.text()).toContain('Review and improve')
    state.locale.value = 'zh-CN'
    await nextTick()
    expect(panel.text()).toContain('管理任务上下文，以反馈改进执行')
    expect(wrapper.get('#learning-tab-memory').attributes('aria-selected')).toBe('true')
  })

  it.each([false, true])('the map CTA scrolls and focuses the selected topic with reduced motion=%s', async (reduced) => {
    vi.mocked(window.matchMedia).mockImplementation(query => ({
      matches: query === '(prefers-reduced-motion: reduce)' && reduced,
      media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
      addListener: vi.fn(), removeListener: vi.fn(), dispatchEvent: vi.fn(), onchange: null,
    }))
    const wrapper = await mountView()
    await wrapper.get('#learning-tab-workflow').trigger('click')
    const cta = wrapper.get('a[href="#learning-map"]')
    expect(cta.text()).toContain('浏览学习地图')
    await cta.trigger('click')
    await nextTick()
    expect(state.scrollIntoView).toHaveBeenCalledTimes(1)
    expect(state.scrollIntoView).toHaveBeenCalledWith({ behavior: reduced ? 'auto' : 'smooth', block: 'start' })
    expect(state.scrollIntoView.mock.instances[0]).toBe(wrapper.get('#learning-map').element)
    expect(document.activeElement).toBe(wrapper.get('#learning-tab-workflow').element)
  })

  it.each([false, true])('preserves the visitor/authenticated layout branch: authenticated=%s', async (authenticated) => {
    state.auth.isAuthenticated = authenticated
    const wrapper = await mountView()
    expect(wrapper.find('[data-testid="app-layout"]').exists()).toBe(authenticated)
    expect(wrapper.find('.study-header').exists()).toBe(!authenticated)
    expect(wrapper.find('.study-footer').exists()).toBe(!authenticated)
    expect(wrapper.find('#learning-map').exists()).toBe(true)
    expect(wrapper.find('a[href="mailto:sxmkwc@163.com"]').exists()).toBe(true)
    if (!authenticated) {
      expect(wrapper.get('a[href="/login"]').text()).toContain('登录')
      expect(wrapper.get('a[href="/ai-learning"]').text()).toContain('AI 学习')
    }
  })

  it.each([
    ['/custom-logo.svg', '/custom-logo.svg'],
    ['https://cdn.example.com/logo.png', 'https://cdn.example.com/logo.png'],
    ['javascript:alert(1)', '/modurelay-mark.svg'],
    ['//untrusted.example/logo.svg', '/modurelay-mark.svg'],
  ])('renders configured public branding safely for %s', async (logo, expected) => {
    state.app.cachedPublicSettings.site_name = '测试站点'
    state.app.cachedPublicSettings.site_logo = logo!
    const wrapper = await mountView()
    expect(wrapper.get('header img').attributes('src')).toBe(expected)
    expect(wrapper.get('header img').attributes('alt')).toBe('测试站点')
    expect(wrapper.get('footer').text()).toContain('测试站点')
  })

  it('reacts to the model plaza entry feature flag without changing other routes', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('a[href="/model-plaza"]').exists()).toBe(true)
    state.app.cachedPublicSettings.model_plaza_enabled = false
    await nextTick()
    expect(wrapper.find('a[href="/model-plaza"]').exists()).toBe(false)
    expect(wrapper.find('a[href="/home"]').exists()).toBe(true)
    expect(wrapper.find('a[href="/ai-learning"]').exists()).toBe(true)
    expect(wrapper.find('a[href="/login"]').exists()).toBe(true)
  })

  it('uses the shared theme switch and follows external theme updates', async () => {
    const wrapper = await mountView()
    await wrapper.get('button[title="切换深色模式"]').trigger('click')
    expect(state.toggleTheme).toHaveBeenCalledWith(false, expect.any(MouseEvent))
    expect(wrapper.find('button[title="切换浅色模式"]').exists()).toBe(true)
    document.documentElement.classList.add('dark')
    await flushPromises()
    document.documentElement.classList.remove('dark')
    await flushPromises()
    expect(wrapper.find('button[title="切换深色模式"]').exists()).toBe(true)
  })

  it.each([
    { locale: 'zh', labels: ['邮箱', '电话', '项目'], copyLabels: ['复制邮箱', '复制电话', '复制项目链接'] },
    { locale: 'en', labels: ['Email', 'Phone', 'Project'], copyLabels: ['Copy email', 'Copy phone', 'Copy project link'] },
  ])('gives $locale contact rows semantic labels while preserving links and copy values', async ({ locale, labels, copyLabels }) => {
    state.locale.value = locale
    const wrapper = await mountView()
    const contact = wrapper.get('#learning-contact')
    const headingId = contact.attributes('aria-labelledby')
    expect(headingId).toBeTruthy()
    expect(contact.get('#' + headingId).element.tagName).toBe('H2')
    expect(contact.get('#learning-contact-name').text()).toBe(locale === 'zh' ? '谢剑浩 Ango' : 'Jianhao Xie / Ango')
    expect(contact.get('dl.study-contact-links').findAll('dt').map(label => label.text())).toEqual(labels)
    expect(contact.findAll('.study-contact-link dd')).toHaveLength(3)
    expect(contact.get('a[href="mailto:sxmkwc@163.com"]').text()).toContain('sxmkwc@163.com')
    expect(contact.get('a[href="tel:13626878801"]').text()).toContain('136 2687 8801')
    const github = contact.get('a[href="https://github.com/angolord/mojo-system"]')
    expect(github.attributes('target')).toBe('_blank')
    expect(github.attributes('rel')).toBe('noopener noreferrer')
    expect(contact.findAll('[data-copy]').map(button => button.attributes('data-copy'))).toEqual([
      'sxmkwc@163.com', '136 2687 8801', 'https://github.com/angolord/mojo-system',
    ])
    expect(contact.findAll('[data-copy]').map(button => button.attributes('aria-label'))).toEqual(copyLabels)
  })
})
