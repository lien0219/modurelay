<template>
  <AppLayout :enable-onboarding="false">
    <main class="quick-start-page console-data-page console-user-operations console-quick-start" aria-labelledby="quick-start-title">
      <header class="console-data-heading quick-start-heading">
        <div class="quick-start-heading-copy">
          <p class="quick-start-eyebrow">{{ t('quickStart.eyebrow') }}</p>
          <h1 id="quick-start-title" class="console-data-title">{{ t('quickStart.title') }}</h1>
          <p class="console-data-description">{{ t('quickStart.description') }}</p>
        </div>
        <RouterLink to="/keys" class="btn btn-primary quick-start-create-key"><Icon name="key" size="sm" aria-hidden="true" />{{ t('quickStart.openKeys') }}</RouterLink>
      </header>

      <section class="quick-start-connection" aria-labelledby="quick-start-connection-title">
        <div class="quick-start-connection-main">
          <span class="quick-start-section-icon" aria-hidden="true"><Icon name="link" size="md" /></span>
          <div class="quick-start-connection-copy"><h2 id="quick-start-connection-title">{{ t('quickStart.ui.connectionTitle') }}</h2><p>{{ t('quickStart.ui.connectionDescription') }}</p></div>
          <span class="quick-start-protocol">{{ t('quickStart.ui.apiProtocol') }}</span>
        </div>
        <div class="quick-start-address">
          <span>{{ t('quickStart.code.endpoint') }}</span><code>{{ apiBase }}</code>
          <button type="button" class="btn btn-secondary" @click="copyAddress"><Icon :name="addressCopied ? 'check' : 'copy'" size="sm" aria-hidden="true" />{{ addressCopied ? t('quickStart.ui.addressCopied') : t('quickStart.ui.copyAddress') }}</button>
        </div>
        <div class="quick-start-notice" role="note" aria-labelledby="quick-start-notice-title">
          <Icon name="infoCircle" size="sm" aria-hidden="true" />
          <div><h3 id="quick-start-notice-title">{{ t('quickStart.noticeTitle') }}</h3><p>{{ t('quickStart.noticeDescription') }}</p></div>
        </div>
      </section>

      <section class="quick-start-flow" aria-labelledby="quick-start-steps-title">
        <div class="quick-start-section-heading"><div><h2 id="quick-start-steps-title">{{ t('quickStart.stepsTitle') }}</h2><p>{{ t('quickStart.stepsDescription') }}</p></div><span class="quick-start-time"><Icon name="clock" size="sm" aria-hidden="true" />{{ t('quickStart.timeEstimate') }}</span></div>
        <ol class="quick-start-steps">
          <li v-for="(step, index) in steps" :key="step.id" class="quick-start-step">
            <span class="quick-start-step-number" aria-hidden="true">{{ String(index + 1).padStart(2, '0') }}</span>
            <div class="quick-start-step-copy">
              <h3>{{ t(`quickStart.steps.${step.id}.title`) }}</h3><p>{{ t(`quickStart.steps.${step.id}.description`) }}</p>
              <RouterLink v-if="step.route" :to="step.route" class="quick-start-text-link">{{ t(`quickStart.steps.${step.id}.action`) }}<Icon name="arrowRight" size="sm" aria-hidden="true" /></RouterLink>
              <a v-else :href="step.anchor" class="quick-start-text-link" @click.prevent="openStep(step.id, step.anchor)">{{ t(`quickStart.steps.${step.id}.action`) }}<Icon name="arrowRight" size="sm" aria-hidden="true" /></a>
            </div>
          </li>
        </ol>
      </section>

      <section id="client-guides" aria-labelledby="quick-start-guides-title">
        <div class="quick-start-section-heading quick-start-guides-heading"><div><h2 id="quick-start-guides-title">{{ t('quickStart.guides.title') }}</h2><p>{{ t('quickStart.guides.description') }}</p></div></div>
        <QuickStartClientGuides v-model:active-guide="activeGuide" :api-base="apiBase" />
      </section>

      <div class="quick-start-tools">
        <section class="quick-start-panel quick-start-code" aria-labelledby="quick-start-code-title">
          <div class="quick-start-section-heading"><div><p class="quick-start-eyebrow">{{ t('quickStart.code.eyebrow') }}</p><h2 id="quick-start-code-title">{{ t('quickStart.code.title') }}</h2><p>{{ t('quickStart.code.description') }}</p></div><Icon name="terminal" size="lg" class="quick-start-heading-icon" aria-hidden="true" /></div>
          <div class="quick-start-code-toolbar">
            <div class="quick-start-snippet-tabs" role="tablist" :aria-label="t('quickStart.code.title')" @keydown="onSnippetKeydown">
              <button v-for="snippet in snippets" :id="`quick-start-tab-${snippet.id}`" :key="snippet.id" type="button" role="tab" :aria-selected="activeSnippetId === snippet.id" :aria-controls="`quick-start-code-${snippet.id}`" :tabindex="activeSnippetId === snippet.id ? 0 : -1" @click="activeSnippetId = snippet.id">{{ t(`quickStart.code.tabs.${snippet.id}`) }}</button>
            </div>
            <button type="button" class="btn btn-secondary quick-start-copy-code" @click="copyActiveSnippet"><Icon :name="copied ? 'check' : 'copy'" size="sm" aria-hidden="true" />{{ copied ? t('quickStart.code.copied') : t('quickStart.code.copy') }}</button>
          </div>
          <div v-for="snippet in snippets" v-show="activeSnippetId === snippet.id" :id="`quick-start-code-${snippet.id}`" :key="snippet.id" role="tabpanel" :aria-labelledby="`quick-start-tab-${snippet.id}`" class="quick-start-code-content">
            <div class="quick-start-code-caption"><span>{{ snippet.filename }}</span><span>POST /responses</span></div>
            <pre class="quick-start-code-pre" tabindex="0" :aria-labelledby="`quick-start-tab-${snippet.id}`"><code>{{ snippet.code }}</code></pre>
          </div>
          <p class="quick-start-snippet-hint">{{ t(`quickStart.ui.snippetHints.${activeSnippetId}`) }}</p>
        </section>

        <section id="model-lookup" class="quick-start-panel quick-start-lookup" tabindex="-1" aria-labelledby="quick-start-lookup-title">
          <div class="quick-start-section-heading"><div><p class="quick-start-eyebrow">{{ t('quickStart.lookup.eyebrow') }}</p><h2 id="quick-start-lookup-title">{{ t('quickStart.lookup.title') }}</h2><p>{{ t('quickStart.lookup.description') }}</p></div><Icon name="search" size="lg" class="quick-start-heading-icon" aria-hidden="true" /></div>
          <form class="quick-start-lookup-form" @submit.prevent="queryModels">
            <div class="quick-start-field"><label for="quick-start-api-url">{{ t('quickStart.lookup.urlLabel') }}</label><input id="quick-start-api-url" v-model="lookupBaseUrl" type="url" inputmode="url" autocomplete="url" class="input" :placeholder="apiBase" aria-describedby="quick-start-api-url-hint" @input="lookupUrlTouched = true" /><p id="quick-start-api-url-hint">{{ t('quickStart.lookup.urlHint') }}</p></div>
            <div class="quick-start-field"><label for="quick-start-api-key">{{ t('quickStart.lookup.keyLabel') }}</label><input id="quick-start-api-key" v-model="lookupApiKey" type="password" autocomplete="off" class="input" :placeholder="t('quickStart.lookup.keyPlaceholder')" aria-describedby="quick-start-api-key-hint" /><p id="quick-start-api-key-hint">{{ t('quickStart.lookup.keyHint') }}</p></div>
            <button type="submit" class="btn btn-primary quick-start-query" :disabled="modelLookupState === 'loading'" :aria-busy="modelLookupState === 'loading'"><Icon :name="modelLookupState === 'loading' ? 'refresh' : 'search'" size="sm" :class="{ 'animate-spin': modelLookupState === 'loading' }" aria-hidden="true" />{{ modelLookupState === 'loading' ? t('quickStart.lookup.loading') : t('quickStart.lookup.submit') }}</button>
          </form>
          <p class="quick-start-lookup-endpoint"><span>{{ t('quickStart.lookup.endpointLabel') }}</span><code>{{ modelsEndpoint }}</code></p>
          <div v-if="modelLookupState === 'ready'" class="quick-start-lookup-result" role="status" aria-live="polite">
            <div class="quick-start-result-heading"><strong><Icon name="check" size="sm" aria-hidden="true" />{{ t('quickStart.lookup.success', { count: modelIds.length }) }}</strong><span>{{ t('quickStart.lookup.keyNotStored') }}</span></div>
            <div class="quick-start-models"><button v-for="model in modelIds" :key="model" type="button" :title="t('quickStart.lookup.copyModel')" @click="copyModel(model)"><span>{{ model }}</span><Icon name="copy" size="xs" aria-hidden="true" /></button></div>
          </div>
          <p v-else-if="modelLookupState === 'error'" class="quick-start-lookup-error" role="alert"><Icon name="infoCircle" size="sm" aria-hidden="true" />{{ modelLookupError }}</p>
          <div v-else class="quick-start-lookup-idle" :aria-busy="modelLookupState === 'loading'"><Icon name="grid" size="md" aria-hidden="true" /><div><strong>{{ t('quickStart.ui.modelEmptyTitle') }}</strong><p>{{ t('quickStart.ui.modelEmptyDescription') }}</p></div></div>
        </section>
      </div>

      <div class="quick-start-support">
        <section class="quick-start-panel" aria-labelledby="quick-start-links-title">
          <div class="quick-start-section-heading"><h2 id="quick-start-links-title">{{ t('quickStart.links.title') }}</h2></div>
          <div class="quick-start-links"><RouterLink v-for="link in quickLinks" :key="link.id" :to="link.route"><span class="quick-start-link-icon"><Icon :name="link.icon" size="sm" aria-hidden="true" /></span><span class="quick-start-link-copy"><strong>{{ t(`quickStart.links.${link.id}.title`) }}</strong><small>{{ t(`quickStart.links.${link.id}.description`) }}</small></span><Icon name="arrowRight" size="sm" class="quick-start-link-arrow" aria-hidden="true" /></RouterLink></div>
        </section>
        <section class="quick-start-panel quick-start-faq" aria-labelledby="quick-start-faq-title">
          <div class="quick-start-section-heading"><h2 id="quick-start-faq-title">{{ t('quickStart.faq.title') }}</h2></div>
          <details v-for="item in faqItems" :key="item"><summary><span>{{ t(`quickStart.faq.items.${item}.question`) }}</span><Icon name="chevronDown" size="sm" aria-hidden="true" /></summary><p>{{ t(`quickStart.faq.items.${item}.answer`) }}</p></details>
        </section>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-user-operations.css'
import { computed, inject, nextTick, onMounted, ref, watch } from 'vue'
import { RouterLink, routeLocationKey } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import QuickStartClientGuides from '@/components/quickStart/QuickStartClientGuides.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'

type SnippetId = 'curl' | 'javascript' | 'python'
type ModelLookupState = 'idle' | 'loading' | 'ready' | 'error'

const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const { copied: addressCopied, copyToClipboard: copyAddressToClipboard } = useClipboard()
const appStore = useAppStore()
const route = inject(routeLocationKey, null)
const activeGuide = ref<'codex' | 'ccswitch'>('codex')
const activeSnippetId = ref<SnippetId>('curl')
const apiBase = ref(resolveApiBaseUrl())
const lookupBaseUrl = ref(apiBase.value)
const lookupUrlTouched = ref(false)
const lookupApiKey = ref('')
const modelLookupState = ref<ModelLookupState>('idle')
const modelLookupError = ref('')
const modelIds = ref<string[]>([])

const steps = [
  { id: 'apiKey', route: '/keys', icon: 'key' as const },
  { id: 'connection', anchor: '#model-lookup', icon: 'link' as const },
  { id: 'codex', anchor: '#codex-guide', icon: 'terminal' as const },
  { id: 'ccswitch', anchor: '#ccswitch-guide', icon: 'grid' as const },
]

const quickLinks = [
  { id: 'apiKeys', route: '/keys', icon: 'key' as const },
  { id: 'learning', route: '/ai-learning', icon: 'book' as const },
  { id: 'usage', route: '/usage', icon: 'chart' as const },
  { id: 'lookup', route: '/quick-start#model-lookup', icon: 'search' as const },
]

const faqItems = ['key', 'endpoint', 'lookup'] as const

const snippets = computed(() => [
  {
    id: 'curl' as const,
    filename: 'request.sh',
    code: [
      `curl "${apiBase.value}/responses" \\`,
      '  -H "Authorization: Bearer $MODURELAY_API_KEY" \\',
      '  -H "Content-Type: application/json" \\',
      `  -d '{"model":"your-model-id","input":"Hello"}'`,
    ].join('\n'),
  },
  {
    id: 'javascript' as const,
    filename: 'request.mjs',
    code: `const response = await fetch('${apiBase.value}/responses', {\n  method: 'POST',\n  headers: {\n    Authorization: \`Bearer \${process.env.MODURELAY_API_KEY}\`,\n    'Content-Type': 'application/json',\n  },\n  body: JSON.stringify({\n    model: 'your-model-id',\n    input: 'Hello',\n  }),\n})\nif (!response.ok) throw new Error(\`HTTP \${response.status}\`)\nconsole.log(await response.json())`,
  },
  {
    id: 'python' as const,
    filename: 'request.py',
    code: `import os\nfrom openai import OpenAI\n\nclient = OpenAI(\n    api_key=os.environ["MODURELAY_API_KEY"],\n    base_url="${apiBase.value}",\n)\nresponse = client.responses.create(\n    model="your-model-id",\n    input="Hello",\n)\nprint(response.output_text)`,
  },
])

const activeSnippet = computed(() => snippets.value.find(snippet => snippet.id === activeSnippetId.value) || snippets.value[0])
const normalizedLookupBase = computed(() => normalizeBaseUrl(lookupBaseUrl.value))
const modelsEndpoint = computed(() => `${normalizedLookupBase.value}/models`)

function normalizeBaseUrl(value: string): string {
  const trimmed = value.trim().replace(/\/+$/, '')
  if (!trimmed) return apiBase.value
  return /\/v1$/i.test(trimmed) ? trimmed : `${trimmed}/v1`
}

function resolveApiBaseUrl(configured = ''): string {
  const fallback = typeof window !== 'undefined' ? window.location.origin : ''
  const value = configured.trim() || fallback
  if (!value) return '/v1'
  const trimmed = value.replace(/\/+$/, '')
  return /\/v1$/i.test(trimmed) ? trimmed : `${trimmed}/v1`
}

function endpointForRequest(): string {
  const endpoint = modelsEndpoint.value
  if (/^https?:\/\//i.test(endpoint)) return endpoint
  if (typeof window !== 'undefined') return new URL(endpoint, window.location.origin).toString()
  return endpoint
}

function extractModelIds(payload: unknown): string[] {
  if (!payload || typeof payload !== 'object') return []
  const value = payload as { data?: unknown; models?: unknown }
  const entries = Array.isArray(value.data) ? value.data : Array.isArray(value.models) ? value.models : []
  return Array.from(new Set(entries
    .map((entry) => {
      if (typeof entry === 'string') return entry
      if (!entry || typeof entry !== 'object') return ''
      const item = entry as { id?: unknown; slug?: unknown; model?: unknown }
      return typeof item.id === 'string' ? item.id : typeof item.slug === 'string' ? item.slug : typeof item.model === 'string' ? item.model : ''
    })
    .map(model => model.trim())
    .filter(Boolean)))
}

async function queryModels(): Promise<void> {
  const key = lookupApiKey.value.trim()
  if (!key) {
    modelLookupState.value = 'error'
    modelLookupError.value = t('quickStart.lookup.errors.keyRequired')
    return
  }

  modelLookupState.value = 'loading'
  modelLookupError.value = ''
  modelIds.value = []
  try {
    const response = await fetch(endpointForRequest(), {
      method: 'GET',
      headers: { Accept: 'application/json', Authorization: `Bearer ${key}` },
      cache: 'no-store',
    })
    if (!response.ok) {
      modelLookupState.value = 'error'
      modelLookupError.value = response.status === 401 || response.status === 403
        ? t('quickStart.lookup.errors.unauthorized')
        : t('quickStart.lookup.errors.http', { status: response.status })
      return
    }
    const ids = extractModelIds(await response.json())
    if (!ids.length) {
      modelLookupState.value = 'error'
      modelLookupError.value = t('quickStart.lookup.errors.empty')
      return
    }
    modelIds.value = ids
    modelLookupState.value = 'ready'
  } catch {
    modelLookupState.value = 'error'
    modelLookupError.value = t('quickStart.lookup.errors.network')
  }
}

async function copyActiveSnippet(): Promise<void> {
  await copyToClipboard(activeSnippet.value.code, t('quickStart.code.copied'))
}

async function copyModel(model: string): Promise<void> {
  await copyToClipboard(model, t('quickStart.lookup.modelCopied'))
}

async function copyAddress(): Promise<void> {
  await copyAddressToClipboard(apiBase.value, t('quickStart.ui.addressCopied'))
}

function onSnippetKeydown(event: KeyboardEvent): void {
  const ids = snippets.value.map(snippet => snippet.id)
  const current = ids.indexOf(activeSnippetId.value)
  const index = event.key === 'Home' ? 0
    : event.key === 'End' ? ids.length - 1
      : event.key === 'ArrowRight' ? (current + 1) % ids.length
        : event.key === 'ArrowLeft' ? (current + ids.length - 1) % ids.length : -1
  if (index < 0) return
  event.preventDefault()
  activeSnippetId.value = ids[index]
  void nextTick(() => document.getElementById(`quick-start-tab-${ids[index]}`)?.focus())
}

async function openStep(id: string, anchor?: string): Promise<void> {
  if (id === 'codex' || id === 'ccswitch') activeGuide.value = id
  await nextTick()
  if (!anchor || typeof document === 'undefined') return
  const target = document.getElementById(anchor.slice(1))
  const reducedMotion = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  target?.focus({ preventScroll: true })
  target?.scrollIntoView?.({ behavior: reducedMotion ? 'auto' : 'smooth', block: 'start' })
}

watch(() => route?.hash, (hash) => {
  if (hash === '#codex-guide' || hash === '#ccswitch-guide') {
    void openStep(hash === '#codex-guide' ? 'codex' : 'ccswitch', hash)
  }
}, { immediate: true })

onMounted(async () => {
  const previousDefault = apiBase.value
  const settings = await appStore.fetchPublicSettings()
  const resolved = resolveApiBaseUrl(settings?.api_base_url || appStore.apiBaseUrl)
  apiBase.value = resolved
  if (!lookupUrlTouched.value || lookupBaseUrl.value === previousDefault) {
    lookupBaseUrl.value = resolved
  }
})
</script>

<style scoped>
.quick-start-page { display: grid; width: 100%; min-width: 0; gap: 24px; padding-bottom: 24px; color: var(--color-text-primary); }
.quick-start-heading { align-items: flex-start; gap: 20px; }
.quick-start-heading-copy { min-width: 0; }
.quick-start-eyebrow { color: var(--color-primary); font-size: 12px; font-weight: 600; line-height: 20px; }
.quick-start-heading .console-data-description { max-width: 760px; }
.quick-start-create-key { display: inline-flex; min-height: 36px; flex: none; align-items: center; justify-content: center; gap: 8px; }
.quick-start-connection { position: relative; isolation: isolate; min-width: 0; padding: 20px; border: 1px solid var(--color-border); border-radius: 16px; box-shadow: var(--shadow-xs); }
.quick-start-connection::before { position: absolute; z-index: -1; inset: 0; border-radius: inherit; background: var(--glass-fallback-strong); content: ''; pointer-events: none; }
.quick-start-connection-main { display: flex; min-width: 0; align-items: center; gap: 12px; }
.quick-start-section-icon { display: inline-flex; width: 36px; height: 36px; flex: none; align-items: center; justify-content: center; border-radius: 10px; background: var(--color-primary-soft); color: var(--color-primary); }
.quick-start-connection-copy { min-width: 0; }
.quick-start-connection h2 { font-size: 15px; font-weight: 600; line-height: 22px; }
.quick-start-connection-copy p { margin-top: 2px; color: var(--color-text-secondary); font-size: 13px; line-height: 20px; }
.quick-start-protocol { margin-left: auto; padding: 4px 8px; border-radius: 6px; background: var(--color-surface-soft); color: var(--color-text-secondary); font-size: 12px; font-weight: 500; line-height: 20px; white-space: nowrap; }
.quick-start-address { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; min-width: 0; align-items: center; gap: 12px; margin-top: 16px; padding: 12px; border-radius: 10px; background: var(--color-surface); }
.quick-start-address > span { color: var(--color-text-secondary); font-size: 12px; line-height: 20px; }
.quick-start-address code { min-width: 0; color: var(--color-text-primary); font-size: 13px; line-height: 22px; overflow-wrap: anywhere; }
.quick-start-address button { display: inline-flex; min-height: 36px; flex: none; align-items: center; justify-content: center; gap: 7px; }
.quick-start-notice { display: flex; align-items: flex-start; gap: 8px; margin-top: 14px; color: var(--color-text-secondary); font-size: 12px; line-height: 20px; }
.quick-start-notice > svg { flex: none; margin-top: 3px; color: var(--color-primary); }
.quick-start-notice h3 { display: inline; color: var(--color-text-primary); font-weight: 600; }
.quick-start-notice p { display: inline; margin-left: 8px; }
.quick-start-section-heading { display: flex; min-width: 0; align-items: flex-start; justify-content: space-between; gap: 16px; }
.quick-start-section-heading > div { min-width: 0; }
.quick-start-section-heading h2 { font-size: 17px; font-weight: 650; line-height: 26px; }
.quick-start-section-heading p:not(.quick-start-eyebrow) { margin-top: 4px; color: var(--color-text-secondary); font-size: 13px; line-height: 22px; }
.quick-start-time { display: inline-flex; flex: none; align-items: center; gap: 6px; padding-top: 4px; color: var(--color-text-muted); font-size: 12px; line-height: 20px; }
.quick-start-guides-heading { margin-bottom: 14px; }
.quick-start-steps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 0; margin-top: 14px; padding: 18px 0; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); box-shadow: var(--shadow-xs); list-style: none; }
.quick-start-step { display: flex; min-width: 0; align-items: flex-start; gap: 12px; padding: 0 20px; }
.quick-start-step + .quick-start-step { border-left: 1px solid var(--color-border-subtle); }
.quick-start-step-number { display: flex; width: 28px; height: 28px; flex: none; align-items: center; justify-content: center; border-radius: 8px; background: var(--color-primary-soft); color: var(--color-primary); font-size: 12px; font-weight: 650; font-variant-numeric: tabular-nums; }
.quick-start-step-copy { display: flex; min-width: 0; flex: 1; flex-direction: column; align-self: stretch; }
.quick-start-step h3 { font-size: 14px; font-weight: 600; line-height: 26px; }
.quick-start-step p { flex: 1; margin-top: 6px; color: var(--color-text-secondary); font-size: 13px; line-height: 22px; }
.quick-start-text-link { display: inline-flex; min-height: 36px; align-items: center; gap: 6px; margin-top: 8px; color: var(--color-primary); font-size: 13px; font-weight: 500; line-height: 22px; }
.quick-start-text-link > svg { flex: none; }
.quick-start-text-link:hover { color: var(--color-primary-hover); }
.quick-start-panel { min-width: 0; padding: 20px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.quick-start-tools, .quick-start-support { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; gap: 20px; min-width: 0; }
.quick-start-heading-icon { flex: none; margin-top: 3px; color: var(--color-text-muted); }
.quick-start-code-toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-top: 18px; }
.quick-start-snippet-tabs { display: inline-flex; max-width: 100%; gap: 3px; padding: 3px; border-radius: 9px; background: var(--color-surface-soft); }
.quick-start-snippet-tabs button { min-height: 32px; padding: 4px 10px; border-radius: 6px; color: var(--color-text-secondary); font-size: 12px; font-weight: 500; line-height: 22px; transition: background-color 160ms ease, color 160ms ease; }
.quick-start-snippet-tabs button[aria-selected='true'] { background: var(--color-primary-soft); color: var(--color-primary); }
.quick-start-copy-code { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 6px; font-size: 12px; }
.quick-start-code-content { min-width: 0; margin-top: 14px; overflow: hidden; border: 1px solid var(--color-border); border-radius: 10px; background: var(--color-bg-deep); }
.quick-start-code-caption { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; padding: 10px 14px; border-bottom: 1px solid var(--color-border-subtle); color: var(--color-text-muted); font-size: 12px; line-height: 20px; }
.quick-start-page .quick-start-code-pre { max-width: 100%; margin: 0; overflow-x: auto; padding: 14px; border: 0; border-radius: 0; background: transparent; color: var(--color-text-primary); font-size: 12px; line-height: 23px; box-shadow: none; scrollbar-color: var(--color-border-strong) var(--color-bg-deep); }
.quick-start-snippet-hint { margin-top: 10px; color: var(--color-text-muted); font-size: 12px; line-height: 21px; overflow-wrap: anywhere; }
.quick-start-lookup, .quick-start-page :deep(#client-guides), .quick-start-page :deep(#codex-guide), .quick-start-page :deep(#ccswitch-guide) { scroll-margin-top: 110px; }
.quick-start-lookup-form { display: grid; gap: 14px; margin-top: 18px; }
.quick-start-field { display: flex; min-width: 0; flex-direction: column; gap: 6px; }
.quick-start-field label { color: var(--color-text-primary); font-size: 13px; font-weight: 500; line-height: 20px; }
.quick-start-field .input { width: 100%; min-width: 0; min-height: 36px; font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace); font-size: 13px; }
.quick-start-field p { color: var(--color-text-muted); font-size: 12px; line-height: 20px; }
.quick-start-query { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 7px; justify-self: start; }
.quick-start-lookup-endpoint { display: flex; min-width: 0; flex-direction: column; gap: 3px; margin-top: 18px; color: var(--color-text-muted); font-size: 12px; line-height: 20px; }
.quick-start-lookup-endpoint code { overflow-wrap: anywhere; }
.quick-start-lookup-result { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--color-border-subtle); }
.quick-start-result-heading { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; line-height: 20px; }
.quick-start-result-heading strong { display: inline-flex; align-items: center; gap: 6px; color: var(--color-success); font-weight: 600; }
.quick-start-result-heading > span { color: var(--color-text-muted); }
.quick-start-models { display: flex; min-width: 0; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
.quick-start-models button { display: inline-flex; max-width: 100%; min-height: 36px; align-items: center; gap: 8px; padding: 6px 9px; border: 1px solid var(--color-primary-border); border-radius: 8px; background: var(--color-primary-soft); color: var(--color-primary); font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace); font-size: 12px; line-height: 20px; text-align: left; transition: border-color 160ms ease, background-color 160ms ease; }
.quick-start-models button span { min-width: 0; overflow-wrap: anywhere; }
.quick-start-models button svg { flex: none; }
.quick-start-models button:hover { border-color: var(--color-primary); }
.quick-start-lookup-error { display: flex; align-items: flex-start; gap: 8px; margin-top: 16px; padding: 12px; border-radius: 8px; background: var(--color-danger-soft); color: var(--color-danger); font-size: 13px; line-height: 22px; }
.quick-start-lookup-error svg { flex: none; margin-top: 3px; }
.quick-start-lookup-idle { display: flex; align-items: flex-start; gap: 10px; margin-top: 16px; padding: 14px; border-radius: 8px; background: var(--color-surface-soft); color: var(--color-text-muted); }
.quick-start-lookup-idle > svg { flex: none; margin-top: 2px; }
.quick-start-lookup-idle strong { color: var(--color-text-secondary); font-size: 13px; font-weight: 500; line-height: 22px; }
.quick-start-lookup-idle p { margin-top: 2px; font-size: 12px; line-height: 20px; }
.quick-start-links { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 20px; margin-top: 10px; }
.quick-start-links > a { display: flex; min-width: 0; min-height: 72px; align-items: center; gap: 10px; padding: 12px 0; border-top: 1px solid var(--color-border-subtle); }
.quick-start-links > a:nth-child(-n+2) { border-top: 0; }
.quick-start-link-icon { display: inline-flex; width: 34px; height: 34px; flex: none; align-items: center; justify-content: center; border-radius: 9px; background: var(--color-surface-soft); color: var(--color-text-secondary); }
.quick-start-link-copy { min-width: 0; }
.quick-start-link-copy strong { display: block; color: var(--color-text-primary); font-size: 13px; font-weight: 500; line-height: 22px; }
.quick-start-link-copy small { display: block; margin-top: 2px; color: var(--color-text-muted); font-size: 12px; line-height: 20px; }
.quick-start-link-arrow { flex: none; margin-left: auto; color: var(--color-text-muted); transition: color 160ms ease, transform 160ms ease; }
.quick-start-links > a:hover .quick-start-link-arrow { color: var(--color-primary); transform: translateX(2px); }
.quick-start-faq details { border-top: 1px solid var(--color-border-subtle); }
.quick-start-faq details:first-of-type { margin-top: 12px; border-top: 0; }
.quick-start-faq summary { display: flex; min-height: 44px; align-items: center; justify-content: space-between; gap: 12px; color: var(--color-text-primary); font-size: 13px; font-weight: 500; line-height: 22px; list-style: none; cursor: pointer; }
.quick-start-faq summary::-webkit-details-marker { display: none; }
.quick-start-faq summary svg { flex: none; color: var(--color-text-muted); transition: transform 160ms ease; }
.quick-start-faq details[open] summary svg { transform: rotate(180deg); }
.quick-start-faq details > p { padding: 0 24px 12px 0; color: var(--color-text-secondary); font-size: 13px; line-height: 22px; }
.quick-start-page :is(a, button, summary, [tabindex]):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.quick-start-code-pre:focus-visible { outline-offset: -3px; }
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .quick-start-connection::before { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(var(--glass-blur)); backdrop-filter: blur(var(--glass-blur)); }
}
@media (max-width: 1279px) {
  .quick-start-steps { grid-template-columns: repeat(2, minmax(0, 1fr)); padding: 0; }
  .quick-start-step { padding: 18px 20px; }
  .quick-start-step:nth-child(3) { border-left: 0; }
  .quick-start-step:nth-child(n+3) { border-top: 1px solid var(--color-border-subtle); }
  .quick-start-tools { grid-template-columns: minmax(0, 1fr); }
  .quick-start-lookup-form { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .quick-start-query { grid-column: 1 / -1; }
}
@media (max-width: 767px) {
  .quick-start-page { gap: 20px; }
  .quick-start-heading { flex-wrap: wrap; gap: 14px; }
  .quick-start-support { grid-template-columns: minmax(0, 1fr); }
  .quick-start-address { grid-template-columns: minmax(0, 1fr) auto; gap: 6px 12px; }
  .quick-start-address > span { grid-column: 1 / -1; }
  .quick-start-protocol { display: none; }
}
@media (max-width: 639px) {
  .quick-start-panel, .quick-start-connection { padding: 16px; }
  .quick-start-steps { grid-template-columns: minmax(0, 1fr); }
  .quick-start-step { padding: 16px; }
  .quick-start-step + .quick-start-step { border-top: 1px solid var(--color-border-subtle); border-left: 0; }
  .quick-start-time { padding-top: 0; }
  .quick-start-flow > .quick-start-section-heading { flex-wrap: wrap; gap: 6px; }
  .quick-start-address { padding: 10px; gap: 8px; }
  .quick-start-address button { grid-column: 1 / -1; justify-self: start; }
  .quick-start-address code { grid-column: 1 / -1; }
  .quick-start-notice h3, .quick-start-notice p { display: block; }
  .quick-start-notice p { margin-left: 0; }
  .quick-start-lookup-form { grid-template-columns: minmax(0, 1fr); }
  .quick-start-query { width: 100%; }
  .quick-start-links { grid-template-columns: minmax(0, 1fr); }
  .quick-start-links > a:nth-child(2) { border-top: 1px solid var(--color-border-subtle); }
  .quick-start-copy-code { padding-inline: 10px; }
}
@media (max-width: 639px), (pointer: coarse) {
  .quick-start-page .btn, .quick-start-field .input, .quick-start-snippet-tabs button, .quick-start-models button { min-height: 40px; }
}
@media (prefers-reduced-motion: reduce) {
  .quick-start-page :is(button, a, summary, svg) { transition: none; }
  .quick-start-page .animate-spin { animation: none; }
  .quick-start-links > a:hover .quick-start-link-arrow { transform: none; }
}
@media (prefers-reduced-transparency: reduce) {
  .quick-start-connection::before { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; }
}
@media (forced-colors: active) {
  .quick-start-panel, .quick-start-connection, .quick-start-steps, .quick-start-code-content { border-color: CanvasText; box-shadow: none; }
  .quick-start-connection::before { background: Canvas; -webkit-backdrop-filter: none; backdrop-filter: none; }
  .quick-start-models button, .quick-start-snippet-tabs button[aria-selected='true'] { border: 1px solid ButtonText; }
}
</style>
