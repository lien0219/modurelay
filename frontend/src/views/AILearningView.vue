<template>
  <component
    :is="isAuthenticated ? AppLayout : 'div'"
    class="learning-layout"
    v-bind="isAuthenticated ? { enableOnboarding: false } : {}"
  >
    <div
      ref="pageRef"
      class="learning-page study-page"
      :class="isAuthenticated ? 'console-content-page console-learning-page' : 'gateway-public prism-surface'"
    >
      <header v-if="!isAuthenticated" ref="publicHeaderRef" class="study-header">
        <nav class="study-navbar" :aria-label="copy.ui.navigation">
          <router-link to="/home" class="study-brand">
            <img :src="siteLogo || brand.logo" :alt="siteName" width="30" height="30" />
            <span>{{ siteName }}</span>
          </router-link>
          <div class="study-public-links">
            <router-link to="/home">{{ copy.nav.home }}</router-link>
            <router-link to="/ai-learning" aria-current="page">{{ copy.nav.learning }}</router-link>
            <router-link v-if="showModelPlazaEntry" to="/model-plaza">{{ copy.nav.modelPlaza }}</router-link>
          </div>
          <div class="study-public-actions">
            <LocaleSwitcher />
            <button type="button" class="study-icon-button" :title="isDark ? copy.nav.light : copy.nav.dark" :aria-label="isDark ? copy.nav.light : copy.nav.dark" @click="toggleTheme">
              <Icon :name="isDark ? 'sun' : 'moon'" size="sm" aria-hidden="true" />
            </button>
            <router-link to="/login" class="study-primary-button">{{ copy.nav.login }}<Icon name="arrowRight" size="sm" aria-hidden="true" /></router-link>
          </div>
        </nav>
      </header>

      <main class="study-main" aria-labelledby="learning-title">
        <header class="study-overview">
          <div class="study-introduction">
            <h1 id="learning-title">{{ copy.hero.title }}</h1>
            <p class="study-subtitle">{{ copy.hero.subtitle }}</p>
            <div v-if="availableResources.length > 1" class="study-resources" role="group" :aria-label="copy.resourceLabel">
              <span>{{ copy.resourceLabel }}</span>
              <div>
                <button v-for="resource in availableResources" :key="resource.id" type="button" :class="{ 'is-active': selectedResourceId === resource.id }" :aria-pressed="selectedResourceId === resource.id" @click="selectResource(resource.id)">
                  {{ resource.label }}<small>{{ resource.kindLabel }}</small>
                </button>
              </div>
            </div>
          </div>

          <aside v-if="activeContact" class="study-instructor" :aria-label="copy.hero.badgeLabel">
            <div class="study-instructor-topline"><span><Icon name="sparkles" size="sm" aria-hidden="true" />{{ copy.hero.badgeLabel }}</span><a href="#learning-contact" class="study-text-link">{{ copy.ui.contact }}<Icon name="arrowDown" size="xs" aria-hidden="true" /></a></div>
            <div class="study-instructor-person">
              <span class="study-avatar" aria-hidden="true">{{ activeContact.initials }}</span>
              <div><h2>{{ activeContact.name }}</h2><p>{{ activeContact.role }}</p></div>
            </div>
          </aside>
        </header>

        <section class="study-highlights" :aria-label="copy.ui.highlights">
          <div class="study-highlights-label"><Icon name="server" size="sm" aria-hidden="true" /><span>{{ copy.ui.highlights }}</span></div>
          <dl class="study-statistics">
            <div v-for="stat in activeResourceStats" :key="stat.label"><dt>{{ stat.label }}</dt><dd>{{ stat.value }}</dd></div>
          </dl>
        </section>

        <nav class="study-section-navigation" :aria-label="copy.ui.sections">
          <a href="#learning-map" class="study-primary-button" @click.prevent="focusLearningMap">{{ copy.hero.primaryCta }}<Icon name="arrowDown" size="sm" aria-hidden="true" /></a>
          <div>
            <a href="#learning-projects">{{ copy.ui.projects }}<Icon name="arrowDown" size="xs" aria-hidden="true" /></a>
            <a href="#learning-method">{{ copy.ui.methods }}<Icon name="arrowDown" size="xs" aria-hidden="true" /></a>
          </div>
        </nav>

        <section id="learning-map" class="study-section" aria-labelledby="learning-map-title">
          <div class="study-section-heading">
            <h2 id="learning-map-title">{{ copy.map.title }}</h2>
          </div>
          <div class="study-topic-tabs" role="tablist" :aria-label="copy.hero.visualLabel" aria-orientation="horizontal">
            <button
              v-for="(module, index) in activeResourceModules"
              :id="'learning-tab-' + module.id"
              :key="module.id"
              type="button"
              class="study-topic-tab"
              :class="{ 'is-active': selectedModuleId === module.id }"
              role="tab"
              :aria-selected="selectedModuleId === module.id"
              aria-controls="learning-module-panel"
              :tabindex="selectedModuleId === module.id ? 0 : -1"
              @click="selectModule(module.id)"
              @keydown="handleTopicKeydown($event, index)"
            >
              <span class="study-topic-topline"><span class="study-topic-icon"><Icon :name="module.icon" size="md" aria-hidden="true" /></span><span class="study-topic-number">{{ String(index + 1).padStart(2, '0') }}<Icon v-if="selectedModuleId === module.id" name="checkCircle" size="sm" aria-hidden="true" /></span></span>
              <strong>{{ module.label }}</strong>
              <span class="study-topic-caption">{{ module.caption }}</span>
            </button>
          </div>

          <article v-if="activeModule" id="learning-module-panel" class="study-topic-panel" role="tabpanel" :aria-labelledby="'learning-tab-' + activeModule.id" tabindex="0">
            <Transition name="study-detail" mode="out-in">
              <div :key="activeModule.id" class="study-topic-content">
                <div class="study-topic-summary">
                  <h3><Icon :name="activeModule.icon" size="md" aria-hidden="true" />{{ activeModule.label }}</h3>
                  <p>{{ activeModule.summary }}</p>
                  <ul class="study-tags"><li v-for="tag in activeModule.tags" :key="tag">{{ tag }}</li></ul>
                </div>
                <div class="study-topic-points">
                  <h4>{{ copy.ui.points }}</h4>
                  <ol><li v-for="(point, index) in activeModule.points" :key="point"><span aria-hidden="true">{{ String(index + 1).padStart(2, '0') }}</span><p>{{ point }}</p></li></ol>
                </div>
              </div>
            </Transition>
          </article>
        </section>

        <section id="learning-projects" class="study-section" aria-labelledby="learning-projects-title">
          <div class="study-section-heading"><h2 id="learning-projects-title">{{ copy.experience.title }}</h2></div>
          <div class="study-project-grid">
            <article v-for="(item, index) in activeResourceExperience.items" :key="item.title" class="study-project">
              <div class="study-project-topline"><span class="study-project-icon"><Icon :name="projectIcons[index % projectIcons.length]" size="md" aria-hidden="true" /></span><span class="study-project-number">{{ String(index + 1).padStart(2, '0') }}</span></div>
              <p class="study-project-role">{{ item.role }}</p>
              <h3>{{ item.title }}</h3>
              <p class="study-project-description">{{ item.description }}</p>
              <ul class="study-tags"><li v-for="tag in item.tags" :key="tag">{{ tag }}</li></ul>
            </article>
          </div>
        </section>

        <section id="learning-method" class="study-section" aria-labelledby="learning-method-title">
          <div class="study-section-heading"><h2 id="learning-method-title">{{ copy.method.title }}</h2></div>
          <ol class="study-methods">
            <li v-for="(item, index) in copy.method.items" :key="item.title" class="study-method">
              <span class="study-method-step">{{ String(index + 1).padStart(2, '0') }}</span>
              <div><h3><Icon :name="item.icon" size="sm" aria-hidden="true" />{{ item.title }}</h3><p>{{ item.description }}</p></div>
            </li>
          </ol>
        </section>

        <section v-if="activeContact" id="learning-contact" class="study-contact" aria-labelledby="learning-contact-title">
          <div class="study-contact-introduction">
            <h2 id="learning-contact-title">{{ copy.ui.contact }}</h2>
            <strong id="learning-contact-name">{{ activeContact.name }}</strong>
            <p>{{ activeContact.role }}</p>
          </div>
          <dl class="study-contact-links">
            <div v-if="activeContact.email" class="study-contact-link">
              <dt><Icon name="mail" size="sm" aria-hidden="true" />{{ copy.contact.emailLabel }}</dt>
              <dd><a :href="`mailto:${activeContact.email}`">{{ activeContact.email }}</a><CopyButton :text="activeContact.email" :label="copy.contact.copyEmail" class="study-copy-button" /></dd>
            </div>
            <div v-if="activeContact.phone" class="study-contact-link">
              <dt><Icon name="phone" size="sm" aria-hidden="true" />{{ copy.contact.phoneLabel }}</dt>
              <dd><a :href="`tel:${activeContact.phone.replace(/[^\d+]/g, '')}`">{{ activeContact.phone }}</a><CopyButton :text="activeContact.phone" :label="copy.contact.copyPhone" class="study-copy-button" /></dd>
            </div>
            <div v-if="activeContact.github" class="study-contact-link">
              <dt><Icon name="link" size="sm" aria-hidden="true" />{{ copy.contact.projectLabel }}</dt>
              <dd><a :href="activeContact.github" target="_blank" rel="noopener noreferrer">{{ activeContact.githubLabel || 'GitHub' }}<Icon name="externalLink" size="xs" aria-hidden="true" /></a><CopyButton :text="activeContact.github" :label="copy.contact.copyProject" class="study-copy-button" /></dd>
            </div>
          </dl>
        </section>
      </main>

      <footer v-if="!isAuthenticated" class="study-footer"><span>&copy; {{ currentYear }} {{ siteName }}</span></footer>
    </div>
  </component>
</template>

<script setup lang="ts">
import '@/styles/console-user-content.css'
import '@/styles/public-gateway.css'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { brand } from '@/config/brand'
import { useAppStore, useAuthStore } from '@/stores'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { sanitizeUrl } from '@/utils/url'
import { toggleThemeWithTransition } from '@/utils/themeTransition'

type LearningIcon = 'brain' | 'cpu' | 'database' | 'beaker' | 'server' | 'sparkles' | 'shield' | 'mail' | 'phone' | 'link' | 'checkCircle'
type ModuleId = 'agent' | 'workflow' | 'memory' | 'embodied'

interface LearningModule {
  id: ModuleId
  label: string
  caption: string
  icon: LearningIcon
  summary: string
  tags: string[]
  points: string[]
}

interface LearningContact {
  initials: string
  name: string
  role: string
  email?: string
  phone?: string
  github?: string
  githubLabel?: string
}

interface LearningCopy {
  ui: { navigation: string; sections: string; highlights: string; projects: string; methods: string; contact: string; points: string }
  resourceLabel: string
  nav: { home: string; learning: string; modelPlaza: string; login: string; light: string; dark: string }
  hero: {
    title: string
    badgeLabel: string
    subtitle: string
    primaryCta: string
    visualLabel: string
  }
  stats: Array<{ value: string; label: string }>
  map: { title: string }
  modules: LearningModule[]
  experience: {
    title: string
    items: Array<{ role: string; title: string; description: string; tags: string[] }>
  }
  method: {
    title: string
    items: Array<{ icon: LearningIcon; title: string; description: string }>
  }
  contact: { name: string; role: string; emailLabel: string; phoneLabel: string; projectLabel: string; copyEmail: string; copyPhone: string; copyProject: string }
}

interface LearningResource {
  id: string
  kind: 'profile' | 'course' | 'document' | 'collection'
  label: string
  kindLabel: string
  stats: LearningCopy['stats']
  modules: LearningModule[]
  experience: LearningCopy['experience']
  contact?: LearningContact
}

const zhCopy: LearningCopy = {
  ui: { navigation: 'AI 学习导航', sections: '页面内容导航', highlights: '讲师实践背景', projects: '项目实践', methods: '实践方法', contact: '联系讲师', points: '学习要点' },
  resourceLabel: '学习资源',
  nav: { home: '首页', learning: 'AI 学习', modelPlaza: '模型广场', login: '登录', light: '切换浅色模式', dark: '切换深色模式' },
  hero: {
    title: 'AI 学习',
    badgeLabel: '合作讲师',
    subtitle: 'Agent 设计、工作流与具身智能实践',
    primaryCta: '浏览学习地图',
    visualLabel: '学习主题',
  },
  stats: [
    { value: '8+', label: 'AI 产品与系统实践' },
    { value: '7', label: 'Mojo 核心团队' },
    { value: '15', label: '具身智能团队' },
    { value: '32', label: 'AI 数据运营团队' },
  ],
  map: { title: '学习主题' },
  modules: [
    { id: 'agent', label: 'Agent 设计', caption: '任务拆解与协作', icon: 'brain', summary: '设计角色分工、执行步骤与任务闭环', tags: ['任务拆解', '多 Agent 协作', '执行闭环'], points: ['主 Agent 与专业 Agent 分工', '任务步骤与检查点设计', '执行经验沉淀与复用'] },
    { id: 'workflow', label: 'AI 工作流', caption: '流程设计与交付', icon: 'cpu', summary: '串联调研、创作、审核与交付', tags: ['流程设计', '工具协作', '持续改进'], points: ['定义各环节的输入与产出', '结合工具、规则与模板', '复盘流程并持续改进'] },
    { id: 'memory', label: '记忆与反馈', caption: '上下文与评估', icon: 'database', summary: '管理任务上下文，以反馈改进执行', tags: ['上下文', '反馈机制', '结果评估'], points: ['保留长期任务的关键上下文', '将错误反馈转化为改进动作', '制定清晰的结果评估标准'] },
    { id: 'embodied', label: '具身智能', caption: '感知、规划与执行', icon: 'beaker', summary: '结合视觉、规划与机器人完成现场任务', tags: ['真实场景', '视觉与规划', '产品落地'], points: ['以仓储任务验证应用效果', '协同感知、规划与执行', '平衡技术实现与产品价值'] },
  ],
  experience: {
    title: '项目实践',
    items: [
      { role: 'AI 产线负责人', title: 'Mojo AIGC 智能体平台', description: '以多 Agent 协作串联调研、脚本、视觉与内容交付', tags: ['内容生产', 'Agent 协作'] },
      { role: '项目发起与产品负责人', title: '“墨工”具身智能机器人', description: '融合多模态感知与任务规划，应用于仓储搬运、入库、盘点和分拣', tags: ['具身智能', '真实场景'] },
      { role: 'AI 产品与交互设计', title: '晓悟智能助手', description: '将语音交互、语言理解与任务响应应用于 50 余个产品场景', tags: ['语音交互', '产品化'] },
    ],
  },
  method: {
    title: '实践方法',
    items: [
      { icon: 'server', title: '讲清楚', description: '用案例与步骤拆解复杂概念' },
      { icon: 'sparkles', title: '做出来', description: '用 Agent 与工作流完成实际任务' },
      { icon: 'shield', title: '复盘提升', description: '根据结果与反馈改进方法' },
    ],
  },
  contact: { name: '谢剑浩 Ango', role: 'AI Agent 产品负责人 / AI 系统设计者', emailLabel: '邮箱', phoneLabel: '电话', projectLabel: '项目', copyEmail: '复制邮箱', copyPhone: '复制电话', copyProject: '复制项目链接' },
}

const enCopy: LearningCopy = {
  ui: { navigation: 'AI learning navigation', sections: 'On this page', highlights: 'Instructor background', projects: 'Project experience', methods: 'Working principles', contact: 'Contact instructor', points: 'Learning points' },
  nav: { home: 'Home', learning: 'AI Learning', modelPlaza: 'Model Plaza', login: 'Sign in', light: 'Switch to light mode', dark: 'Switch to dark mode' },
  resourceLabel: 'Learning resources',
  hero: {
    title: 'AI Learning',
    badgeLabel: 'Collaborating instructor',
    subtitle: 'Agent design, workflows and embodied AI in practice',
    primaryCta: 'Explore the map',
    visualLabel: 'Learning topics',
  },
  stats: [
    { value: '8+', label: 'Years in AI products & systems' },
    { value: '7', label: 'Mojo core team' },
    { value: '15', label: 'Embodied AI team' },
    { value: '32', label: 'AI data operations team' },
  ],
  map: { title: 'Learning topics' },
  modules: [
    { id: 'agent', label: 'Agent design', caption: 'Task breakdown and collaboration', icon: 'brain', summary: 'Design roles, execution steps and task completion checks', tags: ['Task breakdown', 'Agent collaboration', 'Execution loop'], points: ['Assign responsibilities to lead and specialist Agents', 'Define task steps and checkpoints', 'Capture and reuse execution experience'] },
    { id: 'workflow', label: 'AI workflow', caption: 'Process design and delivery', icon: 'cpu', summary: 'Connect research, creation, review and delivery', tags: ['Process design', 'Tool collaboration', 'Continuous improvement'], points: ['Define inputs and outcomes for each step', 'Combine tools, rules and templates', 'Review and improve the workflow'] },
    { id: 'memory', label: 'Memory & feedback', caption: 'Context and evaluation', icon: 'database', summary: 'Manage task context and improve execution with feedback', tags: ['Context', 'Feedback', 'Outcome review'], points: ['Retain key context for ongoing tasks', 'Turn error feedback into improvements', 'Define clear evaluation criteria'] },
    { id: 'embodied', label: 'Embodied intelligence', caption: 'Perception, planning and execution', icon: 'beaker', summary: 'Combine vision, planning and robotics for real-world tasks', tags: ['Real-world use', 'Vision and planning', 'Product delivery'], points: ['Validate results with warehouse tasks', 'Coordinate perception, planning and execution', 'Balance implementation with product value'] },
  ],
  experience: {
    title: 'Project experience',
    items: [
      { role: 'AI production lead', title: 'Mojo AIGC Agent platform', description: 'Connected research, scripts, visuals and delivery through Agent collaboration', tags: ['Content production', 'Agent collaboration'] },
      { role: 'Founder and product lead', title: 'Mogong embodied robot', description: 'Combined multimodal perception and planning for warehouse handling, stocking, counting and sorting', tags: ['Embodied AI', 'Real-world use'] },
      { role: 'AI product and interaction design', title: 'Xiaowu intelligent assistant', description: 'Applied voice interaction, language understanding and task response across more than 50 product scenarios', tags: ['Voice interaction', 'Product delivery'] },
    ],
  },
  method: {
    title: 'Working principles',
    items: [
      { icon: 'server', title: 'Make it clear', description: 'Explain complex ideas through examples and steps' },
      { icon: 'sparkles', title: 'Make it work', description: 'Complete real tasks with Agents and workflows' },
      { icon: 'shield', title: 'Review and improve', description: 'Refine methods using results and feedback' },
    ],
  },
  contact: { name: 'Jianhao Xie / Ango', role: 'AI Agent product lead / AI systems designer', emailLabel: 'Email', phoneLabel: 'Phone', projectLabel: 'Project', copyEmail: 'Copy email', copyPhone: 'Copy phone', copyProject: 'Copy project link' },
}

const publicContact = {
  email: 'sxmkwc@163.com',
  phone: '136 2687 8801',
  github: 'https://github.com/angolord/mojo-system',
}

const zhResources: LearningResource[] = [
  {
    id: 'ango-profile',
    kind: 'profile',
    label: '谢剑浩 Ango',
    kindLabel: '个人实践',
    stats: zhCopy.stats,
    modules: zhCopy.modules,
    experience: zhCopy.experience,
    contact: { initials: 'A', name: zhCopy.contact.name, role: zhCopy.contact.role, ...publicContact, githubLabel: 'Mojo MVP / GitHub' },
  },
]

const enResources: LearningResource[] = [
  {
    id: 'ango-profile',
    kind: 'profile',
    label: 'Jianhao Xie / Ango',
    kindLabel: 'Professional practice',
    stats: enCopy.stats,
    modules: enCopy.modules,
    experience: enCopy.experience,
    contact: { initials: 'A', name: enCopy.contact.name, role: enCopy.contact.role, ...publicContact, githubLabel: 'Mojo MVP / GitHub' },
  },
]

const { locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const pageRef = ref<HTMLElement | null>(null)
const publicHeaderRef = ref<HTMLElement | null>(null)
const isDark = ref(document.documentElement.classList.contains('dark'))
const selectedResourceId = ref('ango-profile')
const selectedModuleId = ref<ModuleId>('agent')
const copy = computed(() => locale.value.startsWith('zh') ? zhCopy : enCopy)
const availableResources = computed(() => locale.value.startsWith('zh') ? zhResources : enResources)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || brand.name)
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const isAuthenticated = computed(() => authStore.isAuthenticated)
const showModelPlazaEntry = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const currentYear = new Date().getFullYear()
const activeResource = computed(() => availableResources.value.find((resource) => resource.id === selectedResourceId.value) || availableResources.value[0])
const activeResourceStats = computed(() => activeResource.value?.stats ?? copy.value.stats)
const activeResourceModules = computed(() => activeResource.value?.modules ?? copy.value.modules)
const activeResourceExperience = computed(() => activeResource.value?.experience ?? copy.value.experience)
const activeContact = computed(() => activeResource.value?.contact)
const activeModule = computed(() => activeResourceModules.value.find((module) => module.id === selectedModuleId.value) || activeResourceModules.value[0])
const projectIcons: LearningIcon[] = ['cpu', 'beaker', 'brain']
let themeObserver: MutationObserver | null = null

watch([publicHeaderRef, siteName, locale], ([header], _previous, onCleanup) => {
  if (!header) {
    pageRef.value?.style.removeProperty('--study-anchor-offset')
    return
  }
  const updateOffset = () => {
    pageRef.value?.style.setProperty('--study-anchor-offset', `${Math.ceil(header.getBoundingClientRect().height) + 16}px`)
  }
  updateOffset()
  if (typeof ResizeObserver !== 'undefined') {
    const observer = new ResizeObserver(updateOffset)
    observer.observe(header)
    onCleanup(() => observer.disconnect())
  } else {
    window.addEventListener('resize', updateOffset, { passive: true })
    onCleanup(() => window.removeEventListener('resize', updateOffset))
  }
}, { flush: 'post' })

function toggleTheme(event?: MouseEvent) {
  isDark.value = toggleThemeWithTransition(isDark.value, event)
}

function selectModule(moduleId: ModuleId) {
  selectedModuleId.value = moduleId
}

function handleTopicKeydown(event: KeyboardEvent, index: number) {
  const modules = activeResourceModules.value
  if (!modules.length) return
  let nextIndex: number
  switch (event.key) {
    case 'ArrowRight': nextIndex = (index + 1) % modules.length; break
    case 'ArrowLeft': nextIndex = (index - 1 + modules.length) % modules.length; break
    case 'Home': nextIndex = 0; break
    case 'End': nextIndex = modules.length - 1; break
    default: return
  }
  event.preventDefault()
  const module = modules[nextIndex]
  selectModule(module.id)
  void nextTick(() => {
    pageRef.value?.querySelector<HTMLElement>('#learning-tab-' + module.id)?.focus({ preventScroll: true })
  })
}

function focusLearningMap() {
  const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  pageRef.value?.querySelector<HTMLElement>('#learning-map')?.scrollIntoView({
    behavior: reducedMotion ? 'auto' : 'smooth',
    block: 'start',
  })
  pageRef.value?.querySelector<HTMLElement>('#learning-tab-' + selectedModuleId.value)?.focus({ preventScroll: true })
}

function selectResource(resourceId: string) {
  selectedResourceId.value = resourceId
  selectedModuleId.value = activeResourceModules.value[0]?.id || 'agent'
}

onMounted(() => {
  void appStore.fetchPublicSettings()
  themeObserver = new MutationObserver(() => {
    isDark.value = document.documentElement.classList.contains('dark')
  })
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
})

onBeforeUnmount(() => {
  themeObserver?.disconnect()
  themeObserver = null
})
</script>

<style scoped>
.learning-layout { min-height: 100vh; }
.study-page { min-width: 0; min-height: 100vh; color: var(--color-text-primary); background: var(--color-bg); overflow-wrap: anywhere; }
.study-page.console-content-page { min-height: 0; background: transparent; }
.study-page :is(h1, h2, h3, h4, p, ul, ol, dl, dd) { margin: 0; }
.study-page :is(ul, ol) { padding: 0; list-style: none; }
.study-page :is(button, a) { -webkit-tap-highlight-color: transparent; }
.study-page :is(button, a, [tabindex="0"]):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 4px; }
.study-page :is(button, a) > svg { flex-shrink: 0; }
.study-main { display: grid; width: 100%; min-width: 0; gap: 24px; padding-bottom: 20px; }
.study-page:not(.console-content-page) .study-main { width: min(100% - 48px, 1320px); margin-inline: auto; padding-block: 32px; }
.study-overview { display: grid; grid-template-columns: minmax(0, 1fr) minmax(260px, .45fr); align-items: center; gap: 24px; }
.study-introduction { min-width: 0; }
.study-overview h1 { color: var(--color-text-primary); font-size: 24px; font-weight: 650; line-height: 1.4; }
.study-page .study-subtitle { margin-top: 8px; color: var(--color-text-primary); font-size: 14px; font-weight: 550; line-height: 1.6; }
.study-instructor { display: grid; min-width: 0; gap: 10px; padding: 16px; border: 1px solid var(--glass-border); border-radius: 16px; background: var(--color-surface); background: linear-gradient(135deg, var(--glass-highlight), transparent 55%), var(--glass-bg-strong); box-shadow: var(--shadow-xs); }
.study-instructor-topline { display: flex; align-items: center; flex-wrap: wrap; justify-content: space-between; gap: 8px; color: var(--color-text-muted); font-size: 12px; }
.study-instructor-topline > span:first-child { display: inline-flex; align-items: center; gap: 6px; color: var(--color-primary); font-weight: 600; }
.study-instructor-person { display: flex; min-width: 0; align-items: center; gap: 12px; }
.study-avatar { display: grid; width: 44px; height: 44px; flex: 0 0 auto; place-items: center; border: 1px solid var(--color-primary-border); border-radius: 13px; color: var(--color-primary); background: var(--color-primary-soft); font-size: 20px; font-weight: 650; }
.study-instructor-person > div { min-width: 0; }
.study-instructor h2 { font-size: 16px; font-weight: 650; line-height: 1.5; }
.study-instructor-person p { margin-top: 4px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.study-text-link { display: inline-flex; min-height: 30px; width: fit-content; align-items: center; gap: 6px; color: var(--color-primary); font-size: 12px; font-weight: 600; }
.study-text-link:hover { text-decoration: underline; text-underline-offset: 4px; }
.study-highlights { display: grid; grid-template-columns: 140px minmax(0, 1fr); align-items: center; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); }
.study-highlights-label { display: flex; align-items: center; gap: 8px; padding: 18px; color: var(--color-text-secondary); font-size: 12px; }
.study-highlights-label svg { flex: 0 0 auto; color: var(--color-primary); }
.study-statistics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.study-statistics > div { display: flex; min-width: 0; flex-direction: column-reverse; align-items: flex-start; gap: 3px; padding: 16px 18px; border-inline-start: 1px solid var(--color-border); }
.study-statistics dt { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.study-statistics dd { color: var(--color-text-primary); font-size: 24px; font-weight: 650; line-height: 1.25; font-variant-numeric: tabular-nums; }
.study-section-navigation { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-top: -8px; }
.study-section-navigation > div { display: flex; flex-wrap: wrap; gap: 8px; }
.study-section-navigation > div > a { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 8px; padding: 6px 12px; border-radius: 9px; color: var(--color-text-secondary); font-size: 13px; font-weight: 500; transition: color 160ms ease, background-color 160ms ease; }
.study-section-navigation > div > a:hover { color: var(--color-primary); background: var(--color-primary-soft); }
.study-primary-button { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 8px; padding: 8px 14px; border: 1px solid transparent; border-radius: 10px; color: var(--prism-on-primary, var(--color-on-action)); background: var(--prism-action, var(--color-action)); box-shadow: var(--shadow-xs); font-size: 13px; font-weight: 600; line-height: 1.5; transition: background-color 160ms ease, transform 160ms ease; }
.study-primary-button:hover { background: var(--prism-primary-hover, var(--color-action-hover)); transform: translateY(-1px); }
.study-section { min-width: 0; scroll-margin-top: var(--study-anchor-offset, 100px); }
.study-section-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px 20px; }
.study-section-heading h2 { color: var(--color-text-primary); font-size: 18px; font-weight: 650; line-height: 1.5; }
.study-topic-tabs { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; margin-top: 16px; }
.study-topic-tab { display: flex; min-width: 0; flex-direction: column; align-items: flex-start; padding: 14px 16px; border: 1px solid var(--color-border); border-radius: 12px; color: var(--color-text-primary); background: var(--color-surface); text-align: start; transition: background-color 160ms ease, border-color 160ms ease, transform 160ms ease; }
.study-topic-tab.is-active { border-color: var(--color-primary-border); background: var(--color-primary-soft); }
.study-topic-topline { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 10px; }
.study-topic-icon { display: grid; width: 32px; height: 32px; place-items: center; border-radius: 9px; color: var(--color-text-secondary); background: var(--color-surface-soft); }
.is-active .study-topic-icon { color: var(--color-primary); background: var(--color-surface); }
.study-topic-number { display: inline-flex; align-items: center; gap: 6px; color: var(--color-text-muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.is-active .study-topic-number { color: var(--color-primary); }
.study-topic-tab > strong { margin-top: 12px; font-size: 14px; font-weight: 650; line-height: 1.5; }
.study-topic-caption { margin-top: 4px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.study-topic-panel { min-width: 0; margin-top: 12px; padding: 20px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); }
.study-topic-content { display: grid; grid-template-columns: minmax(0, .95fr) minmax(0, 1.05fr); align-items: start; gap: 24px; }
.study-topic-summary { min-width: 0; }
.study-topic-summary h3 { display: flex; align-items: center; gap: 8px; font-size: 18px; font-weight: 650; line-height: 1.5; }
.study-topic-summary h3 svg { flex: 0 0 auto; color: var(--color-primary); }
.study-topic-summary > p { max-width: 62ch; margin-top: 8px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.75; }
.study-page .study-tags { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 16px; }
.study-tags li { max-width: 100%; padding: 4px 8px; border-radius: 6px; color: var(--color-text-secondary); background: var(--color-surface-soft); font-size: 12px; line-height: 1.5; }
.study-topic-points { min-width: 0; padding-inline-start: 24px; border-inline-start: 1px solid var(--color-border); }
.study-topic-points h4 { color: var(--color-text-secondary); font-size: 12px; font-weight: 600; line-height: 1.6; }
.study-topic-points ol { display: grid; gap: 12px; margin-top: 12px; }
.study-topic-points li { display: flex; align-items: flex-start; gap: 10px; }
.study-topic-points li > span { display: grid; width: 26px; height: 26px; flex: 0 0 auto; place-items: center; border-radius: 7px; color: var(--color-primary); background: var(--color-primary-soft); font-size: 12px; font-variant-numeric: tabular-nums; }
.study-topic-points li p { padding-top: 2px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.65; }
.study-detail-enter-active, .study-detail-leave-active { transition: opacity 140ms ease; }
.study-detail-enter-from, .study-detail-leave-to { opacity: 0; }
.study-project-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin-top: 16px; }
.study-project { display: flex; min-width: 0; flex-direction: column; align-items: flex-start; padding: 20px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); transition: border-color 160ms ease, transform 160ms ease; }
.study-project-topline { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 12px; }
.study-project-icon { display: grid; width: 36px; height: 36px; place-items: center; border-radius: 10px; color: var(--color-primary); background: var(--color-primary-soft); }
.study-project-number { color: var(--color-text-muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.study-page .study-project-role { margin-top: 16px; color: var(--color-text-muted); font-size: 12px; line-height: 1.6; }
.study-project h3 { margin-top: 5px; font-size: 16px; font-weight: 650; line-height: 1.55; }
.study-page .study-project-description { flex: 1; margin-top: 8px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.75; }
.study-project .study-tags { padding-top: 16px; margin-top: auto; }
.study-page .study-methods { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); margin-top: 16px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); }
.study-method { display: flex; min-width: 0; align-items: flex-start; gap: 12px; padding: 20px; }
.study-method + .study-method { border-inline-start: 1px solid var(--color-border); }
.study-method-step { display: grid; width: 32px; height: 32px; flex: 0 0 auto; place-items: center; border-radius: 50%; color: var(--color-primary); background: var(--color-primary-soft); font-size: 12px; font-weight: 600; font-variant-numeric: tabular-nums; }
.study-method > div { min-width: 0; }
.study-method h3 { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; min-height: 32px; font-size: 16px; font-weight: 650; line-height: 1.5; }
.study-method h3 svg { color: var(--color-text-muted); }
.study-method p { margin-top: 6px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.75; }
.study-contact { display: grid; grid-template-columns: minmax(220px, .9fr) minmax(0, 2fr); align-items: center; gap: 20px 24px; padding: 20px 24px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface-soft); scroll-margin-top: var(--study-anchor-offset, 100px); }
.study-contact-introduction { min-width: 0; }
.study-contact h2 { font-size: 16px; font-weight: 650; line-height: 1.5; }
.study-contact-introduction > strong { display: block; margin-top: 8px; font-size: 14px; font-weight: 600; line-height: 1.5; }
.study-contact-introduction > p { margin-top: 4px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.65; }
.study-contact-links { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); min-width: 0; gap: 16px; }
.study-contact-link { min-width: 0; padding-inline-start: 16px; border-inline-start: 1px solid var(--color-border); }
.study-contact-link dt { display: flex; align-items: center; gap: 6px; color: var(--color-text-muted); font-size: 12px; line-height: 1.5; }
.study-contact-link dt svg { flex-shrink: 0; color: var(--color-primary); }
.study-contact-link dd { display: flex; min-width: 0; align-items: center; gap: 8px; margin-top: 4px; }
.study-contact-link dd > a { display: inline-flex; min-width: 0; min-height: 36px; align-items: center; gap: 6px; color: var(--color-text-primary); font-size: 13px; font-weight: 500; line-height: 1.5; overflow-wrap: anywhere; transition: color 160ms ease; }
.study-contact-link dd > a:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 4px; }
.study-copy-button { display: grid; width: 36px; height: 36px; flex: 0 0 auto; place-items: center; border: 1px solid var(--color-border); border-radius: 9px; color: var(--color-text-secondary); background: var(--color-surface); }
.study-copy-button:hover { border-color: var(--color-primary-border); color: var(--color-primary); }
.study-resources { display: grid; gap: 8px; margin-top: 16px; font-size: 12px; color: var(--color-text-muted); }
.study-resources > div { display: flex; flex-wrap: wrap; gap: 8px; }
.study-resources button { display: inline-flex; min-height: 36px; align-items: center; gap: 8px; padding: 6px 10px; border: 1px solid var(--color-border); border-radius: 9px; color: var(--color-text-secondary); background: var(--color-surface); font-size: 13px; }
.study-resources button small { color: var(--color-text-muted); font-size: 12px; }
.study-resources button.is-active { border-color: var(--color-primary-border); color: var(--color-text-primary); background: var(--color-primary-soft); }
.study-header { position: sticky; top: 0; z-index: 20; border-bottom: 1px solid var(--color-border); background: var(--color-surface); }
.study-navbar { display: flex; width: min(100% - 48px, 1320px); min-height: 72px; align-items: center; gap: 20px; margin-inline: auto; }
.study-brand { display: inline-flex; min-width: 0; align-items: center; gap: 9px; color: var(--color-text-primary); font-size: 15px; font-weight: 650; }
.study-brand img { width: 30px; height: 30px; flex-shrink: 0; border-radius: 8px; object-fit: contain; }
.study-brand span { min-width: 0; overflow-wrap: anywhere; }
.study-public-links { display: flex; min-width: 0; align-items: center; gap: 4px; margin-inline-start: auto; }
.study-public-links a { padding: 8px 12px; border-radius: 9px; color: var(--color-text-secondary); font-size: 13px; line-height: 1.5; }
.study-public-links a[aria-current="page"], .study-public-links a:hover { color: var(--color-primary); background: var(--color-primary-soft); }
.study-public-actions { display: flex; flex: 0 0 auto; align-items: center; gap: 6px; }
.study-icon-button { display: grid; width: 36px; height: 36px; place-items: center; border-radius: 9px; color: var(--color-text-secondary); }
.study-icon-button:hover { color: var(--color-primary); background: var(--color-primary-soft); }
.study-footer { display: flex; width: min(100% - 48px, 1320px); flex-wrap: wrap; justify-content: space-between; gap: 12px; margin-inline: auto; padding-block: 20px; border-top: 1px solid var(--color-border); color: var(--color-text-muted); font-size: 12px; }
@media (hover: hover) and (pointer: fine) {
  .study-topic-tab:hover { border-color: var(--color-primary-border); transform: translateY(-1px); }
  .study-project:hover { border-color: var(--color-border-strong); transform: translateY(-2px); }
}
@media (max-width: 1500px) {
  .study-contact { grid-template-columns: 1fr; }
  .study-contact-links { padding-top: 16px; border-top: 1px solid var(--color-border); }
  .study-contact-link:first-child { padding-inline-start: 0; border-inline-start: 0; }
}
@media (max-width: 1100px) {
  .study-overview { grid-template-columns: minmax(0, 1fr) 270px; gap: 20px; }
  .study-highlights { grid-template-columns: 1fr; }
  .study-highlights-label { padding: 12px 16px 0; }
  .study-statistics > div { padding: 12px 16px 16px; }
  .study-statistics > div:first-child { border-inline-start: 0; }
  .study-method { gap: 10px; padding: 16px; }
}
@media (max-width: 767px) {
  .study-contact-links { grid-template-columns: 1fr; gap: 12px; }
  .study-contact-link { padding-inline-start: 0; border-inline-start: 0; }
  .study-contact-link + .study-contact-link { padding-top: 12px; border-top: 1px solid var(--color-border); }
}
@media (max-width: 900px) {
  .study-page:not(.console-content-page) :is(.study-section, .study-contact) { scroll-margin-top: var(--study-anchor-offset, 148px); }
  .study-topic-tabs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .study-topic-content { grid-template-columns: 1fr; gap: 20px; }
  .study-topic-points { padding-block-start: 16px; padding-inline-start: 0; border-block-start: 1px solid var(--color-border); border-inline-start: 0; }
  .study-project-grid { grid-template-columns: 1fr; }
  .study-project { display: grid; grid-template-columns: auto minmax(0, 1fr); column-gap: 16px; padding: 18px; }
  .study-project-topline { grid-row: 1 / 5; flex-direction: column; justify-content: flex-start; gap: 12px; width: auto; }
  .study-page .study-project-role { margin-top: 0; }
  .study-project h3 { margin-top: 4px; }
  .study-project .study-tags { grid-column: 2; padding-top: 12px; }
  .study-page .study-methods { grid-template-columns: 1fr; }
  .study-method + .study-method { border-inline-start: 0; border-block-start: 1px solid var(--color-border); }
  .study-contact { gap: 16px; }
  .study-navbar { flex-wrap: wrap; gap: 10px; padding-block: 12px; }
  .study-public-links { width: 100%; flex-wrap: wrap; order: 3; margin: 0; }
  .study-public-actions { margin-inline-start: auto; }
}
@media (max-width: 640px) {
  .study-main { gap: 24px; }
  .study-page:not(.console-content-page) .study-main, .study-navbar, .study-footer { width: calc(100% - 32px); }
  .study-page:not(.console-content-page) .study-main { padding-block: 24px; }
  .study-overview { grid-template-columns: 1fr; gap: 16px; }
  .study-instructor { gap: 12px; padding: 16px; }
  .study-instructor-person { align-items: flex-start; }
  .study-instructor .study-text-link { min-height: 40px; }
  .study-statistics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .study-statistics > div { padding: 14px 16px; }
  .study-statistics > div:nth-child(odd) { border-inline-start: 0; }
  .study-statistics > div:nth-child(n + 3) { border-block-start: 1px solid var(--color-border); }
  .study-highlights-label { padding-bottom: 6px; }
  .study-section-navigation { justify-content: flex-start; gap: 8px; }
  .study-primary-button, .study-section-navigation > div > a { min-height: 40px; }
  .study-section-navigation > .study-primary-button { flex-basis: 100%; }
  .study-section-navigation > div { width: 100%; }
  .study-section-navigation > div > a { flex: 1; }
  .study-section-heading { align-items: flex-start; flex-wrap: wrap; gap: 8px; }
  .study-topic-tabs { gap: 8px; }
  .study-topic-tab { padding: 12px; }
  .study-topic-panel { padding: 16px; }
  .study-project { padding: 16px; column-gap: 12px; }
  .study-contact { padding: 16px; }
  .study-contact-link dd > a { min-height: 44px; }
  .study-copy-button { width: 44px; height: 44px; }
  .study-icon-button { width: 40px; height: 40px; }
}
@media (max-width: 380px) {
  .study-topic-tabs { grid-template-columns: 1fr; }
  .study-topic-tab { display: grid; grid-template-columns: 32px minmax(0, 1fr); gap: 2px 12px; }
  .study-topic-topline { display: contents; }
  .study-topic-icon { grid-row: 1 / 4; }
  .study-topic-number { display: none; }
  .study-topic-tab > strong, .study-topic-caption { grid-column: 2; margin: 0; }
  .study-topic-tab.is-active > strong { text-decoration: underline; text-underline-offset: 4px; }
  .study-public-actions { gap: 2px; }
  .study-navbar { column-gap: 4px; }
  .study-brand { max-width: 100%; font-size: 13px; }
}
@media (pointer: coarse) {
  .study-contact-link dd > a { min-height: 44px; }
  .study-copy-button { width: 44px; height: 44px; }
}
@media (prefers-reduced-motion: reduce) {
  .study-page :is(button, a, .study-project), .study-detail-enter-active, .study-detail-leave-active { transition: none; }
  .study-topic-tab:hover, .study-project:hover, .study-primary-button:hover { transform: none; }
}
@media (forced-colors: active) {
  .study-topic-tab.is-active { border-color: Highlight; }
  .study-topic-tab.is-active > strong { text-decoration: underline; text-underline-offset: 4px; }
  .study-primary-button { border-color: ButtonText; }
  .study-avatar, .study-method-step, .study-topic-icon, .study-project-icon { border: 1px solid CanvasText; }
  .study-page :is(button, a, [tabindex="0"]):focus-visible { outline-color: Highlight; }
}
</style>
