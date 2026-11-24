<template>
  <button
    type="button"
    @click="toggle"
    class="mr-toggle relative inline-flex shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60 dark:focus-visible:ring-offset-dark-800"
    :class="[
      size === 'sm' ? 'h-5 w-9' : 'h-6 w-11',
      modelValue ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600',
      `mr-toggle--${size}`,
    ]"
    :disabled="disabled"
    role="switch"
    :aria-checked="modelValue"
    :aria-label="label"
  >
    <span
      class="mr-toggle__thumb pointer-events-none inline-block transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out"
      :class="[
        size === 'sm' ? 'h-4 w-4' : 'h-5 w-5',
        modelValue ? (size === 'sm' ? 'translate-x-4' : 'translate-x-5') : 'translate-x-0',
      ]"
    />
  </button>
</template>

<script setup lang="ts">
const props = withDefaults(defineProps<{
  modelValue: boolean
  disabled?: boolean
  label?: string
  size?: 'sm' | 'md'
}>(), { size: 'md' })

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
}>()

function toggle() {
  emit('update:modelValue', !props.modelValue)
}
</script>
