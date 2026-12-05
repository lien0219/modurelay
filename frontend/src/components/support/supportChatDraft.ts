import type { SupportChatInput } from '@/api/supportChat'

// Owned by the launcher, not the transient chat panel. Kept in memory only;
// replacing the signed-in identity replaces this object and its pending send.
export interface SupportChatDraft {
  draft: string
  conversationID: number | null
  retryNotBefore?: number
  sendRetryNotBefore?: number
  retry?: SupportChatInput & { conversation_id: number }
}

export function createSupportChatDraft(): SupportChatDraft {
  return { draft: '', conversationID: null }
}
