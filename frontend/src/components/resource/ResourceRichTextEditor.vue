<template>
  <div class="resource-editor" :class="{ 'is-disabled': disabled }">
    <div class="resource-editor__toolbar">
      <div class="resource-editor__tools">
        <button
          v-for="tool in tools"
          :key="tool.command"
          type="button"
          :title="t(`resourceCenter.editor.${tool.label}`)"
          :aria-label="t(`resourceCenter.editor.${tool.label}`)"
          :disabled="disabled"
          @mousedown.prevent
          @click="applyCommand(tool.command, tool.value)"
        >
          <span v-if="tool.symbol" :class="{ 'is-italic': tool.command === 'italic' }">{{ tool.symbol }}</span>
          <Icon v-else :name="tool.icon || 'link'" size="sm" />
        </button>
      </div>
      <span class="resource-editor__count">{{ textLength }}/{{ maxLength }}</span>
    </div>

    <div
      ref="editor"
      class="resource-editor__surface"
      role="textbox"
      aria-multiline="true"
      :aria-label="placeholder"
      :data-placeholder="placeholder"
      :contenteditable="!disabled"
      @input="onInput"
      @keydown="onKeydown"
    />
  </div>
</template>

<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'

const props = withDefaults(defineProps<{
  modelValue: string
  placeholder?: string
  maxLength?: number
  disabled?: boolean
}>(), {
  placeholder: '',
  maxLength: 5000,
  disabled: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
  'update:textLength': [value: number]
}>()

const { t } = useI18n()
const editor = ref<HTMLElement | null>(null)
const textLength = ref(0)
let lastValidHTML = ''

const tools = [
  { command: 'bold', symbol: 'B', label: 'bold' },
  { command: 'italic', symbol: 'I', label: 'italic' },
  { command: 'underline', symbol: 'U', label: 'underline' },
  { command: 'insertUnorderedList', symbol: '•', label: 'bulletedList' },
  { command: 'formatBlock', value: 'blockquote', symbol: '“', label: 'quote' },
  { command: 'createLink', icon: 'link' as const, label: 'link' },
]

function sanitize(value: string): string {
  return DOMPurify.sanitize(value, {
    ALLOWED_TAGS: ['p', 'br', 'strong', 'b', 'em', 'i', 'u', 's', 'ul', 'ol', 'li', 'blockquote', 'pre', 'code', 'a'],
    ALLOWED_ATTR: ['href', 'target', 'rel'],
    FORBID_ATTR: ['style', 'class', 'id'],
    ALLOW_DATA_ATTR: false,
  })
}

function plainText(value: string): string {
  const node = document.createElement('div')
  node.innerHTML = value
  return (node.textContent || '').replace(/\u00a0/g, ' ').trim()
}

function sync(value: string): void {
  const clean = sanitize(value)
  const length = plainText(clean).length
  textLength.value = length
  emit('update:textLength', length)
  if (length > props.maxLength) {
    if (editor.value) editor.value.innerHTML = lastValidHTML
    textLength.value = plainText(lastValidHTML).length
    emit('update:textLength', textLength.value)
    return
  }
  lastValidHTML = clean
  emit('update:modelValue', clean)
}

function onInput(): void {
  if (editor.value) sync(editor.value.innerHTML)
}

function applyCommand(command: string, value?: string): void {
  if (props.disabled || !editor.value) return
  editor.value.focus()
  if (command === 'createLink') {
    const url = window.prompt('URL')?.trim()
    if (!url) return
    document.execCommand('createLink', false, url)
  } else {
    document.execCommand(command, false, value)
  }
  onInput()
}

function onKeydown(event: KeyboardEvent): void {
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
    event.preventDefault()
    editor.value?.blur()
  }
}

async function render(value: string): Promise<void> {
  lastValidHTML = sanitize(value)
  textLength.value = plainText(lastValidHTML).length
  emit('update:textLength', textLength.value)
  await nextTick()
  if (editor.value && editor.value.innerHTML !== lastValidHTML) editor.value.innerHTML = lastValidHTML
}

watch(() => props.modelValue, value => {
  if (editor.value && sanitize(editor.value.innerHTML) !== sanitize(value)) void render(value)
})

onMounted(() => {
  void render(props.modelValue)
})
</script>

<style scoped>
.resource-editor {
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--color-border-strong);
  border-radius: 12px;
  background: var(--color-surface);
  transition:
    border-color var(--motion-fast) var(--ease-standard),
    box-shadow var(--motion-fast) var(--ease-standard);
}

.resource-editor:focus-within {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-ring);
}

.resource-editor.is-disabled {
  opacity: .6;
}

.resource-editor__toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  min-height: 44px;
  padding: 5px 8px;
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-surface-soft);
}

.resource-editor__tools {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
}

.resource-editor__tools button {
  display: grid;
  min-width: 32px;
  height: 32px;
  place-items: center;
  padding: 0 7px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  font: inherit;
  font-size: .875rem;
  font-weight: 650;
}

.resource-editor__tools button:hover:not(:disabled) {
  background: var(--color-surface);
  color: var(--color-primary);
}

.resource-editor__tools button:disabled {
  cursor: not-allowed;
}

.is-italic {
  font-style: italic;
}

.resource-editor__count {
  flex: 0 0 auto;
  margin-inline-start: auto;
  padding: 0 5px;
  color: var(--color-text-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: .75rem;
}

.resource-editor__surface {
  min-height: 132px;
  max-height: 340px;
  overflow-y: auto;
  overflow-wrap: anywhere;
  padding: 12px 13px;
  outline: none;
  color: var(--color-text-primary);
  font-size: .875rem;
  line-height: 1.75;
}

.resource-editor__surface:empty::before {
  color: var(--color-text-muted);
  content: attr(data-placeholder);
  pointer-events: none;
}

.resource-editor__tools button:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 1px;
}

@media (max-width: 640px) {
  .resource-editor__surface {
    font-size: 1rem;
  }
}

@media (pointer: coarse) {
  .resource-editor__tools button {
    min-width: 44px;
    min-height: 44px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .resource-editor {
    transition: none;
  }
}

@media (forced-colors: active) {
  .resource-editor__tools button:focus-visible {
    outline-color: Highlight;
  }
}
</style>
