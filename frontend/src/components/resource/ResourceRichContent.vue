<template>
  <div v-if="preview" class="resource-rich-content">{{ previewText }}</div>
  <div v-else class="resource-rich-content" v-html="safeContent" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import DOMPurify from 'dompurify'

const props = defineProps<{ content: string; preview?: boolean }>()

const safeContent = computed(() => {
  const source = props.content.trim()
  if (!source) return ''
  const html = /<\/?[a-z][\s\S]*>/i.test(source) ? source : source.replace(/[&<>"']/g, character => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[character] || character)).replace(/\r?\n/g, '<br>')
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS: ['p', 'br', 'strong', 'b', 'em', 'i', 'u', 's', 'ul', 'ol', 'li', 'blockquote', 'pre', 'code', 'a'],
    ALLOWED_ATTR: ['href', 'target', 'rel'],
    FORBID_ATTR: ['style', 'class', 'id'],
    ALLOW_DATA_ATTR: false,
  })
})

// List previews remain plain text inside their post link. The detail view
// retains the same sanitized rich content and all of its supported formatting.
const previewText = computed(() => {
  const node = document.createElement('div')
  node.innerHTML = safeContent.value.replace(/<br\s*\/?>|<\/(?:p|li|blockquote|pre)>/gi, '$& ')
  return (node.textContent || '').replace(/\s+/g, ' ').trim()
})
</script>
