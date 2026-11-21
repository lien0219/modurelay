<template>
  <div class="client-guides">
    <div class="client-guide-tabs" role="tablist" :aria-label="t('quickStart.tutorial.chooseClient')">
      <button
        v-for="guide in guides"
        :id="`quick-start-${guide.id}-tab`"
        :key="guide.id"
        type="button"
        role="tab"
        :aria-selected="activeGuide === guide.id"
        :aria-controls="`${guide.id}-guide`"
        :tabindex="activeGuide === guide.id ? 0 : -1"
        class="client-guide-tab"
        @click="selectGuide(guide.id)"
        @keydown="onGuideKeydown($event, guide.id)"
      >
        <Icon :name="guide.icon" size="lg" aria-hidden="true" />
        <span>
          <strong>{{ t(`quickStart.guides.${guide.id}.title`) }}</strong>
          <small>{{ t(guide.descriptionKey) }}</small>
        </span>
        <Icon name="check" size="sm" class="client-guide-selected" aria-hidden="true" />
      </button>
    </div>

    <article
      id="codex-guide"
      v-show="activeGuide === 'codex'"
      class="client-guide-panel"
      role="tabpanel"
      tabindex="0"
      aria-labelledby="quick-start-codex-tab"
    >
      <header class="client-guide-header">
        <div>
          <h3>{{ t('quickStart.guides.codex.title') }}</h3>
          <p>{{ t('quickStart.guides.codex.description') }}</p>
        </div>
        <a href="https://developers.openai.com/codex/config-advanced/#custom-model-providers" target="_blank" rel="noopener noreferrer" class="client-guide-link">
          {{ t('quickStart.tutorial.configDocs') }}<Icon name="externalLink" size="sm" aria-hidden="true" />
        </a>
      </header>

      <div class="client-guide-columns">
        <div class="client-guide-instructions">
          <details class="client-guide-install">
            <summary><Icon name="download" size="sm" aria-hidden="true" />{{ t('quickStart.tutorial.installTitle') }}<Icon name="chevronDown" size="sm" aria-hidden="true" /></summary>
            <div class="client-guide-install-body">
              <p>{{ t('quickStart.tutorial.installDescription') }}</p>
              <pre tabindex="0"><code>npm install -g @openai/codex
codex --version</code></pre>
              <a href="https://developers.openai.com/codex/cli/" target="_blank" rel="noopener noreferrer" class="client-guide-link">{{ t('quickStart.tutorial.installDocs') }}<Icon name="externalLink" size="sm" aria-hidden="true" /></a>
            </div>
          </details>

          <h4>{{ t('quickStart.tutorial.stepsTitle') }}</h4>
          <ol class="client-guide-steps">
            <li v-for="index in 4" :key="index">
              <span class="client-guide-step-number" aria-hidden="true">{{ index }}</span>
              <p>{{ t(`quickStart.guides.codex.steps.${index}`) }}</p>
            </li>
          </ol>

          <dl class="client-guide-metadata">
            <div>
              <dt>{{ t('quickStart.guides.codex.configFile') }}</dt>
              <dd><code>{{ t('quickStart.guides.codex.configPathUnix') }}</code><code>{{ t('quickStart.guides.codex.configPathWindows') }}</code></dd>
            </div>
            <div>
              <dt>{{ t('quickStart.guides.codex.secretSource') }}</dt>
              <dd>{{ t('quickStart.guides.codex.secretSourceValue') }}</dd>
            </div>
          </dl>
          <p class="client-guide-note">{{ t('quickStart.tutorial.configHomeHint') }}</p>
          <RouterLink to="/keys" class="client-guide-link client-guide-action">{{ t('quickStart.guides.openKeyConfig') }}<Icon name="arrowRight" size="sm" aria-hidden="true" /></RouterLink>
        </div>

        <div class="client-guide-examples">
          <div class="client-guide-code-section">
            <div class="client-guide-code-heading"><h4>{{ t('quickStart.tutorial.configTitle') }}</h4><CopyButton :text="codexConfig" :label="t('quickStart.code.copy')" /></div>
            <p class="client-guide-note">{{ t('quickStart.guides.codex.configExample') }}</p>
            <pre class="client-guide-code" tabindex="0" :aria-label="t('quickStart.tutorial.configTitle')"><code>{{ codexConfig }}</code></pre>
            <p class="client-guide-note">{{ t('quickStart.tutorial.transportHint') }}</p>
          </div>

          <div class="client-guide-code-section">
            <div class="client-guide-code-heading"><h4>{{ t('quickStart.tutorial.environmentTitle') }}</h4><CopyButton :text="environmentCode" :label="t('quickStart.code.copy')" /></div>
            <div class="client-environment-tabs" role="tablist" :aria-label="t('quickStart.guides.codex.envExample')">
              <button v-for="system in systems" :id="`quick-start-env-${system}-tab`" :key="system" type="button" role="tab" :aria-selected="activeSystem === system" aria-controls="quick-start-env-panel" :tabindex="activeSystem === system ? 0 : -1" @click="activeSystem = system" @keydown="onSystemKeydown($event, system)">{{ t(`quickStart.tutorial.${system}`) }}</button>
            </div>
            <pre id="quick-start-env-panel" role="tabpanel" :aria-labelledby="`quick-start-env-${activeSystem}-tab`" tabindex="0" class="client-guide-code"><code>{{ environmentCode }}</code></pre>
            <p class="client-guide-note">{{ t('quickStart.tutorial.environmentHint') }}</p>
            <details class="client-guide-desktop">
              <summary>{{ t('quickStart.tutorial.desktopTitle') }}<Icon name="chevronDown" size="sm" aria-hidden="true" /></summary>
              <p>{{ t('quickStart.tutorial.desktopDescription') }}</p>
              <pre tabindex="0"><code>{{ windowsUserEnvironment }}</code></pre>
            </details>
          </div>
        </div>
      </div>
      <footer class="client-guide-validation"><Icon name="checkCircle" size="md" aria-hidden="true" /><div><h4>{{ t('quickStart.tutorial.validateTitle') }}</h4><p>{{ t('quickStart.tutorial.validateDescription') }}</p></div></footer>
    </article>

    <article
      id="ccswitch-guide"
      v-show="activeGuide === 'ccswitch'"
      class="client-guide-panel"
      role="tabpanel"
      tabindex="0"
      aria-labelledby="quick-start-ccswitch-tab"
    >
      <header class="client-guide-header">
        <div><h3>{{ t('quickStart.guides.ccswitch.title') }}</h3><p>{{ t('quickStart.guides.ccswitch.description') }}</p></div>
        <a href="https://github.com/farion1231/cc-switch/releases" target="_blank" rel="noopener noreferrer" class="client-guide-link">{{ t('quickStart.tutorial.ccSwitchDownload') }}<Icon name="externalLink" size="sm" aria-hidden="true" /></a>
      </header>
      <div class="client-guide-columns">
        <div class="client-guide-instructions">
          <h4>{{ t('quickStart.tutorial.importTitle') }}</h4>
          <ol class="client-import-flow" :aria-label="t('quickStart.guides.ccswitch.configLocation')">
            <li v-for="(item, index) in importFlow" :key="item"><span>{{ String(index + 1).padStart(2, '0') }}</span>{{ t(`quickStart.tutorial.${item}`) }}<Icon v-if="index < 2" name="chevronRight" size="xs" aria-hidden="true" /></li>
          </ol>
          <ol class="client-guide-steps">
            <li v-for="index in 4" :key="index"><span class="client-guide-step-number" aria-hidden="true">{{ index }}</span><p>{{ t(`quickStart.guides.ccswitch.steps.${index}`) }}</p></li>
          </ol>
          <dl class="client-guide-metadata">
            <div><dt>{{ t('quickStart.guides.ccswitch.configLocation') }}</dt><dd>{{ t('quickStart.guides.ccswitch.configLocationValue') }}</dd></div>
            <div><dt>{{ t('quickStart.guides.ccswitch.configFile') }}</dt><dd>{{ t('quickStart.guides.ccswitch.configFileValue') }}</dd></div>
          </dl>
          <RouterLink to="/keys" class="client-guide-link client-guide-action">{{ t('quickStart.guides.openCcSwitchImport') }}<Icon name="arrowRight" size="sm" aria-hidden="true" /></RouterLink>

        </div>

        <div class="client-guide-examples">
          <figure class="client-guide-figure">
            <div class="client-guide-figure-heading"><h4>{{ t('quickStart.tutorial.screenshotTitle') }}</h4><a v-if="!imageFailed" :href="screenshot" target="_blank" rel="noopener noreferrer" class="client-guide-link">{{ t('quickStart.tutorial.screenshotExpand') }}<Icon name="externalLink" size="sm" aria-hidden="true" /></a></div>
            <a v-if="!imageFailed" :href="screenshot" target="_blank" rel="noopener noreferrer" :aria-label="t('quickStart.tutorial.screenshotExpand')" class="client-guide-image-link"><img :src="screenshot" width="1440" height="955" :alt="t('quickStart.tutorial.screenshotAlt')" loading="lazy" decoding="async" @error="imageFailed = true" /></a>
            <p v-else class="client-guide-image-fallback" role="status"><Icon name="image" size="xl" aria-hidden="true" />{{ t('quickStart.tutorial.screenshotUnavailable') }}</p>
            <figcaption>{{ t('quickStart.tutorial.screenshotCaption') }}<a :href="screenshotSource" target="_blank" rel="noopener noreferrer">{{ t('quickStart.tutorial.screenshotSource') }}</a></figcaption>
          </figure>
          <a href="https://github.com/farion1231/cc-switch/blob/main/docs/user-manual/zh/2-providers/2.1-add.md" target="_blank" rel="noopener noreferrer" class="client-guide-link">{{ t('quickStart.tutorial.ccSwitchDocs') }}<Icon name="externalLink" size="sm" aria-hidden="true" /></a>
        </div>
      </div>
      <details class="client-guide-manual">
        <summary>{{ t('quickStart.guides.ccswitch.manualFields') }}<Icon name="chevronDown" size="sm" aria-hidden="true" /></summary>
        <div class="client-guide-manual-content">
          <div>
            <p class="client-guide-note">{{ t('quickStart.tutorial.manualHint') }}</p>
            <dl class="client-guide-metadata">
              <div v-for="field in ccSwitchFields" :key="field.id"><dt>{{ t(`quickStart.guides.ccswitch.fields.${field.id}`) }}</dt><dd :class="{ 'client-guide-value': field.id === 'name' || field.id === 'endpoint' }">{{ field.value }}</dd></div>
            </dl>
          </div>
          <div>
            <dl class="client-guide-addresses">
              <div v-for="endpoint in clientEndpoints" :key="endpoint.id"><dt>{{ t(`quickStart.tutorial.${endpoint.id}`) }}</dt><dd><code>{{ endpoint.value }}</code><CopyButton :text="endpoint.value" :label="t('quickStart.ui.copyAddress')" /></dd></div>
            </dl>
            <p class="client-guide-note">{{ t('quickStart.tutorial.rootAddressHint') }}</p>
          </div>
        </div>
      </details>
    </article>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import CopyButton from '@/components/common/CopyButton.vue'
import Icon from '@/components/icons/Icon.vue'

type GuideId = 'codex' | 'ccswitch'
type SystemId = 'windows' | 'unix'
const props = defineProps<{ apiBase: string; activeGuide: GuideId }>()
const emit = defineEmits<{ (event: 'update:activeGuide', value: GuideId): void }>()
const { t } = useI18n()
const guides = [
  { id: 'codex', icon: 'terminal', descriptionKey: 'quickStart.tutorial.codexTabDescription' },
  { id: 'ccswitch', icon: 'grid', descriptionKey: 'quickStart.tutorial.ccSwitchTabDescription' },
] as const
const systems = ['windows', 'unix'] as const
const activeSystem = ref<SystemId>('windows')
const imageFailed = ref(false)
const screenshot = '/images/tutorials/cc-switch-main.webp'
const screenshotSource = 'https://github.com/farion1231/cc-switch/blob/ad22d45a8d3cabee5a95ef3eff58ac5cd2ecbeb8/assets/release-notes/v4.0.0/main-en.png'
const importFlow = ['importFlowKey', 'importFlowAction', 'importFlowConfirm'] as const
const instanceRoot = computed(() => props.apiBase.replace(/\/+$/, '').replace(/\/v1$/i, ''))
const codexConfig = computed(() => `model = "your-model-id"
model_provider = "modurelay"

[model_providers.modurelay]
name = "ModuRelay"
base_url = ${JSON.stringify(props.apiBase)}
env_key = "MODURELAY_API_KEY"
wire_api = "responses"
requires_openai_auth = false
supports_websockets = false`)
const environmentCode = computed(() => activeSystem.value === 'windows'
  ? '$env:MODURELAY_API_KEY="<your-api-key>"\ncodex'
  : 'export MODURELAY_API_KEY="<your-api-key>"\ncodex')
const windowsUserEnvironment = '[Environment]::SetEnvironmentVariable("MODURELAY_API_KEY", "<your-api-key>", "User")'
const ccSwitchFields = computed(() => [
  { id: 'name', value: 'ModuRelay' },
  { id: 'client', value: t('quickStart.guides.ccswitch.fieldValues.client') },
  { id: 'endpoint', value: instanceRoot.value },
  { id: 'key', value: t('quickStart.guides.ccswitch.fieldValues.key') },
  { id: 'model', value: t('quickStart.guides.ccswitch.fieldValues.model') },
])
const clientEndpoints = computed(() => [
  { id: 'manualCodex', value: instanceRoot.value },
  { id: 'manualGrok', value: `${instanceRoot.value}/v1` },
  { id: 'manualAntigravity', value: `${instanceRoot.value}/antigravity` },
])
function selectGuide(value: GuideId) { emit('update:activeGuide', value) }
function nextIndex(event: KeyboardEvent, index: number, length: number) {
  if (event.key === 'Home') return 0
  if (event.key === 'End') return length - 1
  if (event.key === 'ArrowRight') return (index + 1) % length
  if (event.key === 'ArrowLeft') return (index - 1 + length) % length
  return null
}
async function onGuideKeydown(event: KeyboardEvent, current: GuideId) {
  const index = nextIndex(event, guides.findIndex(guide => guide.id === current), guides.length)
  if (index === null) return
  event.preventDefault()
  const target = guides[index].id
  selectGuide(target)
  await nextTick()
  document.getElementById(`quick-start-${target}-tab`)?.focus()
}
async function onSystemKeydown(event: KeyboardEvent, current: SystemId) {
  const index = nextIndex(event, systems.indexOf(current), systems.length)
  if (index === null) return
  event.preventDefault()
  activeSystem.value = systems[index]
  await nextTick()
  document.getElementById(`quick-start-env-${activeSystem.value}-tab`)?.focus()
}
</script>

<style scoped>
.client-guides { min-width: 0; }
.client-guide-tabs { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin-bottom: 16px; }
.client-guide-tab { display: flex; min-width: 0; min-height: 76px; align-items: center; gap: 12px; padding: 14px 16px; border: 1px solid var(--color-border); border-radius: 12px; background: var(--color-surface); color: var(--color-text-secondary); text-align: left; transition: background-color 160ms, border-color 160ms, color 160ms; }
.client-guide-tab > svg { flex: none; }
.client-guide-tab > span { min-width: 0; flex: 1; }
.client-guide-tab strong { display: block; color: var(--color-text-primary); font-size: 14px; line-height: 22px; font-weight: 600; }
.client-guide-tab small { display: block; margin-top: 2px; font-size: 12px; line-height: 18px; }
.client-guide-tab[aria-selected='true'] { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); }
.client-guide-selected { visibility: hidden; }
[aria-selected='true'] > .client-guide-selected { visibility: visible; }
.client-guide-panel { min-width: 0; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); }
.client-guide-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 20px; padding: 20px 24px; border-bottom: 1px solid var(--color-border-subtle); }
.client-guide-header > div { min-width: 0; }
.client-guide-header h3 { color: var(--color-text-primary); font-size: 16px; line-height: 24px; font-weight: 650; }
.client-guide-header p { margin-top: 6px; color: var(--color-text-secondary); font-size: 14px; line-height: 24px; }
.client-guide-link { display: inline-flex; min-height: 36px; align-items: center; gap: 6px; color: var(--color-primary); font-size: 13px; line-height: 20px; font-weight: 500; overflow-wrap: anywhere; }
.client-guide-link > svg { flex: none; }
.client-guide-header > .client-guide-link { flex: none; }
.client-guide-link:hover { text-decoration: underline; text-underline-offset: 3px; }
.client-guide-columns { display: grid; grid-template-columns: minmax(0, .95fr) minmax(0, 1.05fr); gap: 32px; padding: 24px; }
.client-guide-instructions, .client-guide-examples, .client-guide-code-section { min-width: 0; }
.client-guide-panel h4 { color: var(--color-text-primary); font-size: 14px; line-height: 22px; font-weight: 600; }
.client-guide-install { margin-bottom: 24px; border-bottom: 1px solid var(--color-border-subtle); padding-bottom: 14px; }
.client-guide-panel summary { display: flex; min-height: 36px; align-items: center; gap: 8px; color: var(--color-text-primary); font-size: 13px; font-weight: 500; line-height: 22px; cursor: pointer; list-style: none; }
.client-guide-panel summary::-webkit-details-marker { display: none; }
.client-guide-panel summary > svg:last-child { flex: none; margin-left: auto; transition: transform 160ms; }
.client-guide-panel details[open] > summary > svg:last-child { transform: rotate(180deg); }
.client-guide-install-body { padding-top: 8px; }
.client-guide-install-body p, .client-guide-desktop p { font-size: 13px; line-height: 22px; color: var(--color-text-secondary); }
.client-guide-steps { display: grid; gap: 16px; margin-top: 16px; padding: 0; list-style: none; }
.client-guide-steps li { display: flex; min-width: 0; align-items: flex-start; gap: 12px; }
.client-guide-steps p { min-width: 0; color: var(--color-text-secondary); font-size: 14px; line-height: 25px; overflow-wrap: anywhere; }
.client-guide-step-number { display: flex; width: 26px; height: 26px; flex: none; align-items: center; justify-content: center; border-radius: 8px; background: var(--color-primary-soft); color: var(--color-primary); font-size: 12px; font-weight: 600; }
.client-guide-metadata { margin-top: 20px; }
.client-guide-metadata > div { display: grid; grid-template-columns: 96px minmax(0, 1fr); gap: 12px; padding: 12px 0; border-top: 1px solid var(--color-border-subtle); font-size: 13px; line-height: 22px; }
.client-guide-metadata dt { color: var(--color-text-secondary); font-weight: 500; }
.client-guide-metadata dd { min-width: 0; color: var(--color-text-primary); overflow-wrap: anywhere; }
.client-guide-metadata code { display: block; font-size: 12px; }
.client-guide-note { margin-top: 8px; color: var(--color-text-muted); font-size: 12px; line-height: 21px; overflow-wrap: anywhere; }
.client-guide-action { margin-top: 12px; }
.client-guide-code-heading { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 12px; }
.client-guide-code-section + .client-guide-code-section { margin-top: 24px; }
.client-guide-panel pre { min-width: 0; margin-top: 12px; overflow-x: auto; border-radius: 10px; padding: 16px; font-size: 12px; line-height: 23px; tab-size: 2; }
.client-guide-panel pre:focus-visible { outline-offset: 3px; }
.client-environment-tabs { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 12px; }
.client-environment-tabs button { min-height: 36px; padding: 6px 10px; border-radius: 7px; background: transparent; color: var(--color-text-secondary); font-size: 12px; line-height: 20px; transition: background-color 160ms, color 160ms; }
.client-environment-tabs button[aria-selected='true'] { background: var(--color-surface-soft); color: var(--color-text-primary); font-weight: 600; }
.client-guide-desktop { margin-top: 12px; }
.client-guide-desktop p { margin-top: 8px; }
.client-guide-validation { display: flex; align-items: flex-start; gap: 12px; padding: 18px 24px; border-top: 1px solid var(--color-border-subtle); background: var(--color-surface-soft); border-radius: 0 0 16px 16px; }
.client-guide-validation > svg { flex: none; margin-top: 2px; color: var(--color-primary); }
.client-guide-validation p { margin-top: 4px; font-size: 13px; line-height: 23px; color: var(--color-text-secondary); }
.client-import-flow { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-top: 14px; padding: 12px 0; list-style: none; border-block: 1px solid var(--color-border-subtle); }
.client-import-flow li { display: flex; align-items: center; gap: 6px; color: var(--color-text-secondary); font-size: 12px; line-height: 22px; }
.client-import-flow li > span { color: var(--color-primary); font-variant-numeric: tabular-nums; }
.client-guide-manual { padding: 14px 24px 18px; border-top: 1px solid var(--color-border-subtle); }
.client-guide-manual-content { display: grid; grid-template-columns: minmax(0, .95fr) minmax(0, 1.05fr); gap: 32px; padding-top: 8px; }
.client-guide-manual .client-guide-metadata { margin-top: 12px; }
.client-guide-value, .client-guide-addresses code { font-family: var(--font-mono, ui-monospace, monospace); }
.client-guide-addresses { margin-top: 8px; }
.client-guide-addresses > div { padding: 10px 0; }
.client-guide-addresses dt { color: var(--color-text-secondary); font-size: 12px; line-height: 20px; }
.client-guide-addresses dd { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 10px; }
.client-guide-addresses code { min-width: 0; color: var(--color-text-primary); font-size: 12px; line-height: 22px; overflow-wrap: anywhere; }
.client-guide-figure { min-width: 0; margin: 0; }
.client-guide-figure-heading { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; }
.client-guide-image-link { display: block; border: 1px solid var(--color-border); border-radius: 10px; overflow: hidden; background: var(--color-surface-soft); }
.client-guide-figure img { display: block; width: 100%; height: auto; }
.client-guide-figure figcaption { margin-top: 10px; color: var(--color-text-muted); font-size: 12px; line-height: 21px; }
.client-guide-figure figcaption a { margin-left: 8px; color: var(--color-primary); text-decoration: underline; text-underline-offset: 3px; }
.client-guide-image-fallback { display: flex; min-height: 180px; align-items: center; justify-content: center; gap: 12px; background: var(--color-surface-soft); color: var(--color-text-secondary); padding: 20px; font-size: 13px; line-height: 23px; border-radius: 10px; }
.client-guide-figure + .client-guide-link { margin-top: 12px; }
.client-guides :is(button, a, summary, [tabindex='0']):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.client-guides :deep(.copy-btn) { min-width: 36px; min-height: 36px; justify-content: center; flex: none; }
@media (max-width: 1100px) { .client-guide-columns, .client-guide-manual-content { grid-template-columns: minmax(0, 1fr); gap: 24px; } .client-guide-header { flex-wrap: wrap; gap: 8px; } }
@media (max-width: 639px) { .client-guide-tabs { gap: 8px; } .client-guide-tab { gap: 8px; padding: 12px; align-items: flex-start; } .client-guide-tab > svg:first-child { width: 18px; height: 18px; margin-top: 2px; } .client-guide-selected { display: none; } .client-guide-tab small { font-size: 12px; } .client-guide-columns { padding: 18px 16px; } .client-guide-header { padding: 18px 16px; } .client-guide-validation, .client-guide-manual { padding: 16px; } .client-guide-metadata > div { grid-template-columns: minmax(0, 1fr); gap: 4px; } }
@media (pointer: coarse), (max-width: 639px) { .client-guide-link, .client-guide-panel summary, .client-environment-tabs button { min-height: 40px; } .client-guides :deep(.copy-btn) { min-width: 40px; min-height: 40px; } }
@media (prefers-reduced-motion: reduce) { .client-guides *, .client-guide-panel summary > svg:last-child { transition: none; } }
@media (forced-colors: active) { .client-guide-panel, .client-guide-tab, .client-guide-image-link { border-color: CanvasText; } .client-guide-tab[aria-selected='true'] { border-color: Highlight; outline: 1px solid Highlight; outline-offset: -3px; } .client-guide-link, .client-guide-step-number { color: LinkText; } }
</style>
