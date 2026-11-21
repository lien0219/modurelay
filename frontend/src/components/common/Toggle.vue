<template>
  <button
    type="button"
    @click="toggle"
    class="mr-toggle relative inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60 dark:focus-visible:ring-offset-dark-800"
    :class="[modelValue ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600']"
    :disabled="disabled"
    role="switch"
    :aria-checked="modelValue"
    :aria-label="label"
  >
    <span
      class="mr-toggle__thumb pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow ring-0 transition-transform duration-200 ease-in-out"
      :class="[modelValue ? 'translate-x-5' : 'translate-x-0']"
    />
  </button>
</template>

<script setup lang="ts">
const props = defineProps<{
  modelValue: boolean
  disabled?: boolean
  label?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
}>()

function toggle() {
  emit('update:modelValue', !props.modelValue)
}
</script>

<style scoped>
html.mr-console-theme .mr-toggle {
  border-color: var(--color-border);
  background-color: var(--color-surface-soft);
  box-shadow: inset 0 1px 2px var(--color-border-subtle), inset 0 -1px 0 var(--glass-highlight);
  transition: background-color 160ms ease, border-color 160ms ease, box-shadow 160ms ease;
}

html.mr-console-theme .mr-toggle[aria-checked='true'] {
  border-color: var(--color-action);
  background-color: var(--color-action);
}

html.mr-console-theme .mr-toggle:hover:not(:disabled) {
  border-color: var(--color-primary-border);
}

html.mr-console-theme .mr-toggle[aria-checked='true']:hover:not(:disabled) {
  border-color: var(--color-action-hover);
  background-color: var(--color-action-hover);
}

html.mr-console-theme .mr-toggle:focus-visible {
  outline: 2px solid var(--color-action);
  outline-offset: 2px;
  box-shadow: 0 0 0 4px var(--color-primary-ring);
}

html.mr-console-theme .mr-toggle__thumb {
  background-color: var(--color-surface-raised);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs);
  transition: transform 180ms ease, background-color 160ms ease;
}

html.mr-console-theme .mr-toggle[aria-checked='true'] .mr-toggle__thumb {
  background-color: var(--color-on-action);
}

html.mr-console-theme .mr-toggle:disabled {
  opacity: 0.65;
  box-shadow: none;
}

@media (prefers-reduced-motion: reduce) {
  html.mr-console-theme .mr-toggle,
  html.mr-console-theme .mr-toggle__thumb {
    transition: none;
  }
}

@media (forced-colors: active) {
  html.mr-console-theme .mr-toggle {
    forced-color-adjust: none;
    border-color: ButtonText;
    background-color: Canvas;
  }

  html.mr-console-theme .mr-toggle[aria-checked='true'] {
    border-color: Highlight;
    background-color: Highlight;
  }

  html.mr-console-theme .mr-toggle .mr-toggle__thumb {
    background-color: ButtonText;
  }

  html.mr-console-theme .mr-toggle[aria-checked='true'] .mr-toggle__thumb {
    background-color: HighlightText;
  }
}
</style>
