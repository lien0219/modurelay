<template>
  <section
    ref="root"
    class="home-integration-demo"
    :class="{ 'is-playing': isPlaying, 'is-motion-enabled': motionEnabled }"
    :style="{ '--integration-play-state': isPlaying ? 'running' : 'paused' }"
    :aria-label="copy.label"
    @pointerleave="hovered = false"
    @focusin="focused = true"
    @focusout="onFocusOut"
  >
    <div class="integration-layout">
      <div class="integration-steps" role="group" :aria-label="copy.stepsLabel">
        <button
          v-for="(step, index) in copy.steps"
          :key="index"
          type="button"
          class="integration-step"
          :class="{ 'is-active': activeStep === index }"
          :aria-pressed="activeStep === index"
          @pointerenter="onPointerEnter"
          @pointerleave="hovered = false"
          @click="selectStep(index)"
        >
          <span class="integration-step-number" aria-hidden="true">0{{ index + 1 }}</span>
          <span class="integration-step-content">
            <strong>{{ step.title }}</strong>
            <span>{{ step.description }}</span>
          </span>
          <span class="integration-step-arrow" aria-hidden="true">↗</span>
          <span v-if="activeStep === index" class="integration-step-progress" aria-hidden="true">
            <i :key="cycle"></i>
          </span>
          <span
            v-if="index < copy.steps.length - 1"
            class="integration-step-connector"
            aria-hidden="true"
          >
            <i></i>
          </span>
        </button>
      </div>

      <div class="integration-editor">
        <div class="integration-editor-header">
          <div class="integration-tabs" role="tablist" :aria-label="copy.languages">
            <button
              v-for="(language, index) in languages"
              :id="panelId + '-' + language.id"
              :key="language.id"
              type="button"
              role="tab"
              :aria-selected="selectedLanguage === language.id"
              :aria-controls="panelId"
              :tabindex="selectedLanguage === language.id ? 0 : -1"
              @pointerenter="onPointerEnter"
              @pointerleave="hovered = false"
              @click="selectLanguage(language.id)"
              @keydown="onTabKeydown($event, index)"
            >
              {{ language.label }}
            </button>
          </div>
          <button
            type="button"
            class="integration-copy"
            :aria-label="copy.copy"
            @pointerenter="onPointerEnter"
            @pointerleave="hovered = false"
            @click="copyCode"
          >
            <svg viewBox="0 0 18 18" width="15" height="15" fill="none" aria-hidden="true">
              <path
                v-if="copyState === 'copied'"
                d="m4 9 3 3 7-7"
                stroke="currentColor"
                stroke-width="1.5"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
              <g v-else stroke="currentColor" stroke-width="1.3">
                <rect x="6" y="6" width="8.5" height="9" rx="1.5" />
                <path
                  d="M11.5 4.5V4A1.5 1.5 0 0 0 10 2.5H4A1.5 1.5 0 0 0 2.5 4v6A1.5 1.5 0 0 0 4 11.5h.5"
                />
              </g>
            </svg>
            <span>{{ copyState === 'copied' ? copy.copiedShort : copy.copy }}</span>
          </button>
        </div>
        <div
          :id="panelId"
          class="integration-code-panel"
          role="tabpanel"
          :aria-labelledby="panelId + '-' + selectedLanguage"
          tabindex="0"
          @pointerenter="onPointerEnter"
          @pointerleave="hovered = false"
        >
          <span :key="cycle" class="integration-code-scan" aria-hidden="true"></span>
          <pre :key="selectedLanguage" class="integration-code-scroller"><code><span
              v-for="(line, index) in highlightedLines"
              :key="index"
              class="integration-code-line"
              :class="{ 'is-highlighted': line.step === activeStep }"
            ><span class="integration-code-number" aria-hidden="true">{{ index + 1 }}</span><span class="integration-code-text"><span
              v-for="(token, tokenIndex) in line.tokens"
              :key="tokenIndex"
              :class="'integration-token-' + token.kind"
            >{{ token.text }}</span></span></span></code></pre>
        </div>
        <div class="integration-editor-footer">
          <span class="integration-filename">{{ activeLanguage.file }}</span>
          <span class="integration-copy-status" aria-live="polite" aria-atomic="true">
            {{ copyState === 'copied' ? copy.copied : copyState === 'failed' ? copy.failed : '' }}
          </span>
          <span class="integration-version">/v1</span>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, getCurrentInstance, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

const props = withDefaults(defineProps<{ locale?: 'zh' | 'en'; apiBaseUrl: string }>(), {
  locale: 'zh'
})
const languages = [
  { id: 'typescript', label: 'TypeScript', file: 'app.ts' },
  { id: 'python', label: 'Python', file: 'main.py' },
  { id: 'curl', label: 'cURL', file: 'request.sh' }
] as const
type Language = (typeof languages)[number]['id']
type CodeLine = { text: string; step: number }
const panelId = 'home-integration-code-' + getCurrentInstance()?.uid
const root = ref<HTMLElement | null>(null)
const selectedLanguage = ref<Language>('typescript')
const activeStep = ref(0)
const cycle = ref(0)
const copyState = ref<'idle' | 'copied' | 'failed'>('idle')
const mounted = ref(false)
const visible = ref(false)
const hovered = ref(false)
const focused = ref(false)
const pageVisible = ref(false)
const reducedMotion = ref(false)
const motionEnabled = computed(
  () => mounted.value && visible.value && pageVisible.value && !reducedMotion.value
)
const isPlaying = computed(() => motionEnabled.value && !hovered.value && !focused.value)
let observer: IntersectionObserver | undefined
let media: MediaQueryList | null = null
let stopMedia: (() => void) | undefined
let timer: number | undefined
let copyGeneration = 0

const copy = computed(() =>
  props.locale === 'zh'
    ? {
        label: '模型接入演示',
        stepsLabel: '接入步骤',
        languages: '代码语言',
        copy: '复制代码',
        copiedShort: '已复制',
        copied: '代码已复制',
        failed: '暂时无法复制，请手动选择代码',
        steps: [
          { title: '创建 API Key', description: '在控制台创建密钥，替换示例中的占位值' },
          { title: '替换 Base URL', description: '将现有 SDK 端点改为平台的兼容地址' },
          {
            title: '配置策略与查询用量',
            description: '选择可用模型，按已配置策略调用并查看用量'
          }
        ]
      }
    : {
        label: 'Model integration example',
        stepsLabel: 'Integration steps',
        languages: 'Code language',
        copy: 'Copy code',
        copiedShort: 'Copied',
        copied: 'Code copied',
        failed: 'Copy unavailable. Select the code to copy.',
        steps: [
          {
            title: 'Create an API key',
            description: 'Create a key in the console and replace the placeholder'
          },
          {
            title: 'Replace the base URL',
            description: 'Point your existing SDK to the compatible endpoint'
          },
          {
            title: 'Set policies and inspect usage',
            description: 'Choose an available model, use configured routing and review usage'
          }
        ]
      }
)
const endpoint = computed(() => {
  const value = props.apiBaseUrl.trim().replace(/\/+$/, '')
  return /\/v1$/i.test(value) ? value : value + '/v1'
})
const activeLanguage = computed(
  () => languages.find((language) => language.id === selectedLanguage.value)!
)

function line(text: string, step = -1): CodeLine {
  return { text, step }
}

function shellQuote(value: string) {
  return "'" + value.replace(/'/g, "'\\''") + "'"
}

const examples = computed<Record<Language, CodeLine[]>>(() => {
  const quotedEndpoint = JSON.stringify(endpoint.value)
  return {
    typescript: [
      line('import OpenAI from "openai";'),
      line(''),
      line('const client = new OpenAI({'),
      line('  apiKey: "YOUR_API_KEY",', 0),
      line('  baseURL: ' + quotedEndpoint + ',', 1),
      line('});'),
      line(''),
      line('const response = await client.chat.completions.create({', 2),
      line('  model: "YOUR_MODEL",', 2),
      line('  messages: [{ role: "user", content: "Hello" }],', 2),
      line('});', 2)
    ],
    python: [
      line('from openai import OpenAI'),
      line(''),
      line('client = OpenAI('),
      line('    api_key="YOUR_API_KEY",', 0),
      line('    base_url=' + quotedEndpoint + ',', 1),
      line(')'),
      line(''),
      line('response = client.chat.completions.create(', 2),
      line('    model="YOUR_MODEL",', 2),
      line('    messages=[{"role": "user", "content": "Hello"}],', 2),
      line(')', 2)
    ],
    curl: [
      line('curl ' + shellQuote(endpoint.value + '/chat/completions') + ' \\', 1),
      line("  -H 'Authorization: Bearer YOUR_API_KEY' \\", 0),
      line("  -H 'Content-Type: application/json' \\"),
      line("  -d '{", 2),
      line('    "model": "YOUR_MODEL",', 2),
      line('    "messages": [', 2),
      line('      {"role": "user", "content": "Hello"}', 2),
      line('    ]', 2),
      line("  }'", 2)
    ]
  }
})
const codeLines = computed(() => examples.value[selectedLanguage.value])
const plainCode = computed(() => codeLines.value.map((entry) => entry.text).join('\n'))
const keywords = new Set(['import', 'from', 'const', 'await', 'new'])
const highlightedLines = computed(() =>
  codeLines.value.map((entry) => ({
    ...entry,
    tokens: entry.text
      .split(/("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\b(?:import|from|const|await|new)\b)/g)
      .filter(Boolean)
      .map((text) => ({
        text,
        kind: keywords.has(text) ? 'keyword' : /^["']/.test(text) ? 'string' : 'plain'
      }))
  }))
)

function stopTimer() {
  if (timer !== undefined) window.clearTimeout(timer)
  timer = undefined
}

function scheduleNext() {
  stopTimer()
  if (!isPlaying.value) return
  cycle.value += 1
  timer = window.setTimeout(() => {
    timer = undefined
    if (!isPlaying.value) return
    if (activeStep.value === 2) {
      activeStep.value = 0
      const index = languages.findIndex((language) => language.id === selectedLanguage.value)
      selectedLanguage.value = languages[(index + 1) % languages.length].id
    } else {
      activeStep.value += 1
    }
    scheduleNext()
  }, 3200)
}

function selectStep(index: number) {
  activeStep.value = index
  scheduleNext()
}

function selectLanguage(language: Language) {
  selectedLanguage.value = language
  activeStep.value = 0
  scheduleNext()
}

async function onTabKeydown(event: KeyboardEvent, index: number) {
  let next: number
  if (event.key === 'ArrowRight') next = (index + 1) % languages.length
  else if (event.key === 'ArrowLeft') next = (index + languages.length - 1) % languages.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = languages.length - 1
  else return
  event.preventDefault()
  selectLanguage(languages[next].id)
  await nextTick()
  root.value?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[next]?.focus()
}

async function copyCode() {
  const generation = ++copyGeneration
  const value = plainCode.value
  try {
    if (!navigator.clipboard?.writeText) throw new Error('Clipboard unavailable')
    await navigator.clipboard.writeText(value)
    if (mounted.value && generation === copyGeneration) copyState.value = 'copied'
  } catch {
    if (mounted.value && generation === copyGeneration) copyState.value = 'failed'
  }
}

function onPointerEnter(event: PointerEvent) {
  if (event.pointerType !== 'touch') hovered.value = true
}

function onFocusOut(event: FocusEvent) {
  const next = event.relatedTarget
  if (!(next instanceof Node) || !root.value?.contains(next)) focused.value = false
}

function onVisibilityChange() {
  pageVisible.value = document.visibilityState !== 'hidden'
}

function onMotionChange() {
  reducedMotion.value = media?.matches ?? false
}

watch(isPlaying, scheduleNext, { flush: 'sync' })
watch([selectedLanguage, endpoint], () => {
  copyGeneration += 1
  copyState.value = 'idle'
})

onMounted(() => {
  media = getReducedMotionQuery()
  reducedMotion.value = media?.matches ?? true
  stopMedia = listenToMediaQuery(media, onMotionChange)
  onVisibilityChange()
  document.addEventListener('visibilitychange', onVisibilityChange)
  mounted.value = true
  if (typeof IntersectionObserver === 'function' && root.value) {
    observer = new IntersectionObserver(
      (entries) => {
        if (mounted.value) visible.value = entries.some((entry) => entry.isIntersecting)
      },
      { threshold: 0.1 }
    )
    observer.observe(root.value)
  }
})

onBeforeUnmount(() => {
  mounted.value = false
  copyGeneration += 1
  stopTimer()
  observer?.disconnect()
  stopMedia?.()
  document.removeEventListener('visibilitychange', onVisibilityChange)
})
</script>

<style scoped>
.home-integration-demo {
  --integration-accent: var(--home-accent, var(--prism-mint-ink));
  --integration-line: var(--home-line, var(--prism-border));
  --integration-panel: var(--home-panel, var(--prism-panel));
  --integration-glass: var(--home-glass-bg, var(--integration-panel));
  --integration-edge: var(--home-glass-edge, var(--integration-line));
  --integration-shine: var(--home-glass-shine, var(--prism-highlight));
  --integration-panel-height: 432px;
  --integration-step-gap: 14px;
  container-name: integration-demo;
  container-type: inline-size;
  width: 100%;
  min-width: 0;
  color: var(--prism-text);
}
.integration-layout {
  display: grid;
  grid-template-columns: minmax(0, 0.96fr) minmax(0, 1.04fr);
  align-items: stretch;
  gap: 24px;
}
.integration-steps {
  display: grid;
  min-width: 0;
  min-height: var(--integration-panel-height);
  grid-template-rows: repeat(3, 1fr);
  gap: var(--integration-step-gap);
}
.integration-step {
  position: relative;
  isolation: isolate;
  display: flex;
  width: 100%;
  min-width: 0;
  min-height: 132px;
  align-items: center;
  gap: 16px;
  padding: 20px;
  border: 1px solid var(--integration-edge);
  border-radius: 20px;
  background: var(--integration-panel);
  background: var(--integration-glass);
  box-shadow:
    inset 0 1px 0 var(--integration-shine),
    0 12px 30px -25px var(--prism-shadow-color);
  -webkit-backdrop-filter: blur(var(--home-glass-blur, 16px));
  backdrop-filter: blur(var(--home-glass-blur, 16px));
  text-align: left;
  cursor: pointer;
  transition: transform 200ms ease;
}
.integration-step::before {
  position: absolute;
  inset: 0;
  z-index: -1;
  border-radius: inherit;
  background: linear-gradient(125deg, var(--integration-shine), transparent 65%);
  opacity: 0.35;
  transition: opacity 220ms ease;
  pointer-events: none;
  content: '';
}
.integration-step.is-active {
  border-color: color-mix(in srgb, var(--integration-accent) 35%, var(--integration-edge));
  background:
    linear-gradient(
      120deg,
      color-mix(in srgb, var(--integration-accent) 5%, transparent),
      transparent
    ),
    var(--integration-glass);
}
.integration-step.is-active::before,
.integration-step:hover::before {
  opacity: 1;
}
.integration-step-number {
  display: grid;
  flex-shrink: 0;
  width: 36px;
  height: 36px;
  place-items: center;
  border: 1px solid var(--integration-line);
  border-radius: 10px;
  color: var(--prism-muted);
  font:
    11px/1 ui-monospace,
    monospace;
}
.integration-step.is-active .integration-step-number {
  border-color: var(--integration-accent);
  color: var(--prism-link);
  background: color-mix(in srgb, var(--integration-accent) 9%, transparent);
}
.integration-step-content {
  display: grid;
  min-width: 0;
  flex: 1;
  gap: 6px;
}
.integration-step-content strong {
  color: var(--prism-text);
  font-size: 15px;
  font-weight: 650;
  line-height: 1.6;
}
.integration-step-content > span {
  color: var(--prism-body);
  font-size: 12px;
  line-height: 1.8;
  overflow-wrap: anywhere;
}
.integration-step-arrow {
  flex: 0 0 auto;
  color: var(--prism-muted);
  font-size: 17px;
}
.integration-step.is-active .integration-step-arrow {
  color: var(--prism-link);
}
.integration-step-progress {
  position: absolute;
  right: 20px;
  bottom: 13px;
  left: 72px;
  height: 2px;
  overflow: hidden;
  border-radius: 2px;
}
.integration-step-progress i {
  display: block;
  width: 100%;
  height: 100%;
  background: var(--integration-accent);
  transform-origin: left;
}
.is-motion-enabled .integration-step-progress i {
  animation: integration-step-progress 3200ms linear both;
  animation-play-state: var(--integration-play-state, paused);
}
.integration-step-connector {
  position: absolute;
  z-index: -2;
  bottom: calc(-1 * var(--integration-step-gap) - 1px);
  left: 37px;
  width: 1px;
  height: var(--integration-step-gap);
  overflow: hidden;
  background: var(--integration-line);
  pointer-events: none;
}
.integration-step-connector i {
  display: block;
  width: 100%;
  height: 75%;
  background: var(--integration-accent);
  opacity: 0;
}
.is-motion-enabled .integration-step.is-active .integration-step-connector i {
  animation: integration-connection-flow 1600ms ease-in-out infinite;
  animation-play-state: var(--integration-play-state, paused);
}
.integration-editor {
  position: relative;
  isolation: isolate;
  display: grid;
  min-width: 0;
  min-height: var(--integration-panel-height);
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: auto minmax(0, 1fr) auto;
  border: 1px solid var(--integration-edge);
  border-radius: 22px;
  background:
    linear-gradient(135deg, var(--integration-shine), transparent 42%), var(--integration-glass);
  box-shadow: var(--home-glass-shadow, 0 28px 56px -44px var(--prism-shadow-color));
  -webkit-backdrop-filter: blur(var(--home-glass-blur, 16px));
  backdrop-filter: blur(var(--home-glass-blur, 16px));
}
.integration-editor::after {
  position: absolute;
  z-index: -1;
  inset: 1px;
  border: 1px solid var(--home-glass-edge, var(--prism-highlight));
  border-radius: inherit;
  pointer-events: none;
  opacity: 0.55;
  content: '';
}
.integration-editor-header {
  display: flex;
  min-width: 0;
  min-height: 64px;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 18px;
  border-bottom: 1px solid var(--integration-line);
}
.integration-tabs {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}
.integration-tabs button {
  min-height: 40px;
  padding: 8px 12px;
  border-radius: 10px;
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.5;
  cursor: pointer;
}
.integration-tabs button[aria-selected='true'] {
  color: var(--prism-link);
  background: color-mix(in srgb, var(--integration-accent) 8%, transparent);
}
.integration-copy {
  display: inline-flex;
  min-width: 90px;
  min-height: 40px;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 8px 9px;
  border-radius: 9px;
  color: var(--prism-muted);
  font-size: 11px;
  cursor: pointer;
}
.integration-copy:hover,
.integration-tabs button:hover {
  color: var(--prism-text);
}
.home-integration-demo :where(button, [role='tabpanel']):focus-visible {
  outline: 2px solid var(--integration-accent);
  outline-offset: 4px;
}
.integration-code-panel {
  position: relative;
  isolation: isolate;
  min-width: 0;
  min-height: 312px;
  overflow: hidden;
}
.integration-code-scan {
  position: absolute;
  z-index: -1;
  top: 0;
  left: 0;
  width: 100%;
  height: 76px;
  background: linear-gradient(
    transparent,
    color-mix(in srgb, var(--integration-accent) 6%, transparent) 60%,
    transparent
  );
  opacity: 0;
  pointer-events: none;
}
.is-motion-enabled .integration-code-scan {
  animation: integration-code-scan 3200ms linear infinite;
  animation-play-state: var(--integration-play-state, paused);
}
.integration-code-scroller {
  position: relative;
  max-width: 100%;
  min-height: 312px;
  margin: 0;
  padding-block: 24px;
  overflow-x: auto;
  overscroll-behavior-x: contain;
  color: var(--prism-body);
  font:
    12px/2 ui-monospace,
    SFMono-Regular,
    Consolas,
    monospace;
  tab-size: 2;
}
.integration-code-scroller code {
  display: block;
  width: max-content;
  min-width: 100%;
  font: inherit;
}
.integration-code-line {
  position: relative;
  display: block;
  min-height: 24px;
  padding-inline: 15px 22px;
}
.integration-code-line::before,
.integration-code-line::after {
  position: absolute;
  inset: 0;
  opacity: 0;
  transition: opacity 220ms ease;
  content: '';
  pointer-events: none;
}
.integration-code-line::before {
  background: color-mix(in srgb, var(--integration-accent) 8%, transparent);
}
.integration-code-line::after {
  right: auto;
  width: 2px;
  background: var(--integration-accent);
}
.integration-code-line.is-highlighted::before,
.integration-code-line.is-highlighted::after {
  opacity: 1;
}
.integration-code-number {
  position: relative;
  display: inline-block;
  width: 29px;
  vertical-align: top;
  user-select: none;
  color: var(--prism-muted);
  font-size: 10px;
}
.integration-code-text {
  position: relative;
}
.integration-token-keyword {
  color: var(--prism-link);
}
.integration-token-string {
  color: var(--prism-link);
}
.integration-editor-footer {
  display: flex;
  min-height: 44px;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 6px 12px;
  padding: 10px 22px;
  border-top: 1px solid var(--integration-line);
  color: var(--prism-muted);
  font-size: 10px;
  line-height: 1.6;
}
.integration-filename,
.integration-version {
  font-family: ui-monospace, monospace;
}
.integration-copy-status {
  margin-inline-start: auto;
  color: var(--prism-link);
}
.is-playing .integration-code-scroller {
  animation: integration-language-in 180ms ease both;
  animation-play-state: var(--integration-play-state, paused);
}
@keyframes integration-connection-flow {
  0%,
  12% {
    opacity: 0;
    transform: translateY(-110%);
  }
  30%,
  65% {
    opacity: 1;
  }
  100% {
    opacity: 0;
    transform: translateY(150%);
  }
}
@keyframes integration-code-scan {
  0% {
    opacity: 0;
    transform: translateY(-76px);
  }
  18%,
  72% {
    opacity: 1;
  }
  100% {
    opacity: 0;
    transform: translateY(312px);
  }
}
@keyframes integration-step-progress {
  from {
    transform: scaleX(0);
  }
  to {
    transform: scaleX(1);
  }
}
@keyframes integration-language-in {
  from {
    opacity: 0.6;
    transform: translateY(5px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
@container integration-demo (max-width: 680px) {
  .integration-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
  }
  .integration-steps {
    min-height: 0;
  }
  .integration-step {
    min-height: 120px;
    gap: 13px;
    padding: 17px;
  }
  .integration-step-content strong {
    font-size: 14px;
  }
  .integration-step-content > span {
    font-size: 11px;
  }
  .integration-step-progress {
    right: 17px;
    left: 66px;
  }
  .integration-step-connector {
    left: 34px;
  }
}
@container integration-demo (max-width: 400px) {
  .integration-editor-header {
    gap: 8px;
    padding-inline: 10px;
  }
  .integration-tabs {
    gap: 0;
  }
  .integration-tabs button {
    padding-inline: 10px;
    font-size: 11px;
  }
  .integration-copy > span {
    display: none;
  }
  .integration-copy {
    min-width: 36px;
  }
}
@media (hover: hover) and (pointer: fine) {
  .integration-step:hover {
    transform: translateY(-2px);
  }
}
@media (max-width: 760px) {
  .integration-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
  }
  .integration-steps {
    min-height: 0;
  }
  .integration-editor {
    border-radius: 17px;
  }
  .integration-editor-header {
    gap: 8px;
    padding-inline: 10px;
  }
  .integration-tabs {
    gap: 0;
  }
  .integration-tabs button {
    padding-inline: 10px;
    font-size: 11px;
  }
  .integration-copy > span {
    display: none;
  }
  .integration-copy {
    min-width: 36px;
  }
  .integration-code-scroller {
    font-size: 11px;
  }
  .integration-code-line {
    padding-inline: 10px 16px;
  }
  .integration-code-number {
    width: 25px;
  }
  .integration-editor-footer {
    padding-inline: 15px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .home-integration-demo .integration-step-progress i,
  .home-integration-demo .integration-step.is-active .integration-step-connector i,
  .home-integration-demo .integration-code-scan,
  .home-integration-demo .integration-code-scroller {
    animation: none;
  }
  .integration-step::before,
  .integration-step,
  .integration-code-line::before,
  .integration-code-line::after {
    transition: none;
  }
  .integration-step:hover {
    transform: none;
  }
}
@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .integration-step,
  .integration-editor {
    background: var(--prism-panel);
  }
}
</style>
