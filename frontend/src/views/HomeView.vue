<template>
  <div
    v-if="hasHomeContent"
    class="min-h-screen bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <div v-else v-html="homeContent"></div>
  </div>

  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="compact-home flex min-h-screen flex-col"
  >
    <header class="compact-home-header">
      <nav class="compact-home-nav" aria-label="Home navigation">
        <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="compact-home-brand">
          <span class="brand-mark"><img :src="siteLogo || brand.logo" :alt="siteName" /></span>
          <span>{{ siteName }}</span>
        </router-link>
        <div class="compact-home-actions">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="home-icon-button"
            :title="copy.chrome.docs"
          >
            <Icon name="book" size="sm" />
          </a>
          <router-link v-if="showModelPlazaEntry" to="/model-plaza" class="home-quiet-link">
            <Icon name="grid" size="sm" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            type="button"
            class="home-icon-button"
            :title="isDark ? copy.chrome.light : copy.chrome.dark"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="sm" />
            <Icon v-else name="moon" size="sm" />
          </button>
          <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="home-solid-button">
            {{ isAuthenticated ? copy.chrome.dashboard : copy.chrome.login }}
          </router-link>
        </div>
      </nav>
    </header>
    <main class="compact-home-main">
      <div class="compact-home-content">
        <span class="home-overline">MODURELAY</span>
        <div class="compact-home-logo brand-mark brand-mark-large">
          <img :src="siteLogo || brand.logo" :alt="siteName" />
        </div>
        <h1>{{ siteName }}</h1>
        <p>{{ siteSubtitle }}</p>
        <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="home-primary-button">
          {{ isAuthenticated ? copy.contact.dashboardCta : copy.contact.primaryCta }}
          <Icon name="arrowRight" size="sm" />
        </router-link>
      </div>
    </main>
    <footer class="compact-home-footer">&copy; {{ currentYear }} {{ siteName }}</footer>
  </div>

  <div v-else ref="homeRoot" class="home-page prism-home prism-surface">
    <HomeAmbientField :is-dark="isDark" />
    <a class="prism-skip" href="#prism-main">{{ copy.chrome.skip }}</a>
    <header
      ref="headerRoot"
      class="prism-header"
      :class="{
        'is-compact': navCompact,
        'is-menu-open': menuOpen
      }"
      :style="{ '--nav-collapse': navigationCollapse }"
      @focusin="revealNavigation"
      @mouseenter="revealNavigation"
      @keydown.esc="closeMenu(true)"
    >
      <div class="prism-header-inner">
        <a href="#home" class="prism-brand" :aria-label="copy.nav.home">
          <span class="prism-brand-mark">
            <img :src="siteLogo || brand.logo" :alt="siteName" />
          </span>
          <strong>{{ siteName }}</strong>
        </a>
        <nav
          id="home-navigation"
          class="prism-nav"
          :class="{ 'is-open': menuOpen }"
          :aria-label="copy.chrome.navigation"
        >
          <a
            href="#models"
            :aria-current="activeSection === 'models' ? 'location' : undefined"
            @click="closeMenu()"
            >{{ copy.nav.models }}</a
          >
          <a
            href="#about"
            :aria-current="activeSection === 'about' ? 'location' : undefined"
            @click="closeMenu()"
            >{{ copy.nav.about }}</a
          >
          <a
            v-if="canvasEnabled"
            href="#canvas"
            :aria-current="activeSection === 'canvas' ? 'location' : undefined"
            @click="closeMenu()"
            >{{ copy.nav.canvas }}</a
          >
          <a
            href="#relay"
            :aria-current="activeSection === 'relay' ? 'location' : undefined"
            @click="closeMenu()"
            >{{ copy.nav.relay }}</a
          >
          <a
            href="#plans"
            :aria-current="activeSection === 'plans' ? 'location' : undefined"
            @click="closeMenu()"
            >{{ copy.nav.plans }}</a
          >
          <a
            href="#enterprise"
            :aria-current="activeSection === 'enterprise' ? 'location' : undefined"
            @click="closeMenu()"
            >{{ copy.nav.procurement }}</a
          >
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            @click="closeMenu()"
          >
            {{ copy.chrome.docs }}
            <span class="prism-external" aria-hidden="true">↗</span>
          </a>
          <router-link v-else to="/quick-start" @click="closeMenu()">
            {{ copy.contact.quickStartCta }}
          </router-link>
        </nav>
        <div class="prism-header-actions">
          <button
            type="button"
            data-testid="home-theme-toggle"
            class="prism-icon-button"
            :aria-label="isDark ? copy.chrome.light : copy.chrome.dark"
            :title="isDark ? copy.chrome.light : copy.chrome.dark"
            :aria-pressed="isDark"
            @click="toggleTheme"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="md" aria-hidden="true" />
          </button>
          <LocaleSwitcher />
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="prism-button prism-button-small prism-login-link"
          >
            {{ isAuthenticated ? copy.chrome.dashboard : copy.chrome.login }}
            <Icon name="arrowRight" size="sm" aria-hidden="true" />
          </router-link>
          <button
            ref="menuToggle"
            type="button"
            data-testid="home-menu-toggle"
            class="prism-icon-button prism-menu-toggle"
            aria-controls="home-navigation"
            :aria-label="copy.chrome.navigation"
            :aria-expanded="menuOpen"
            @click="toggleMenu"
          >
            <span class="prism-menu-lines" aria-hidden="true"><i></i><i></i></span>
          </button>
        </div>
        <span class="prism-reading-track" aria-hidden="true">
          <span :style="{ transform: 'scaleX(' + readingProgress + ')' }"></span>
        </span>
      </div>
    </header>
    <main id="prism-main" tabindex="-1">
      <div class="prism-hero-stage">
        <section
          id="home"
          data-home-section
          class="prism-hero prism-container"
          aria-labelledby="prism-hero-title"
        >
          <div class="prism-hero-copy">
            <span class="prism-eyebrow prism-hero-eyebrow">
              <i aria-hidden="true"></i>
              {{ copy.hero.eyebrow }}
            </span>
            <span class="prism-hero-brand">{{ siteName }}</span>
            <h1 id="prism-hero-title" class="prism-hero-tagline">
              <span>{{ heroHeadline[0] }}</span
              ><span class="prism-headline-accent">{{ heroHeadline[1] }}</span>
            </h1>
            <p class="prism-description">{{ copy.hero.description }}</p>
            <div class="prism-actions">
              <router-link
                :to="isAuthenticated ? dashboardPath : '/login'"
                class="prism-button prism-hero-primary"
              >
                {{ isAuthenticated ? copy.contact.dashboardCta : copy.hero.primaryCta }}
                <Icon name="arrowRight" size="sm" aria-hidden="true" />
              </router-link>
              <a
                v-if="canvasEnabled"
                href="#canvas"
                class="prism-button prism-button-secondary prism-hero-secondary"
              >
                {{ copy.canvas.secondaryCta }}
              </a>
            </div>
            <div class="prism-endpoint">
              <span>{{ copy.hero.endpoint }}</span>
              <code>{{ apiBaseUrl }}/v1</code>
              <Icon name="link" size="sm" aria-hidden="true" />
            </div>
          </div>
          <div class="prism-hero-visual">
            <HomeRoutingFlow
              :name="siteName"
              :logo="siteLogo || brand.logo"
              :inputs="flowInputs"
              :outputs="['OpenAI', 'Anthropic', 'Gemini', 'DeepSeek']"
              :capabilities="copy.relay.capabilities"
              :label="copy.nav.relay"
              :locale="locale === 'zh' ? 'zh' : 'en'"
              :preview-label="locale === 'zh' ? '路由交互示意' : 'Routing illustration'"
            />
          </div>
        </section>
        <HomeProviderRail
          class="prism-provider-band prism-container"
          :locale="locale === 'zh' ? 'zh' : 'en'"
          :label="
            locale === 'zh'
              ? '一个网关，连接多家模型服务'
              : 'One gateway for multiple model providers'
          "
        />
      </div>
      <section
        id="models"
        data-home-section
        class="prism-section prism-container"
        data-home-reveal
        aria-labelledby="prism-models-title"
      >
        <div class="prism-section-heading home-business-heading">
          <h2 id="prism-models-title">{{ copy.business.modelsTitle }}</h2>
        </div>
        <HomeModelSpectrum
          :locale="locale === 'zh' ? 'zh' : 'en'"
        />
      </section>
      <section
        id="about"
        data-home-section
        class="prism-section prism-container"
        data-home-reveal
        aria-labelledby="prism-about-title"
      >
        <div class="prism-section-heading">
          <span class="prism-eyebrow">{{ copy.about.eyebrow }}</span>
          <h2 id="prism-about-title">{{ copy.about.title }}</h2>
        </div>
        <div class="prism-about-intro">
          <p class="prism-description">{{ copy.about.description }}</p>
          <a href="#contact" class="prism-text-link">
            {{ copy.about.action }}
            <Icon name="arrowRight" size="md" aria-hidden="true" />
          </a>
        </div>
        <div class="prism-service-showcase" :aria-label="copy.about.servicesLabel">
          <HomeServiceShowcase :locale="locale === 'zh' ? 'zh' : 'en'" :groups="serviceGroups" />
          <div class="prism-industries">
            <h3>{{ copy.about.industriesTitle }}</h3>
            <ul>
              <li v-for="industry in copy.about.industries" :key="industry">{{ industry }}</li>
            </ul>
          </div>
        </div>
      </section>
      <section
        id="canvas"
        data-home-section
        class="prism-section prism-canvas-section prism-container"
        data-home-reveal
        aria-labelledby="prism-canvas-title"
      >
        <div class="prism-product-copy">
          <span class="prism-eyebrow">{{ copy.canvas.eyebrow }}</span>
          <h2 id="prism-canvas-title">{{ copy.canvas.title }}</h2>
          <p class="prism-description">{{ copy.canvas.description }}</p>
          <ul class="prism-feature-list" :aria-label="copy.canvas.capabilitiesLabel">
            <li v-for="capability in copy.canvas.capabilities" :key="capability">
              <Icon name="checkCircle" size="md" aria-hidden="true" />
              {{ capability }}
            </li>
          </ul>
          <router-link v-if="canvasEnabled" to="/canvas" class="prism-text-link prism-canvas-cta">
            {{ copy.canvas.action }}
            <Icon name="arrowRight" size="md" aria-hidden="true" />
          </router-link>
        </div>
        <HomeCanvasShowcase :is-dark="isDark" :locale="locale === 'zh' ? 'zh' : 'en'" />
      </section>
      <section
        id="relay"
        data-home-section
        class="prism-section prism-relay-section prism-container"
        data-home-reveal
        aria-labelledby="prism-relay-title"
      >
        <div class="prism-product-copy">
          <span class="prism-eyebrow">{{ copy.relay.eyebrow }}</span>
          <h2 id="prism-relay-title">{{ copy.relay.title }}</h2>
          <p class="prism-description">{{ copy.relay.description }}</p>
          <ul class="prism-feature-list" :aria-label="copy.relay.capabilitiesLabel">
            <li v-for="capability in copy.relay.capabilities" :key="capability">
              <Icon name="checkCircle" size="md" aria-hidden="true" />
              {{ capability }}
            </li>
          </ul>
          <router-link to="/key-usage" class="prism-text-link prism-relay-cta">
            {{ copy.relay.usageAction }}
            <Icon name="arrowRight" size="md" aria-hidden="true" />
          </router-link>
        </div>
        <HomeIntegrationDemo
          class="prism-integration-demo"
          :locale="locale === 'zh' ? 'zh' : 'en'"
          :api-base-url="apiBaseUrl"
        />
      </section>
      <section
        id="plans"
        data-home-section
        class="prism-section prism-container"
        data-home-reveal
        aria-labelledby="prism-plans-title"
      >
        <div class="prism-section-heading home-business-heading">
          <span class="prism-eyebrow">{{ copy.business.plansEyebrow }}</span>
          <h2 id="prism-plans-title">{{ copy.business.plansTitle }}</h2>
        </div>
        <HomeUsagePlans
          :locale="locale === 'zh' ? 'zh' : 'en'"
        />
      </section>
      <section
        id="enterprise"
        data-home-section
        class="prism-section prism-container"
        data-home-reveal
        aria-labelledby="prism-enterprise-title"
      >
        <div class="prism-section-heading home-business-heading">
          <span class="prism-eyebrow">{{ copy.business.enterpriseEyebrow }}</span>
          <h2 id="prism-enterprise-title">{{ copy.business.enterpriseTitle }}</h2>
        </div>
        <HomeProcurement :locale="locale === 'zh' ? 'zh' : 'en'" />
      </section>
      <section
        id="contact"
        data-home-section
        class="prism-contact prism-container"
        data-home-reveal
        aria-labelledby="prism-contact-title"
      >
        <div class="prism-contact-inner">
          <span class="prism-eyebrow">{{ copy.nav.contact }}</span>
          <h2 id="prism-contact-title">
            <span>{{ copy.contact.lineOne }}</span>
            <strong>{{ copy.contact.lineTwo }}</strong>
          </h2>
          <p class="prism-description">{{ copy.contact.description }}</p>
          <div class="prism-actions">
            <router-link
              :to="isAuthenticated ? dashboardPath : '/login'"
              class="prism-button prism-primary-cta"
            >
              {{ isAuthenticated ? copy.contact.dashboardCta : copy.contact.primaryCta }}
              <Icon name="arrowRight" size="sm" aria-hidden="true" />
            </router-link>
            <router-link to="/quick-start" class="prism-button prism-button-secondary">
              {{ copy.contact.quickStartCta }}
            </router-link>
          </div>
        </div>
      </section>
      <HomeServiceResponsibility :locale="homeLocale" />
    </main>
    <footer class="prism-footer prism-container">
      <div class="prism-footer-brand">
        <span class="prism-brand">
          <span class="prism-brand-mark">
            <img :src="siteLogo || brand.logo" :alt="siteName" />
          </span>
          <span class="prism-footer-wordmark">
            <strong>{{ siteName }}</strong>
            <small>RELAY SYSTEMS</small>
          </span>
        </span>
        <span>&copy; {{ currentYear }} {{ siteName }}</span>
      </div>
      <div class="prism-footer-links">
        <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">
          {{ copy.chrome.docs }}
        </a>
        <router-link to="/key-usage">{{ copy.chrome.usage }}</router-link>
        <LocaleSwitcher placement="top-end" />
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { brand } from '@/config/brand'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import HomeRoutingFlow from '@/components/home/HomeRoutingFlow.vue'
import HomeProviderRail from '@/components/home/HomeProviderRail.vue'
import HomeCanvasShowcase from '@/components/home/HomeCanvasShowcase.vue'
import HomeServiceShowcase from '@/components/home/HomeServiceShowcase.vue'
import HomeIntegrationDemo from '@/components/home/HomeIntegrationDemo.vue'
import HomeServiceResponsibility from '@/components/home/HomeServiceResponsibility.vue'
import { useThemeMode } from '@/composables/useThemeMode'
import { useHomeNavigation } from '@/composables/useHomeNavigation'
import { useHomeSectionMotion } from '@/composables/useHomeSectionMotion'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { toggleThemeWithTransition } from '@/utils/themeTransition'
import '@/styles/prism.css'
// Keep the photo point-cloud payload off the route's initial text/navigation render.
const HomeAmbientField = defineAsyncComponent(() => import('@/components/home/HomeAmbientField.vue'))
const loadHomeModelSpectrum = () => import('@/components/home/HomeModelSpectrum.vue')
const loadHomeUsagePlans = () => import('@/components/home/HomeUsagePlans.vue')
const loadHomeProcurement = () => import('@/components/home/HomeProcurement.vue')
const HomeModelSpectrum = defineAsyncComponent(loadHomeModelSpectrum)
const HomeUsagePlans = defineAsyncComponent(loadHomeUsagePlans)
const HomeProcurement = defineAsyncComponent(loadHomeProcurement)
const zhCopy = {
  chrome: {
    loading: '正在加载中继生态场',
    navigation: '首页导航',
    contact: '开始使用',
    docs: '文档',
    usage: '用量查询',
    dashboard: '控制台',
    login: '登录',
    light: '浅色模式',
    dark: '深色模式',
    skip: '跳到主要内容',
    sectionNavigation: '首页内容导航',
    goToSection: '前往{section}',
    nextSection: '查看{section}',
    sectionStatus: '第 {current} 项，共 {total} 项：{section}'
  },
  nav: {
    home: '首页',
    models: '模型',
    about: '企业服务',
    canvas: '无限画布',
    relay: 'AI 模型网关',
    plans: '使用计划',
    procurement: '企业采购',
    contact: '开始使用'
  },
  hero: {
    eyebrow: '企业级 AI 聚合与采购平台',
    tagline: '企业 AI 采购、接入与治理，由一个平台统一承载',
    description:
      '已为 10+ 企业提供 AI 服务与采购支持，集中管理模型接入、智能路由、成本与用量审计，构建可靠、可控、可扩展的 AI 服务基础',
    primaryCta: '开始使用',
    endpoint: '兼容端点'
  },
  business: {
    modelsTitle: '文本模型与视频模型',
    plansEyebrow: 'USAGE & VALUE',
    plansTitle: '从首次验证，到规模化使用',
    enterpriseEyebrow: 'ENTERPRISE PROCUREMENT',
    enterpriseTitle: '以适合业务的方式，采购 AI 能力'
  },
  about: {
    eyebrow: '关于我们',
    title: '从 AI 能力到数字产品，提供完整技术服务',
    description:
      '提供产品定义、工程研发与持续运营服务，将 AI、业务自动化与数字产品融入生产流程，支持新产品从 0 到 1 落地及现有系统升级，以可交付、可扩展、可治理为标准',
    action: '开启合作',
    servicesLabel: '我们的服务与行业范围',
    aiTitle: 'AI 产品与效率引擎',
    aiServices: [
      'AI 产品开发',
      'AI 自动化产品',
      'AI 提效产品',
      'AI 工作流',
      'AI 知识整理服务',
      'Token 资产管理'
    ],
    deliveryTitle: '企业软件与数字交付',
    deliveryServices: [
      '企业 SaaS 软件定制',
      '企业知识库搭建',
      '软件定制',
      'App 与小程序定制',
      '游戏开发'
    ],
    industriesTitle: '跨行业落地',
    industries: ['AI', '电商', '直播', '元宇宙', '互联网', '教育', '跨境', '支付']
  },
  canvas: {
    eyebrow: '无限画布',
    title: '在一张画布上组织创意与工作流',
    description: '集中管理提示词、参考素材与生成结果，连接图像和视频工作流，持续保留创作上下文',
    capabilitiesLabel: '无限画布能力',
    capabilities: ['提示词与素材', '图像与视频', '项目持续保存'],
    action: '进入无限画布',
    secondaryCta: '了解无限画布'
  },
  relay: {
    eyebrow: 'AI 模型网关',
    title: '一次接入，集中管理模型调用',
    description: '沿用现有 SDK 与请求结构，通过已配置的策略分配模型线路，统一记录调用与用量',
    capabilitiesLabel: 'AI 模型网关能力',
    capabilities: ['兼容 API', '策略路由', '用量记录'],
    usageAction: '查询用量'
  },
  contact: {
    lineOne: '从一个入口开始',
    lineTwo: '连接 AI 创作与模型调用',
    description: '创建密钥、选择模型，在同一平台开展创作并管理 API 调用',
    primaryCta: '开始使用',
    dashboardCta: '进入控制台',
    quickStartCta: '查看快速启动'
  }
}

const enCopy = {
  chrome: {
    loading: 'Loading the relay landscape',
    navigation: 'Homepage navigation',
    contact: 'Get started',
    docs: 'Docs',
    usage: 'Usage',
    dashboard: 'Dashboard',
    login: 'Sign in',
    light: 'Light mode',
    dark: 'Dark mode',
    skip: 'Skip to main content',
    sectionNavigation: 'Homepage sections',
    goToSection: 'Go to {section}',
    nextSection: 'View {section}',
    sectionStatus: 'Item {current} of {total}: {section}'
  },
  nav: {
    home: 'Home',
    models: 'Models',
    about: 'Services',
    canvas: 'Infinite canvas',
    relay: 'AI Gateway',
    plans: 'Usage plans',
    procurement: 'Procurement',
    contact: 'Get started'
  },
  hero: {
    eyebrow: 'Enterprise AI aggregation and procurement',
    tagline: 'Source, connect and govern enterprise AI on one platform',
    description:
      'Supporting 10+ enterprises with AI services and procurement, ModuRelay brings model access, intelligent routing, cost governance and usage auditing into one reliable, scalable platform',
    primaryCta: 'Get started',
    endpoint: 'Compatible endpoint'
  },
  business: {
    modelsTitle: 'Text and video models',
    plansEyebrow: 'USAGE & VALUE',
    plansTitle: 'From your first test to production scale',
    enterpriseEyebrow: 'ENTERPRISE PROCUREMENT',
    enterpriseTitle: 'AI procurement that fits your business'
  },
  about: {
    eyebrow: 'About us',
    title: 'From AI capability to digital products',
    description:
      'Product definition, engineering and ongoing operations bring AI, business automation and digital products into production, supporting new ventures and existing-system upgrades with deployable, scalable and governable delivery',
    action: 'Start a partnership',
    servicesLabel: 'Our services and industry reach',
    aiTitle: 'AI products and efficiency',
    aiServices: [
      'AI product development',
      'AI automation products',
      'AI productivity products',
      'AI workflows',
      'AI knowledge organization',
      'Token asset management'
    ],
    deliveryTitle: 'Enterprise digital delivery',
    deliveryServices: [
      'Custom enterprise SaaS',
      'Enterprise knowledge bases',
      'Custom software',
      'Apps and mini programs',
      'Game development'
    ],
    industriesTitle: 'Industry reach',
    industries: [
      'AI',
      'E-commerce',
      'Live streaming',
      'Metaverse',
      'Internet',
      'Education',
      'Cross-border',
      'Payments'
    ]
  },
  canvas: {
    eyebrow: 'Infinite canvas',
    title: 'Bring ideas and workflows onto one canvas',
    description:
      'Organize prompts, reference assets and generated results, connect image and video workflows, and retain creative context',
    capabilitiesLabel: 'Infinite canvas capabilities',
    capabilities: ['Prompts and assets', 'Image and video', 'Persistent projects'],
    action: 'Open infinite canvas',
    secondaryCta: 'Explore the canvas'
  },
  relay: {
    eyebrow: 'AI Model Gateway',
    title: 'One connection for model access and usage',
    description:
      'Keep existing SDKs and request formats, route requests through configured policies, and track calls and usage in one place',
    capabilitiesLabel: 'AI Model Gateway capabilities',
    capabilities: ['Compatible API', 'Policy routing', 'Usage records'],
    usageAction: 'Inspect usage'
  },
  contact: {
    lineOne: 'Start with one connection',
    lineTwo: 'Bring creation and model access together',
    description:
      'Create an API key, choose a model, and manage creative work and API calls on one platform',
    primaryCta: 'Get started',
    dashboardCta: 'Open dashboard',
    quickStartCta: 'View quick start'
  }
}

const { t, locale } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const isDark = useThemeMode()
const copy = computed(() => (locale.value === 'zh' ? zhCopy : enCopy))
const homeLocale = computed<'zh' | 'en'>(() => locale.value === 'zh' ? 'zh' : 'en')
const heroHeadline = computed(() => {
  const text = copy.value.hero.tagline
  const position = locale.value === 'zh' ? text.indexOf('，') : text.indexOf(' on ')
  return [text.slice(0, position), text.slice(position + (locale.value === 'zh' ? 1 : 0))]
})
const flowInputs = computed(() => copy.value.about.aiServices.slice(0, 4))
const siteName = computed(
  () => appStore.cachedPublicSettings?.site_name || appStore.siteName || brand.name
)
const siteLogo = computed(() =>
  sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', {
    allowRelative: true,
    allowDataUrl: true
  })
)
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || brand.slogan)
const docUrl = computed(() =>
  sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || '')
)
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(
  () => appStore.cachedPublicSettings?.compact_home_enabled === true
)
const isHomeContentUrl = computed(() => /^https?:\/\//.test(homeContent.value.trim()))
const isAuthenticated = computed(() => authStore.isAuthenticated)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => (isAdmin.value ? '/admin/dashboard' : '/dashboard'))
const currentYear = new Date().getFullYear()
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const canvasEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.canvas))
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value)
)
const apiBaseUrl = computed(() => {
  const configured = appStore.cachedPublicSettings?.api_base_url
  return typeof configured === 'string' && configured.trim()
    ? configured.trim().replace(/\/+$/, '')
    : window.location.origin
})
const serviceGroups = computed(() => [
  {
    title: copy.value.about.aiTitle,
    items: copy.value.about.aiServices,
    icon: 'lightbulb' as const
  },
  {
    title: copy.value.about.deliveryTitle,
    items: copy.value.about.deliveryServices,
    icon: 'grid' as const
  }
])
const homeRoot = ref<HTMLElement | null>(null)
const headerRoot = ref<HTMLElement | null>(null)
const menuToggle = ref<HTMLButtonElement | null>(null)
const menuOpen = ref(false)
const officialHomeEnabled = computed(() => !hasHomeContent.value && !compactHomeEnabled.value)
const {
  compact: navCompact,
  collapse: navigationCollapse,
  activeSection,
  progress: readingProgress,
  reveal: revealNavigation
} = useHomeNavigation(homeRoot, officialHomeEnabled)
useHomeSectionMotion(homeRoot, officialHomeEnabled)

async function toggleMenu() {
  menuOpen.value = !menuOpen.value
  revealNavigation()
  if (menuOpen.value) {
    await nextTick()
    headerRoot.value?.querySelector<HTMLElement>('.prism-nav a')?.focus()
  }
}

function closeMenu(restoreFocus = false) {
  if (!menuOpen.value) return
  menuOpen.value = false
  if (restoreFocus) menuToggle.value?.focus()
}

function closeMenuOutside(event: MouseEvent) {
  if (!headerRoot.value?.contains(event.target as Node)) closeMenu()
}

function closeDesktopMenu() {
  if (window.innerWidth > 1080) closeMenu()
}

watch(officialHomeEnabled, () => closeMenu())
let fragmentFrame = 0
let fragmentGeneration = 0

async function restoreFragmentPosition(event?: HashChangeEvent) {
  const generation = ++fragmentGeneration
  window.cancelAnimationFrame(fragmentFrame)
  fragmentFrame = 0
  const id = window.location.hash.slice(1)
  if (!officialHomeEnabled.value || !['home', 'models', 'about', 'canvas', 'relay', 'plans', 'enterprise', 'contact', 'prism-main'].includes(id)) return
  // Resolve the sections above the target before measuring its final position.
  // A normal first-screen visit keeps the asynchronous component loading path.
  await Promise.allSettled([loadHomeModelSpectrum(), loadHomeUsagePlans(), loadHomeProcurement()])
  await nextTick()
  if (generation !== fragmentGeneration || !officialHomeEnabled.value || window.location.hash.slice(1) !== id) return
  fragmentFrame = window.requestAnimationFrame(() => {
    fragmentFrame = 0
    if (generation !== fragmentGeneration || !officialHomeEnabled.value || window.location.hash.slice(1) !== id) return
    const target = homeRoot.value?.querySelector<HTMLElement>('#' + id)
    // The router restores the initial scroll position before this frame. Keep
    // existing section URLs usable once the normally scrolling page is ready.
    target?.scrollIntoView({
      block: 'start',
      behavior:
        event && !window.matchMedia('(prefers-reduced-motion: reduce)').matches
          ? 'smooth'
          : 'instant'
    })
  })
}

watch([hasHomeContent, compactHomeEnabled], () => restoreFragmentPosition(), { flush: 'post' })

function toggleTheme(event?: MouseEvent) {
  toggleThemeWithTransition(isDark.value, event)
}
onMounted(() => {
  authStore.checkAuth()
  if (!appStore.publicSettingsLoaded) appStore.fetchPublicSettings()
  window.addEventListener('hashchange', restoreFragmentPosition)
  document.addEventListener('click', closeMenuOutside)
  window.addEventListener('resize', closeDesktopMenu, { passive: true })
  restoreFragmentPosition()
})
onBeforeUnmount(() => {
  fragmentGeneration++
  window.cancelAnimationFrame(fragmentFrame)
  window.removeEventListener('hashchange', restoreFragmentPosition)
  document.removeEventListener('click', closeMenuOutside)
  window.removeEventListener('resize', closeDesktopMenu)
})
</script>

<style scoped>
.home-business-heading { margin-bottom: clamp(30px, 4vw, 52px); }
.home-business-heading .prism-description { max-width: 680px; margin-inline: auto; font-size: 15px; line-height: 1.85; }
@media (max-width: 700px) { .home-business-heading .prism-description { font-size: 13px; } }
.compact-home {
  background: var(--mr-canvas);
  color: var(--mr-text);
}
.compact-home-header {
  border-bottom: 1px solid var(--mr-border);
  background: color-mix(in srgb, var(--mr-surface) 78%, transparent);
  backdrop-filter: blur(18px) saturate(135%);
}
.compact-home-nav {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  width: min(100% - 32px, 1180px);
  min-height: 64px;
  margin: 0 auto;
}
.compact-home-brand {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
  color: var(--mr-text);
  font-size: 15px;
  font-weight: 650;
}
.compact-home-brand > span:last-child {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.compact-home-actions {
  display: flex;
  align-items: center;
  gap: 5px;
}
.compact-home-main {
  display: grid;
  min-height: min(70vh, 720px);
  place-items: center;
  padding: 64px 16px;
}
.compact-home-content {
  max-width: 580px;
  text-align: center;
}
.compact-home-content h1 {
  margin: 18px 0 10px;
  font-size: 48px;
  font-weight: 680;
  letter-spacing: 0;
}
.compact-home-content p {
  margin: 0 auto 28px;
  max-width: 520px;
  color: var(--mr-text-muted);
  line-height: 1.7;
  white-space: pre-wrap;
}
.compact-home-logo {
  margin: 16px auto 0;
}
.compact-home-footer {
  padding: 20px 16px;
  border-top: 1px solid var(--mr-border);
  color: var(--mr-text-subtle);
  font-size: 12px;
  text-align: center;
}
.brand-mark {
  display: grid;
  width: 30px;
  height: 30px;
  flex: 0 0 auto;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--mr-primary-border);
  border-radius: 8px;
  background: var(--mr-primary);
}
.brand-mark img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.brand-mark-large {
  width: 54px;
  height: 54px;
}
.home-icon-button,
.home-quiet-link {
  display: inline-flex;
  min-width: 36px;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 0 9px;
  border: 1px solid transparent;
  border-radius: 8px;
  color: var(--mr-text-muted);
  font-size: 12px;
  transition:
    color var(--motion-fast) var(--ease-standard),
    background-color var(--motion-fast) var(--ease-standard),
    border-color var(--motion-fast) var(--ease-standard),
    transform var(--motion-fast) var(--ease-standard);
}
.home-icon-button:hover,
.home-quiet-link:hover {
  border-color: var(--mr-border);
  color: var(--mr-text);
  background: var(--mr-surface-subtle);
  transform: translateY(-1px);
}
.home-solid-button,
.home-primary-button {
  display: inline-flex;
  min-height: 38px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 0 14px;
  border-radius: 8px;
  color: #fff;
  background: var(--mr-primary);
  font-size: 12px;
  font-weight: 650;
  transition:
    background-color var(--motion-fast) var(--ease-standard),
    transform var(--motion-fast) var(--ease-standard);
}
.home-solid-button:hover,
.home-primary-button:hover {
  background: var(--mr-primary-strong);
  transform: translateY(-1px);
}
.home-overline {
  color: var(--mr-primary);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0;
}

@media (max-width: 430px) {
  .compact-home-nav {
    width: min(100% - 20px, 1180px);
  }
  .compact-home-actions :deep(.locale-switcher) {
    display: none;
  }
  .compact-home-content h1 {
    font-size: 38px;
  }
}
</style>

<style scoped src="../styles/home-landing.css"></style>
