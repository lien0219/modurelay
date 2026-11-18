<template>
  <div ref="root" class="home-services" :class="{ 'is-playing': isPlaying }">
    <div class="home-services-grid">
      <article
        v-for="(card, cardIndex) in cards"
        :key="card.id"
        class="home-service-card"
        :class="{
          'is-playing': cardIsPlaying(cardIndex),
          'is-motion-enabled': cardMotionEnabled(cardIndex)
        }"
        :data-service-index="cardIndex"
        :style="{ '--service-play-state': cardIsPlaying(cardIndex) ? 'running' : 'paused' }"
      >
        <div
          class="home-service-scene"
          role="group"
          :aria-label="card.title + ' · ' + copy.example"
        >
          <div class="home-service-scene-heading">
            <span class="home-service-scene-mark" aria-hidden="true">{{ card.mark }}</span>
            <span>{{ copy.example }}</span>
            <span class="home-service-scene-dots" aria-hidden="true">···</span>
          </div>
          <Transition
            name="service-scene"
            :css="cardMotionEnabled(cardIndex)"
            @before-leave="hideLeavingScene"
          >
            <div
              :key="card.id + '-' + selection(cardIndex)"
              class="home-service-scene-body"
              :data-variant="selection(cardIndex)"
            >
              <template v-if="card.id === 'ai'">
                <div v-if="selection(cardIndex) === 1" class="service-workflow">
                  <div class="service-mini-title">{{ copy.workflowTitle }}</div>
                  <div class="service-workflow-nodes">
                    <div
                      v-for="(node, index) in copy.workflowNodes"
                      :key="node"
                      class="service-workflow-node"
                      :style="{ '--motion-order': index }"
                    >
                      <span
                        class="service-node-icon"
                        :class="{ 'is-accent': index === 2 }"
                        aria-hidden="true"
                      >
                        {{ ['↳', '✦', '≡', '✓'][index] }}
                      </span>
                      <span>{{ node }}</span>
                      <i v-if="index < 3" aria-hidden="true"></i>
                    </div>
                  </div>
                  <div class="service-workflow-result">
                    <span aria-hidden="true">✓</span>{{ copy.workflowResult }}
                  </div>
                </div>
                <div v-else class="service-assistant">
                  <div class="service-prompt">
                    <span aria-hidden="true">↗</span
                    >{{ selection(cardIndex) === 2 ? copy.workflowPrompt : copy.productPrompt }}
                  </div>
                  <div class="service-answer">
                    <div class="service-answer-heading">
                      <span aria-hidden="true">✦</span
                      >{{ selection(cardIndex) === 2 ? copy.workflowTitle : copy.productResult }}
                    </div>
                    <div
                      v-for="(item, index) in selection(cardIndex) === 2
                        ? copy.workflowNodes.slice(0, 3)
                        : copy.productItems"
                      :key="item"
                      class="service-answer-row"
                      :style="{ '--motion-order': index }"
                    >
                      <span class="service-small-check" aria-hidden="true">{{
                        selection(cardIndex) === 2 ? '0' + (index + 1) : '✓'
                      }}</span>
                      <span>{{ item }}</span>
                    </div>
                  </div>
                  <span class="service-composer" aria-hidden="true"
                    ><i></i><i></i><span>↑</span></span
                  >
                </div>
              </template>

              <template v-else-if="card.id === 'knowledge'">
                <div v-if="selection(cardIndex) === 0" class="service-knowledge">
                  <div class="service-note-stack" aria-hidden="true">
                    <span
                      v-for="(source, index) in copy.knowledgeSources"
                      :key="source"
                      :style="{ '--note-order': index }"
                      ><i>≡</i>{{ source }}</span
                    >
                  </div>
                  <div class="service-collection">
                    <span class="service-folder" aria-hidden="true">▱</span>
                    <strong>{{ copy.knowledgeTitle }}</strong>
                    <div class="service-collection-tags">
                      <span v-for="tag in copy.knowledgeTags" :key="tag">{{ tag }}</span>
                    </div>
                    <div class="service-link-row">
                      <i aria-hidden="true"></i>{{ copy.knowledgeLink }}
                    </div>
                  </div>
                </div>
                <div v-else class="service-tokens">
                  <div class="service-mini-title">
                    {{ copy.tokenTitle }}<span aria-hidden="true">⌘</span>
                  </div>
                  <div class="service-key">
                    <span>sk-</span><i aria-hidden="true">•••• •••• ••••</i
                    ><span aria-hidden="true">▣</span>
                  </div>
                  <div
                    v-for="(scope, index) in copy.tokenScopes"
                    :key="scope"
                    class="service-token-scope"
                    :style="{ '--motion-order': index }"
                  >
                    <span class="service-token-scope-icon" aria-hidden="true">{{
                      ['◈', '↳', '⌁'][index]
                    }}</span>
                    <span>{{ scope }}</span
                    ><span class="service-token-tag">{{ copy.scoped }}</span>
                  </div>
                </div>
              </template>

              <template v-else-if="card.id === 'enterprise'">
                <div class="service-software">
                  <aside class="service-software-sidebar" aria-hidden="true">
                    <span class="service-software-logo">m.</span>
                    <i
                      v-for="index in 4"
                      :key="index"
                      :class="{ 'is-selected': index === selection(cardIndex) + 1 }"
                    ></i>
                  </aside>
                  <div class="service-software-content">
                    <div class="service-software-topline">
                      <strong>{{ copy.softwareTitles[selection(cardIndex)] }}</strong
                      ><span aria-hidden="true">+</span>
                    </div>
                    <div class="service-software-modules">
                      <span
                        v-for="(module, index) in copy.softwareModules[selection(cardIndex)]"
                        :key="module"
                        :style="{ '--motion-order': index }"
                        ><i aria-hidden="true">{{ ['▦', '◇', '≡'][index] }}</i
                        >{{ module }}</span
                      >
                    </div>
                    <div class="service-software-list">
                      <div
                        v-for="(row, index) in copy.softwareRows[selection(cardIndex)]"
                        :key="row"
                        :style="{ '--motion-order': index }"
                      >
                        <i aria-hidden="true">{{ index + 1 }}</i
                        ><span>{{ row }}</span
                        ><span class="service-software-arrow" aria-hidden="true">↗</span>
                      </div>
                    </div>
                  </div>
                </div>
              </template>

              <template v-else>
                <div v-if="selection(cardIndex) === 0" class="service-app">
                  <div class="service-phone">
                    <span class="service-phone-camera" aria-hidden="true"></span>
                    <div class="service-phone-header">
                      <span>{{ copy.appTitle }}</span
                      ><span aria-hidden="true">+</span>
                    </div>
                    <div class="service-phone-feature">
                      <span aria-hidden="true">✳</span><strong>{{ copy.appFeature }}</strong
                      ><i></i>
                    </div>
                    <div
                      v-for="(item, index) in copy.appItems"
                      :key="item"
                      class="service-phone-item"
                      :style="{ '--motion-order': index }"
                    >
                      <span aria-hidden="true">{{ index === 0 ? '◇' : '☷' }}</span
                      ><span class="service-phone-item-label">{{ item }}</span
                      ><i aria-hidden="true">↗</i>
                    </div>
                    <div class="service-phone-nav" aria-hidden="true">
                      <span>⌂</span><span>▦</span><span>○</span>
                    </div>
                  </div>
                  <span class="service-app-note service-app-note-first"
                    ><i aria-hidden="true">▦</i>{{ copy.appNote }}</span
                  >
                  <span class="service-app-note service-app-note-last"
                    ><i aria-hidden="true">✓</i>{{ copy.appCollection }}</span
                  >
                </div>
                <div v-else class="service-game">
                  <div class="service-game-topline">
                    <span>{{ copy.gameTitle }}</span
                    ><span aria-hidden="true">✦ ✦ ✧</span>
                  </div>
                  <div class="service-game-board" aria-hidden="true">
                    <span
                      v-for="cell in 24"
                      :key="cell"
                      :style="{ '--path-order': gamePath.indexOf(cell) }"
                      :class="{
                        'is-path': gamePath.includes(cell),
                        'is-player': cell === 15,
                        'is-goal': cell === 5
                      }"
                      >{{ cell === 15 ? '◈' : cell === 5 ? '✦' : '' }}</span
                    >
                  </div>
                  <div class="service-game-caption">
                    <span aria-hidden="true">⌁</span>{{ copy.gameCaption
                    }}<span aria-hidden="true">→</span>
                  </div>
                </div>
              </template>
            </div>
          </Transition>
        </div>

        <div class="home-service-card-content">
          <span class="home-service-card-number" aria-hidden="true">0{{ cardIndex + 1 }}</span>
          <h3>{{ card.title }}</h3>
          <p>{{ card.description }}</p>
          <div class="home-service-tabs" role="group" :aria-label="card.title">
            <button
              v-for="(tab, tabIndex) in card.tabs"
              :key="tab"
              type="button"
              :aria-pressed="selection(cardIndex) === tabIndex"
              @pointerenter="handleButtonPointerEnter($event, cardIndex)"
              @pointerleave="hoveredCard === cardIndex && (hoveredCard = null)"
              @focus="focusedCard = cardIndex"
              @blur="handleButtonBlur($event)"
              @click="selectScene(cardIndex, tabIndex)"
            >
              <span aria-hidden="true"></span>{{ tab }}
            </button>
          </div>
        </div>
      </article>
    </div>

    <div v-if="groups.length" class="home-service-directory">
      <div
        v-for="(group, groupIndex) in groups"
        :key="groupIndex"
        class="home-service-directory-group prism-service-panel"
      >
        <h4>{{ group.title }}</h4>
        <ul>
          <li v-for="(item, itemIndex) in group.items" :key="itemIndex">{{ item }}</li>
        </ul>
      </div>
    </div>
    <p class="home-service-announcement" role="status" aria-live="polite" aria-atomic="true">
      {{ manualAnnouncement }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

const props = withDefaults(
  defineProps<{
    locale?: 'zh' | 'en'
    groups: Array<{ title: string; items: string[]; icon?: string }>
  }>(),
  { locale: 'zh' }
)

const text = {
  zh: {
    example: '产品场景',
    cardTitles: ['AI 产品与自动化', '知识与 Token 资产', '企业软件与知识库', 'App、小程序与游戏'],
    cardDescriptions: [
      '从一个想法，到可以使用的产品。让提示词、内容和工作流连接起来',
      '把分散的资料整理成知识，让不同项目的 Token 用途清晰可见',
      '从业务流程出发，组合项目、协作和知识模块，构建自己的工作空间',
      '把服务带到更轻巧的屏幕，在移动体验与互动场景中呈现你的想法'
    ],
    serviceLabels: [
      'AI 产品开发',
      'AI 自动化产品',
      'AI 工作流',
      'AI 知识整理服务',
      'Token 资产管理',
      '企业 SaaS 软件定制',
      '企业知识库搭建',
      '软件定制',
      'App 与小程序定制',
      '游戏开发'
    ],
    productPrompt: '把会议记录整理为行动清单',
    productResult: '让想法，成为下一步',
    productItems: ['梳理讨论主题', '提取关键决定', '整理后续行动'],
    workflowPrompt: '把重复任务，连接成工作流',
    workflowTitle: '内容整理工作流',
    workflowNodes: ['输入资料', '提取要点', '整理内容', '生成清单'],
    workflowResult: '从输入到结果，步骤清晰可见',
    knowledgeSources: ['会议笔记', '产品文档', '参考资料'],
    knowledgeTitle: '我的知识集合',
    knowledgeTags: ['产品', '方法', '灵感'],
    knowledgeLink: '让相关内容建立联系',
    tokenTitle: '项目访问范围',
    tokenScopes: ['产品应用', '自动化工作流', '开发与测试'],
    scoped: '独立用途',
    softwareTitles: ['项目工作空间', '团队知识库', '业务工作台'],
    softwareModules: [
      ['项目', '客户', '协作'],
      ['文档', '专题', '检索'],
      ['列表', '详情', '设置']
    ],
    softwareRows: [
      ['产品需求梳理', '设计方案协作', '交付事项整理'],
      ['团队工作规范', '产品使用指南', '项目经验归档'],
      ['业务流程配置', '页面模块组合', '角色视图设计']
    ],
    appTitle: '灵感清单',
    appFeature: '留住每个好想法',
    appItems: ['随手记下灵感', '整理我的收藏'],
    appNote: '轻巧的入口',
    appCollection: '有序的内容',
    gameTitle: '灵感迷宫',
    gameCaption: '探索、互动，发现下一步'
  },
  en: {
    example: 'Product sketch',
    cardTitles: [
      'AI products & automation',
      'Knowledge & Token assets',
      'Software & knowledge bases',
      'Apps, mini programs & games'
    ],
    cardDescriptions: [
      'Turn an idea into a useful product. Connect prompts, content, and workflows in one experience',
      'Organize scattered notes into knowledge, with clear Token purposes for each project',
      'Bring projects, collaboration, and knowledge together around the way your team works',
      'Bring your ideas to smaller screens through mobile experiences and interactive worlds'
    ],
    serviceLabels: [
      'AI product development',
      'AI automation products',
      'AI workflows',
      'AI knowledge organization',
      'Token asset management',
      'Custom enterprise SaaS',
      'Enterprise knowledge bases',
      'Custom software',
      'Apps and mini programs',
      'Game development'
    ],
    productPrompt: 'Turn meeting notes into action items',
    productResult: 'Give every idea a next step',
    productItems: [
      'Group discussion topics',
      'Extract key decisions',
      'Organize follow-up actions'
    ],
    workflowPrompt: 'Connect repeat tasks into a workflow',
    workflowTitle: 'Content workflow',
    workflowNodes: ['Input', 'Extract', 'Organize', 'Create'],
    workflowResult: 'A clear path from input to result',
    knowledgeSources: ['Notes', 'Docs', 'Sources'],
    knowledgeTitle: 'My knowledge collection',
    knowledgeTags: ['Product', 'Methods', 'Ideas'],
    knowledgeLink: 'Connect related ideas',
    tokenTitle: 'Project access scopes',
    tokenScopes: ['Product app', 'Automated workflow', 'Development & testing'],
    scoped: 'Own purpose',
    softwareTitles: ['Project workspace', 'Team knowledge', 'Business workspace'],
    softwareModules: [
      ['Projects', 'Clients', 'Team'],
      ['Docs', 'Topics', 'Search'],
      ['List', 'Detail', 'Settings']
    ],
    softwareRows: [
      ['Product requirements', 'Design collaboration', 'Delivery checklist'],
      ['Team conventions', 'Product guides', 'Project learnings'],
      ['Workflow configuration', 'Page composition', 'Role-based views']
    ],
    appTitle: 'Idea notebook',
    appFeature: 'Keep your next great idea',
    appItems: ['Capture a thought', 'Organize collections'],
    appNote: 'A lighter entry',
    appCollection: 'Ideas, organized',
    gameTitle: 'Idea maze',
    gameCaption: 'Explore and discover the next step'
  }
}
const copy = computed(() => text[props.locale])
const cards = computed(() => {
  const first = props.groups[0]?.items ?? []
  const second = props.groups[1]?.items ?? []
  const fallback = copy.value.serviceLabels
  return [
    {
      id: 'ai',
      mark: '✦',
      tabs: [first[0] || fallback[0], first[1] || fallback[1], first[3] || fallback[2]]
    },
    { id: 'knowledge', mark: '▱', tabs: [first[4] || fallback[3], first[5] || fallback[4]] },
    {
      id: 'enterprise',
      mark: '▦',
      tabs: [second[0] || fallback[5], second[1] || fallback[6], second[2] || fallback[7]]
    },
    { id: 'apps', mark: '◇', tabs: [second[3] || fallback[8], second[4] || fallback[9]] }
  ].map((card, index) => ({
    ...card,
    title: copy.value.cardTitles[index],
    description: copy.value.cardDescriptions[index]
  }))
})

const root = ref<HTMLElement | null>(null)
const selections = ref([0, 0, 0, 0])
const mounted = ref(false)
const cardsInView = ref([false, false, false, false])
const pageVisible = ref(false)
const reducedMotion = ref(false)
const hoveredCard = ref<number | null>(null)
const focusedCard = ref<number | null>(null)
const manualAnnouncement = ref('')
const gamePath = [5, 11, 10, 16, 15, 21]
const motionEnabled = computed(() => mounted.value && pageVisible.value && !reducedMotion.value)
const isPlaying = computed(() => cards.value.some((_, index) => cardIsPlaying(index)))
let timer: number | undefined
let observer: IntersectionObserver | undefined
let media: MediaQueryList | null = null
let stopMedia: (() => void) | undefined
let rotationCursor = 0

function selection(cardIndex: number) {
  return Math.min(selections.value[cardIndex] ?? 0, cards.value[cardIndex].tabs.length - 1)
}

function cardMotionEnabled(cardIndex: number) {
  return motionEnabled.value && cardsInView.value[cardIndex]
}

function cardIsPlaying(cardIndex: number) {
  return (
    cardMotionEnabled(cardIndex) &&
    hoveredCard.value !== cardIndex &&
    focusedCard.value !== cardIndex
  )
}

function stopTimer() {
  if (timer !== undefined) window.clearTimeout(timer)
  timer = undefined
}

function scheduleNext() {
  stopTimer()
  if (!isPlaying.value) return
  timer = window.setTimeout(() => {
    timer = undefined
    if (!isPlaying.value) return
    for (let offset = 0; offset < cards.value.length; offset += 1) {
      const index = (rotationCursor + offset) % cards.value.length
      if (!cardIsPlaying(index)) continue
      selections.value[index] = (selection(index) + 1) % cards.value[index].tabs.length
      rotationCursor = (index + 1) % cards.value.length
      break
    }
    scheduleNext()
  }, 3600)
}

function selectScene(cardIndex: number, tabIndex: number) {
  selections.value[cardIndex] = tabIndex
  manualAnnouncement.value = cards.value[cardIndex].tabs[tabIndex]
  scheduleNext()
}

function handleButtonPointerEnter(event: PointerEvent, cardIndex: number) {
  if (event.pointerType !== 'touch') hoveredCard.value = cardIndex
}

function handleButtonBlur(event: FocusEvent) {
  const target = event.relatedTarget
  const card =
    target instanceof Element && target.matches('.home-service-tabs button')
      ? target.closest<HTMLElement>('[data-service-index]')
      : null
  focusedCard.value = card && root.value?.contains(card) ? Number(card.dataset.serviceIndex) : null
}

function hideLeavingScene(element: Element) {
  element.setAttribute('aria-hidden', 'true')
  if (element instanceof HTMLElement) element.style.setProperty('--service-play-state', 'paused')
}

function handleVisibility() {
  pageVisible.value = document.visibilityState !== 'hidden'
}

function handleMotionChange() {
  reducedMotion.value = media?.matches ?? false
}

watch(isPlaying, scheduleNext, { flush: 'sync' })

onMounted(() => {
  media = getReducedMotionQuery()
  reducedMotion.value = media?.matches ?? true
  stopMedia = listenToMediaQuery(media, handleMotionChange)
  handleVisibility()
  document.addEventListener('visibilitychange', handleVisibility)
  mounted.value = true
  if (typeof IntersectionObserver === 'function') {
    observer = new IntersectionObserver(
      (entries) => {
        if (!mounted.value) return
        for (const entry of entries) {
          const index = Number((entry.target as HTMLElement).dataset.serviceIndex)
          if (Number.isInteger(index) && index >= 0 && index < cards.value.length) {
            cardsInView.value[index] = entry.isIntersecting
          }
        }
      },
      { threshold: 0 }
    )
    root.value?.querySelectorAll('.home-service-card').forEach((card) => observer?.observe(card))
  }
})

onBeforeUnmount(() => {
  mounted.value = false
  stopTimer()
  observer?.disconnect()
  stopMedia?.()
  document.removeEventListener('visibilitychange', handleVisibility)
})
</script>

<style scoped>
.home-services {
  --service-accent: var(--home-accent, var(--prism-mint-ink));
  --service-tint: color-mix(in srgb, var(--service-accent) 9%, var(--prism-panel));
  --service-line: var(--home-line, var(--prism-border));
  min-width: 0;
  color: var(--prism-text);
}
.home-services-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 22px;
}
.home-service-card {
  position: relative;
  isolation: isolate;
  display: flex;
  min-width: 0;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--home-glass-edge, var(--service-line));
  border-radius: 22px;
  background: var(--prism-panel);
  background: var(--home-glass-bg, color-mix(in srgb, var(--prism-panel) 82%, transparent));
  box-shadow: var(
    --home-glass-shadow,
    inset 0 1px 0 var(--prism-highlight),
    0 18px 42px -35px var(--prism-shadow-color)
  );
  -webkit-backdrop-filter: blur(var(--home-glass-blur, 16px)) saturate(115%);
  backdrop-filter: blur(var(--home-glass-blur, 16px)) saturate(115%);
  transition:
    transform 220ms ease,
    border-color 220ms ease;
}
.home-service-card::before {
  position: absolute;
  z-index: 3;
  inset: 0;
  border: 1px solid transparent;
  border-top-color: var(--home-glass-shine, var(--prism-highlight));
  border-radius: inherit;
  pointer-events: none;
  content: '';
}
/* Share the preview/content tracks so larger fonts stay aligned across a row.
   The flex layout above remains the fallback for browsers without subgrid. */
@supports (grid-template-rows: subgrid) {
  .home-service-card {
    display: grid;
    grid-row: span 2;
    grid-template-rows: subgrid;
    row-gap: 0;
  }
}
@media (hover: hover) {
  .home-service-card:hover {
    border-color: color-mix(in srgb, var(--service-accent) 28%, var(--service-line));
    transform: translateY(-2px);
  }
}
.home-service-scene {
  position: relative;
  display: grid;
  min-height: 290px;
  flex-shrink: 0;
  grid-template-rows: auto minmax(246px, auto);
  overflow: hidden;
  border-bottom: 1px solid var(--service-line);
  background:
    radial-gradient(
      ellipse at 50% 115%,
      color-mix(in srgb, var(--service-accent) 10%, transparent),
      transparent 72%
    ),
    color-mix(in srgb, var(--home-panel, var(--prism-soft)) 72%, transparent);
}
.home-service-scene::before {
  position: absolute;
  top: -85px;
  left: -45px;
  width: 245px;
  height: 245px;
  border: 1px solid color-mix(in srgb, var(--service-accent) 10%, transparent);
  border-radius: 50%;
  background: radial-gradient(
    circle at 70% 70%,
    color-mix(in srgb, var(--service-accent) 7%, transparent),
    transparent 70%
  );
  pointer-events: none;
  content: '';
}
.home-service-scene::after {
  position: absolute;
  right: -65px;
  bottom: -155px;
  width: 320px;
  height: 270px;
  border: 1px solid color-mix(in srgb, var(--service-accent) 10%, transparent);
  border-radius: 50%;
  background: linear-gradient(
    140deg,
    var(--home-glass-shine, var(--prism-highlight)),
    transparent 60%
  );
  pointer-events: none;
  transform: rotate(-20deg);
  content: '';
}
.home-service-scene-heading {
  position: relative;
  z-index: 2;
  display: flex;
  min-height: 44px;
  align-items: center;
  gap: 7px;
  padding: 0 20px;
  color: var(--prism-muted);
  font-size: 11px;
}
.home-service-scene-mark {
  color: var(--service-accent);
  font-size: 15px;
}
.home-service-scene-dots {
  margin-left: auto;
  font-size: 21px;
  letter-spacing: 1px;
}
.home-service-scene-body {
  position: relative;
  z-index: 1;
  display: grid;
  min-width: 0;
  grid-area: 2 / 1;
  grid-template-columns: minmax(0, 1fr);
  align-items: center;
  padding: 12px 34px 24px;
}
.home-service-card-content {
  position: relative;
  display: flex;
  min-height: 222px;
  flex: 1;
  flex-direction: column;
  padding: 25px 28px 26px;
}
.home-service-card-number {
  position: absolute;
  top: 28px;
  right: 27px;
  color: var(--prism-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}
.home-service-card h3 {
  margin: 0 28px 10px 0;
  font-size: 21px;
  font-weight: 650;
  letter-spacing: -0.035em;
  line-height: 1.45;
}
.home-service-card-content > p {
  max-width: 40ch;
  margin: 0 0 22px;
  color: var(--prism-body);
  font-size: 13px;
  line-height: 1.8;
}
.home-service-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: auto;
}
.home-service-tabs button {
  display: inline-flex;
  min-height: 34px;
  align-items: center;
  gap: 6px;
  padding: 7px 10px;
  border: 1px solid var(--service-line);
  border-radius: 7px;
  background: transparent;
  color: var(--prism-body);
  cursor: pointer;
  font: inherit;
  font-size: 11px;
  line-height: 1.45;
  text-align: left;
  transition:
    color 160ms ease,
    border-color 160ms ease,
    background-color 160ms ease;
}
.home-service-tabs button > span {
  width: 4px;
  height: 4px;
  flex: 0 0 auto;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.5;
}
.home-service-tabs button[aria-pressed='true'] {
  border-color: color-mix(in srgb, var(--service-accent) 38%, var(--service-line));
  background: var(--service-tint);
  color: var(--prism-link, var(--service-accent));
}
.home-service-tabs button[aria-pressed='true'] > span {
  opacity: 1;
}
.home-service-tabs button:hover {
  border-color: var(--service-accent);
  color: var(--prism-link, var(--service-accent));
}
.home-service-tabs button:focus-visible {
  outline: 2px solid var(--service-accent);
  outline-offset: 3px;
}
.service-mini-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
  font-size: 12px;
  font-weight: 600;
}
.service-assistant {
  width: 100%;
  max-width: 350px;
  margin-inline: auto;
}
.service-prompt {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  width: fit-content;
  max-width: 94%;
  margin: 0 0 13px auto;
  padding: 10px 12px;
  border: 1px solid var(--service-line);
  border-radius: 10px 10px 3px 10px;
  background: var(--prism-panel);
  font-size: 11px;
  line-height: 1.6;
  box-shadow: 0 4px 12px -10px var(--prism-shadow-color);
}
.service-prompt > span {
  color: var(--service-accent);
}
.service-answer {
  padding: 13px 16px;
  border: 1px solid var(--service-line);
  border-radius: 12px;
  background: var(--prism-panel);
  box-shadow: 0 12px 24px -20px var(--prism-shadow-color);
}
.service-answer-heading {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 10px;
  font-size: 11px;
  font-weight: 600;
}
.service-answer-heading > span {
  color: var(--service-accent);
  font-size: 15px;
}
.service-answer-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 7px;
  color: var(--prism-body);
  font-size: 10px;
}
.service-small-check {
  display: grid;
  min-width: 16px;
  min-height: 16px;
  flex: 0 0 auto;
  place-items: center;
  border: 1px solid color-mix(in srgb, var(--service-accent) 20%, var(--service-line));
  border-radius: 4px;
  background: var(--service-tint);
  color: var(--prism-link, var(--service-accent));
  font-size: 9px;
  line-height: 1.4;
}
.service-composer {
  display: flex;
  height: 25px;
  align-items: center;
  gap: 5px;
  padding: 9px 2px 0;
}
.service-composer > i {
  width: 33px;
  height: 3px;
  border-radius: 3px;
  background: var(--service-line);
}
.service-composer > i + i {
  width: 20px;
}
.service-composer > span {
  display: grid;
  width: 20px;
  height: 20px;
  margin-left: auto;
  place-items: center;
  border-radius: 5px;
  background: var(--service-accent);
  color: var(--prism-panel);
  font-size: 13px;
}
.service-workflow {
  width: 100%;
  max-width: 355px;
  margin-inline: auto;
  padding: 19px 18px;
  border: 1px solid var(--service-line);
  border-radius: 13px;
  background: var(--prism-panel);
  box-shadow: 0 14px 24px -22px var(--prism-shadow-color);
}
.service-workflow-nodes {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin: 24px -6px 22px;
}
.service-workflow-node {
  position: relative;
  display: grid;
  min-width: 0;
  justify-items: center;
  gap: 10px;
  color: var(--prism-body);
  font-size: 9px;
  text-align: center;
}
.service-node-icon {
  position: relative;
  z-index: 1;
  display: grid;
  width: 36px;
  height: 36px;
  place-items: center;
  border: 1px solid var(--service-line);
  border-radius: 10px;
  background: var(--prism-panel);
  color: var(--service-accent);
  font-size: 17px;
}
.service-node-icon.is-accent {
  border-color: var(--service-accent);
  background: var(--service-tint);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--service-accent) 6%, transparent);
}
.service-workflow-node > i {
  position: absolute;
  top: 18px;
  left: 75%;
  width: 50%;
  height: 1px;
  overflow: hidden;
  background: var(--service-line);
}
.service-workflow-result {
  display: flex;
  gap: 6px;
  padding-top: 11px;
  border-top: 1px solid var(--service-line);
  color: var(--prism-muted);
  font-size: 10px;
}
.service-workflow-result > span {
  color: var(--service-accent);
}
.service-knowledge {
  position: relative;
  width: 100%;
  max-width: 340px;
  min-height: 185px;
  margin-inline: auto;
}
.service-note-stack {
  display: flex;
  align-items: flex-start;
  justify-content: center;
  gap: 7px;
  padding: 4px 5px 0;
}
.service-note-stack > span {
  display: flex;
  width: 31%;
  min-height: 58px;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 8px 4px;
  border: 1px solid var(--service-line);
  border-radius: 7px;
  background: var(--prism-panel);
  color: var(--prism-body);
  font-size: 9px;
  transform: rotate(calc((var(--note-order) - 1) * 6deg));
}
.service-note-stack i {
  color: var(--service-accent);
  font-size: 17px;
  font-style: normal;
  line-height: 1;
}
.service-collection {
  position: relative;
  z-index: 1;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 9px;
  margin: -5px 7px 0;
  padding: 18px;
  border: 1px solid var(--service-line);
  border-radius: 12px;
  background: var(--prism-panel);
  box-shadow: 0 16px 22px -20px var(--prism-shadow-color);
}
.service-folder {
  color: var(--service-accent);
  font-size: 25px;
  line-height: 1;
}
.service-collection strong {
  font-size: 11px;
  font-weight: 600;
}
.service-collection-tags {
  display: flex;
  width: 100%;
  flex-wrap: wrap;
  gap: 5px;
}
.service-collection-tags > span {
  padding: 4px 8px;
  border: 1px solid var(--service-line);
  border-radius: 5px;
  background: var(--service-tint);
  color: var(--prism-link, var(--service-accent));
  font-size: 9px;
}
.service-link-row {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-top: 2px;
  color: var(--prism-muted);
  font-size: 9px;
}
.service-link-row > i {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--service-accent);
}
.service-tokens {
  width: 100%;
  max-width: 330px;
  margin-inline: auto;
  padding: 17px 19px 10px;
  border: 1px solid var(--service-line);
  border-radius: 12px;
  background: var(--prism-panel);
  box-shadow: 0 15px 24px -22px var(--prism-shadow-color);
}
.service-tokens .service-mini-title {
  margin-bottom: 11px;
}
.service-tokens .service-mini-title > span {
  color: var(--service-accent);
  font-size: 17px;
}
.service-key {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 9px;
  padding: 9px 10px;
  border: 1px solid var(--service-line);
  border-radius: 6px;
  background: var(--prism-soft);
  color: var(--prism-muted);
  font-family: monospace;
  font-size: 10px;
}
.service-key > i {
  font-style: normal;
  letter-spacing: 1px;
}
.service-key > span:last-child {
  margin-left: auto;
}
.service-token-scope {
  position: relative;
  isolation: isolate;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 7px;
  min-height: 28px;
  color: var(--prism-body);
  font-size: 10px;
  line-height: 1.5;
}
.service-token-scope > span:nth-child(2) {
  min-width: 0;
  overflow-wrap: anywhere;
}
.service-token-scope-icon {
  color: var(--service-accent);
  font-size: 14px;
}
.service-token-tag {
  margin-left: auto;
  padding: 3px 6px;
  border-radius: 4px;
  background: var(--service-tint);
  color: var(--prism-link, var(--service-accent));
  font-size: 8px;
  white-space: nowrap;
}
.service-software {
  display: grid;
  width: 100%;
  max-width: 375px;
  grid-template-columns: 37px minmax(0, 1fr);
  margin-inline: auto;
  overflow: hidden;
  border: 1px solid var(--service-line);
  border-radius: 11px;
  background: var(--prism-panel);
  box-shadow: 0 16px 26px -22px var(--prism-shadow-color);
}
.service-software-sidebar {
  display: flex;
  align-items: center;
  flex-direction: column;
  gap: 14px;
  padding: 14px 8px;
  border-right: 1px solid var(--service-line);
  background: var(--prism-soft);
}
.service-software-logo {
  color: var(--service-accent);
  font-size: 13px;
  font-weight: 750;
}
.service-software-sidebar > i {
  width: 10px;
  height: 8px;
  border: 1px solid var(--prism-muted);
  border-radius: 2px;
  opacity: 0.5;
}
.service-software-sidebar > .is-selected {
  border-color: var(--service-accent);
  background: var(--service-accent);
  opacity: 1;
}
.service-software-content {
  min-width: 0;
  padding: 14px 14px 8px;
}
.service-software-topline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 5px;
  margin-bottom: 13px;
}
.service-software-topline > strong {
  font-size: 11px;
  font-weight: 600;
}
.service-software-topline > span {
  display: grid;
  width: 17px;
  height: 17px;
  place-items: center;
  border-radius: 4px;
  background: var(--service-tint);
  color: var(--service-accent);
  font-size: 12px;
}
.service-software-modules {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
  margin-bottom: 9px;
}
.service-software-modules > span {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 10px 3px;
  border: 1px solid var(--service-line);
  border-radius: 5px;
  color: var(--prism-body);
  font-size: 9px;
}
.service-software-modules i {
  color: var(--service-accent);
  font-size: 11px;
  font-style: normal;
}
.service-software-list > div {
  position: relative;
  isolation: isolate;
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 27px;
  padding-block: 5px;
  border-top: 1px solid var(--service-line);
  color: var(--prism-body);
  font-size: 9px;
  line-height: 1.5;
}
.service-software-list > div > span:not(.service-software-arrow) {
  min-width: 0;
  overflow-wrap: anywhere;
}
.service-software-list i {
  display: grid;
  min-width: 16px;
  min-height: 16px;
  flex: 0 0 auto;
  place-items: center;
  border-radius: 3px;
  background: var(--prism-soft);
  color: var(--prism-muted);
  font-size: 8px;
  font-style: normal;
  line-height: 1.4;
}
.service-software-arrow {
  flex: 0 0 auto;
  margin-left: auto;
  color: var(--prism-muted);
}
.service-app {
  position: relative;
  width: 100%;
  max-width: 355px;
  margin-inline: auto;
}
.service-phone {
  position: relative;
  width: 190px;
  max-width: 100%;
  min-height: 210px;
  margin-inline: auto;
  padding: 19px 11px 9px;
  border: 3px solid var(--service-line);
  border-radius: 22px 22px 8px 8px;
  background: var(--prism-panel);
  box-shadow: 0 14px 25px -21px var(--prism-shadow-color);
}
.service-phone-camera {
  position: absolute;
  top: 5px;
  left: calc(50% - 14px);
  width: 28px;
  height: 4px;
  border-radius: 4px;
  background: var(--service-line);
}
.service-phone-header {
  display: flex;
  justify-content: space-between;
  gap: 4px;
  margin-bottom: 10px;
  font-size: 10px;
  font-weight: 600;
}
.service-phone-header > span:last-child {
  color: var(--service-accent);
}
.service-phone-feature {
  display: flex;
  min-height: 67px;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  margin-bottom: 6px;
  padding: 9px;
  border: 1px solid color-mix(in srgb, var(--service-accent) 17%, var(--service-line));
  border-radius: 7px;
  background: var(--service-tint);
}
.service-phone-feature > span {
  color: var(--service-accent);
  font-size: 17px;
  line-height: 1;
}
.service-phone-feature > strong {
  font-size: 9px;
  font-weight: 500;
}
.service-phone-feature > i {
  width: 65%;
  height: 3px;
  border-radius: 2px;
  background: color-mix(in srgb, var(--service-accent) 18%, transparent);
}
.service-phone-item {
  display: flex;
  align-items: center;
  gap: 5px;
  min-height: 26px;
  padding-block: 5px;
  border-bottom: 1px solid var(--service-line);
  color: var(--prism-body);
  font-size: 8px;
  line-height: 1.5;
}
.service-phone-item > span:first-child {
  flex: 0 0 auto;
  color: var(--service-accent);
  font-size: 12px;
}
.service-phone-item-label {
  min-width: 0;
  flex: 1;
  overflow-wrap: anywhere;
}
.service-phone-item > i {
  flex: 0 0 auto;
  margin-left: auto;
  color: var(--prism-muted);
  font-style: normal;
}
.service-phone-nav {
  display: flex;
  justify-content: space-around;
  padding-top: 10px;
  color: var(--prism-muted);
  font-size: 12px;
}
.service-phone-nav > span:first-child {
  color: var(--service-accent);
}
.service-app-note {
  position: absolute;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 9px 10px;
  border: 1px solid var(--service-line);
  border-radius: 8px;
  background: var(--prism-panel);
  color: var(--prism-body);
  font-size: 9px;
  box-shadow: 0 5px 15px -13px var(--prism-shadow-color);
}
.service-app-note > i {
  color: var(--service-accent);
  font-size: 14px;
  font-style: normal;
}
.service-app-note-first {
  top: 37px;
  left: 0;
  transform: rotate(-4deg);
}
.service-app-note-last {
  right: 0;
  bottom: 28px;
  transform: rotate(4deg);
}
.service-game {
  width: 100%;
  max-width: 310px;
  margin-inline: auto;
  padding: 13px 16px 10px;
  border: 1px solid var(--service-line);
  border-radius: 12px;
  background: var(--prism-panel);
  box-shadow: 0 16px 25px -22px var(--prism-shadow-color);
}
.service-game-topline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  margin-bottom: 12px;
  font-size: 10px;
  font-weight: 600;
}
.service-game-topline > span:last-child {
  color: var(--service-accent);
  letter-spacing: 2px;
}
.service-game-board {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 4px;
}
.service-game-board > span {
  display: grid;
  height: 24px;
  place-items: center;
  border: 1px solid var(--service-line);
  border-radius: 4px;
  background: var(--prism-soft);
  font-size: 14px;
}
.service-game-board > .is-path {
  border-color: color-mix(in srgb, var(--service-accent) 20%, var(--service-line));
  background: var(--service-tint);
}
.service-game-board > .is-player {
  border-color: var(--service-accent);
  background: var(--service-accent);
  color: var(--prism-panel);
}
.service-game-board > .is-goal {
  color: var(--service-accent);
}
.service-game-caption {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  color: var(--prism-muted);
  font-size: 9px;
}
.service-game-caption > span:first-child {
  color: var(--service-accent);
  font-size: 14px;
}
.service-game-caption > span:last-child {
  margin-left: auto;
}
.home-service-scene-body
  :is(
    .service-prompt,
    .service-answer,
    .service-workflow,
    .service-collection,
    .service-tokens,
    .service-software,
    .service-phone,
    .service-app-note,
    .service-game
  ) {
  background: color-mix(in srgb, var(--prism-panel) 84%, transparent);
  box-shadow:
    inset 0 1px 0 var(--home-glass-shine, var(--prism-highlight)),
    0 14px 26px -23px var(--prism-shadow-color);
}
.is-motion-enabled :is(.service-answer-row, .service-software-modules > span, .service-phone-item) {
  animation: service-content-build 5200ms ease infinite;
  animation-delay: calc(var(--motion-order, 0) * 360ms);
  animation-play-state: var(--service-play-state, paused);
}
.service-node-icon::after {
  position: absolute;
  inset: -4px;
  border: 1px solid var(--service-accent);
  border-radius: 13px;
  opacity: 0;
  pointer-events: none;
  content: '';
}
.is-motion-enabled .service-node-icon::after {
  animation: service-node-connect 5200ms ease infinite;
  animation-delay: calc(var(--motion-order, 0) * 650ms);
  animation-play-state: var(--service-play-state, paused);
}
.service-workflow-node > i::after {
  display: block;
  width: 65%;
  height: 100%;
  background: var(--service-accent);
  opacity: 0;
  content: '';
}
.is-motion-enabled .service-workflow-node > i::after {
  animation: service-connection-flow 2600ms ease-in-out infinite;
  animation-delay: calc(var(--motion-order, 0) * 500ms);
  animation-play-state: var(--service-play-state, paused);
}
.is-motion-enabled .service-note-stack > span {
  animation: service-file-archive 5800ms ease-in-out infinite;
  animation-delay: calc(var(--note-order, 0) * 450ms);
  animation-play-state: var(--service-play-state, paused);
}
.service-token-scope::before,
.service-software-list > div::before {
  position: absolute;
  z-index: -1;
  inset: 3px -5px;
  border-radius: 5px;
  background: linear-gradient(
    90deg,
    color-mix(in srgb, var(--service-accent) 16%, transparent),
    color-mix(in srgb, var(--service-accent) 4%, transparent)
  );
  opacity: 0;
  transform-origin: left;
  pointer-events: none;
  content: '';
}
.is-motion-enabled :is(.service-token-scope, .service-software-list > div)::before {
  animation: service-row-scan 5400ms ease-in-out infinite;
  animation-delay: calc(var(--motion-order, 0) * 650ms);
  animation-play-state: var(--service-play-state, paused);
}
.service-phone-feature > i {
  transform-origin: left;
}
.is-motion-enabled .service-phone-feature > i {
  animation: service-progress-fill 4800ms ease-in-out infinite;
  animation-play-state: var(--service-play-state, paused);
}
.service-app-note-first {
  --note-rotation: -4deg;
}
.service-app-note-last {
  --note-rotation: 4deg;
}
.is-motion-enabled .service-app-note {
  animation: service-app-float 5400ms ease-in-out infinite;
  animation-play-state: var(--service-play-state, paused);
}
.is-motion-enabled .service-app-note-last {
  animation-delay: -1800ms;
}
.service-game-board > span {
  position: relative;
  isolation: isolate;
}
.service-game-board > .is-path::after {
  position: absolute;
  z-index: -1;
  inset: 1px;
  border-radius: 3px;
  background: var(--service-accent);
  opacity: 0;
  pointer-events: none;
  content: '';
}
.is-motion-enabled .service-game-board > .is-path::after {
  animation: service-game-path 4000ms ease-in-out infinite;
  animation-delay: calc(var(--path-order, 0) * 250ms);
  animation-play-state: var(--service-play-state, paused);
}
.is-motion-enabled .service-game-board > .is-player {
  animation: service-player-step 2400ms ease-in-out infinite;
  animation-play-state: var(--service-play-state, paused);
}
@keyframes service-content-build {
  0%,
  8% {
    opacity: 0.35;
    transform: translateY(6px);
  }
  24%,
  78% {
    opacity: 1;
    transform: translateY(0);
  }
  92%,
  100% {
    opacity: 0.35;
    transform: translateY(6px);
  }
}
@keyframes service-node-connect {
  0%,
  8%,
  70%,
  100% {
    opacity: 0;
    transform: scale(0.9);
  }
  20%,
  42% {
    opacity: 0.75;
    transform: scale(1);
  }
}
@keyframes service-connection-flow {
  0%,
  12% {
    opacity: 0;
    transform: translateX(-110%);
  }
  28%,
  55% {
    opacity: 0.85;
  }
  78%,
  100% {
    opacity: 0;
    transform: translateX(180%);
  }
}
@keyframes service-file-archive {
  0%,
  10%,
  88%,
  100% {
    opacity: 1;
    transform: translateY(-5px) rotate(calc((var(--note-order) - 1) * 6deg));
  }
  45%,
  66% {
    opacity: 0.3;
    transform: translateY(22px) rotate(0deg) scale(0.94);
  }
}
@keyframes service-row-scan {
  0%,
  8%,
  80%,
  100% {
    opacity: 0;
    transform: scaleX(0.2);
  }
  22%,
  48% {
    opacity: 1;
    transform: scaleX(1);
  }
  64% {
    opacity: 0;
    transform: scaleX(1);
  }
}
@keyframes service-progress-fill {
  0%,
  10%,
  100% {
    opacity: 0.6;
    transform: scaleX(0.2);
  }
  55%,
  80% {
    opacity: 1;
    transform: scaleX(1);
  }
}
@keyframes service-app-float {
  0%,
  100% {
    transform: translateY(3px) rotate(var(--note-rotation));
  }
  50% {
    transform: translateY(-4px) rotate(var(--note-rotation));
  }
}
@keyframes service-game-path {
  0%,
  8%,
  58%,
  100% {
    opacity: 0;
    transform: scale(0.65);
  }
  22%,
  36% {
    opacity: 0.28;
    transform: scale(1);
  }
}
@keyframes service-player-step {
  0%,
  40%,
  100% {
    transform: translateY(0);
  }
  22% {
    transform: translateY(-3px);
  }
}
.home-service-directory {
  display: grid;
  grid-template-columns: 1.1fr 1fr;
  gap: 32px;
  margin-top: 28px;
  padding: 23px 0 0;
  border-top: 1px solid var(--service-line);
}
.home-services .home-service-directory-group.prism-service-panel {
  min-width: 0;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
}
.home-service-directory h4 {
  margin: 0 0 11px;
  color: var(--prism-body);
  font-size: 12px;
  font-weight: 600;
}
.home-services .home-service-directory ul {
  display: flex;
  flex-wrap: wrap;
  gap: 7px 15px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.home-services .home-service-directory li {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--prism-muted);
  font-size: 11px;
  line-height: 1.6;
}
.home-service-directory li::before {
  width: 3px;
  height: 3px;
  flex: 0 0 auto;
  border-radius: 50%;
  background: var(--service-accent);
  content: '';
}
.home-service-announcement {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
}
.service-scene-enter-active,
.service-scene-leave-active {
  transition:
    opacity 260ms ease,
    transform 260ms ease;
}
.service-scene-enter-from {
  opacity: 0;
  transform: translateY(9px);
}
.service-scene-leave-to {
  opacity: 0;
  transform: translateY(-7px);
}
@media (max-width: 900px) {
  .home-service-scene-body {
    padding-right: 22px;
    padding-left: 22px;
  }
  .home-service-card-content {
    padding: 23px 22px;
  }
  .home-service-card h3 {
    font-size: 19px;
  }
  .service-app-note-first {
    left: -6px;
  }
  .service-app-note-last {
    right: -6px;
  }
}
@media (max-width: 680px) {
  .home-services-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
  }
  .home-service-card-content {
    min-height: 0;
  }
  .home-service-card-content > p {
    max-width: none;
    margin-bottom: 18px;
  }
  .home-service-tabs button {
    min-height: 40px;
    padding: 8px 11px;
    font-size: 11px;
  }
  .home-service-directory {
    grid-template-columns: minmax(0, 1fr);
    gap: 22px;
  }
  .home-services .home-service-directory li {
    font-size: 12px;
  }
  .service-app-note-first {
    left: 0;
  }
  .service-app-note-last {
    right: 0;
  }
}
@media (max-width: 370px) {
  .home-service-scene-body {
    padding-right: 17px;
    padding-left: 17px;
  }
  .home-service-card-content {
    padding: 20px 18px;
  }
  .home-service-card-number {
    top: 24px;
    right: 19px;
  }
  .service-app-note {
    max-width: 100px;
    padding: 8px;
    font-size: 8px;
  }
  .service-software-content {
    padding-right: 9px;
    padding-left: 9px;
  }
  .service-software-modules > span {
    gap: 3px;
    font-size: 8px;
  }
  .service-token-tag {
    font-size: 7px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .home-service-card,
  .home-service-card:hover {
    transform: none;
    transition: none;
  }
  .home-service-card .home-service-scene *,
  .home-service-card .home-service-scene *::before,
  .home-service-card .home-service-scene *::after {
    animation: none !important;
  }
  .home-service-tabs button,
  .service-scene-enter-active,
  .service-scene-leave-active {
    transition: none;
  }
}
</style>
