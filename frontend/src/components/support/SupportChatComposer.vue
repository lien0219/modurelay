<template>
  <form class="support-chat-composer" :class="{ 'is-conversation': conversationLayout }" @submit.prevent="submit">
    <label class="sr-only" :for="inputID">{{ t('supportChat.compose') }}</label>
    <textarea
      :id="inputID"
      v-model="draft"
      class="support-chat-composer__input"
      :placeholder="t('supportChat.compose')"
      :aria-describedby="[descriptionId, conversationLayout ? hintID : undefined].filter(Boolean).join(' ') || undefined"
      :readonly="busy"
      :disabled="disabled"
      maxlength="2000"
      rows="2"
      data-testid="support-chat-input"
      @keydown="handleKeys"
    />
    <div class="support-chat-composer__footer">
      <span v-if="conversationLayout" :id="hintID" class="support-chat-composer__hint">{{ t('supportChat.keyboardHint') }}</span>
      <button class="btn btn-primary support-chat-composer__send" type="submit" :disabled="disabled || busy || cooldownSeconds > 0 || !draft.trim()" data-testid="support-chat-send">
        <Icon v-if="!busy" name="arrowUp" size="sm" aria-hidden="true" />
        <span>{{ cooldownSeconds > 0 ? t('supportChat.sendCooldown', { seconds: cooldownSeconds }) : busy ? t('supportChat.sending') : t('supportChat.send') }}</span>
      </button>
    </div>
  </form>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const props = withDefaults(defineProps<{ busy?: boolean; disabled?: boolean; descriptionId?: string; conversationLayout?: boolean; cooldownSeconds?: number }>(), { cooldownSeconds: 0 })
const draft = defineModel<string>({ required: true })
const emit = defineEmits<{ send: [content: string] }>()
const { t } = useI18n()
const inputID = `support-chat-composer-${useId()}`
const hintID = `${inputID}-hint`

function submit() {
  const content = draft.value.trim()
  if (props.busy || props.disabled || props.cooldownSeconds > 0 || !content || content.length > 2000) return
  emit('send', content)
}

function handleKeys(event: KeyboardEvent) {
  if (event.key !== 'Enter' || event.shiftKey || event.altKey || event.ctrlKey || event.metaKey || event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  if (!event.repeat) submit()
}
</script>

<style scoped>
.support-chat-composer {
  display: grid;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 0.375rem;
  padding: 0.3125rem;
  border: 1px solid var(--color-border-strong);
  border-radius: 0.75rem;
  background: var(--color-surface);
}
.support-chat-composer:focus-within {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 2px var(--color-primary-ring);
}
.support-chat-composer__input {
  width: 100%;
  min-width: 0;
  min-height: 2.75rem;
  padding: 0.3125rem 0.5rem;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font-size: 1rem;
  line-height: 1.25;
  resize: none;
}
.support-chat-composer__input::placeholder { color: var(--color-text-secondary); }
.support-chat-composer__input:focus { outline: none; }
.support-chat-composer__footer { display: contents; }
.support-chat-composer__send {
  min-width: 4.75rem;
  min-height: 2.75rem;
  max-width: 8rem;
  gap: 0.25rem;
  padding-inline: 0.6875rem;
  white-space: normal;
}
.support-chat-composer.is-conversation {
  grid-template-columns: minmax(0, 1fr);
  gap: 0.5rem;
  padding: 0.5rem;
  border-color: transparent;
  border-radius: 0.625rem;
}
.support-chat-composer.is-conversation:focus-within {
  border-color: var(--color-primary-border);
  box-shadow: 0 0 0 2px var(--color-primary-ring);
}
.is-conversation .support-chat-composer__input { min-height: 4.5rem; padding: 0.25rem; line-height: 1.6; }
.is-conversation .support-chat-composer__footer { display: flex; align-items: center; justify-content: space-between; gap: 0.75rem; }
.support-chat-composer__hint { color: var(--color-text-secondary); font-size: 0.75rem; line-height: 1.5; }
.is-conversation .support-chat-composer__send { min-width: 5.5rem; min-height: 2.25rem; margin-inline-start: auto; }
@media (max-width: 639px) {
  .is-conversation .support-chat-composer__input { min-height: 3.5rem; }
  .is-conversation .support-chat-composer__send { min-height: 2.75rem; }
  .support-chat-composer__hint { max-width: 14rem; }
}
@media (forced-colors: active) {
  .support-chat-composer__input:focus-visible {
    outline: 2px solid Highlight;
    outline-offset: -2px;
  }
}
</style>
