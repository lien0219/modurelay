<template>
  <div class="profile-information">
    <section data-testid="profile-overview-hero" class="profile-overview">
      <div class="profile-overview-identity">
        <div class="profile-overview-avatar">
          <img v-if="avatarUrl" :src="avatarUrl" :alt="displayName" class="h-full w-full object-cover" >
          <span v-else>{{ avatarInitial }}</span>
        </div>
        <div class="min-w-0 flex-1">
          <div class="profile-overview-name">
            <h2>{{ displayName }}</h2>
            <span :class="['badge', user?.role === 'admin' ? 'badge-primary' : 'badge-gray']">
              {{ user?.role === 'admin' ? t('profile.administrator') : t('profile.user') }}
            </span>
            <span :class="['badge', user?.status === 'active' ? 'badge-success' : 'badge-danger']">
              {{ user?.status === 'active' ? t('common.active') : t('common.disabled') }}
            </span>
          </div>
          <p class="profile-overview-email">{{ primaryEmailDisplay }}</p>
          <div v-if="sourceHints.length" class="profile-overview-sources">
            <span v-for="hint in sourceHints" :key="hint.key">
              <Icon name="link" size="sm" />
              {{ hint.text }}
            </span>
          </div>
        </div>
      </div>
      <div class="profile-overview-metrics">
        <div data-testid="profile-overview-metric-balance" class="profile-overview-metric">
          <p>{{ t('profile.accountBalance') }}</p>
          <strong>{{ formatCurrency(user?.balance || 0) }}</strong>
        </div>
        <div data-testid="profile-overview-metric-concurrency" class="profile-overview-metric">
          <p>{{ t('profile.concurrencyLimit') }}</p>
          <strong>{{ user?.concurrency || 0 }}</strong>
        </div>
        <div data-testid="profile-overview-metric-member-since" class="profile-overview-metric">
          <p>{{ t('profile.memberSince') }}</p>
          <strong>{{ memberSinceLabel }}</strong>
        </div>
      </div>
    </section>

    <div class="profile-details">
      <div data-testid="profile-main-column" class="profile-main-column">
        <section data-testid="profile-basics-panel" class="card profile-card">
          <div class="profile-card-header">
            <h3>{{ t('profile.basicsTitle') }}</h3>
            <p class="mt-1">{{ t('profile.basicsDescription') }}</p>
          </div>
          <div class="profile-basics-content profile-card-body">
            <div class="profile-avatar-column">
              <ProfileAvatarCard :user="user" embedded />
            </div>
            <div class="profile-edit-column">
              <ProfileEditForm :initial-username="user?.username || ''" embedded />
            </div>
          </div>
        </section>

        <section data-testid="profile-auth-bindings-panel" class="card profile-card profile-bindings-panel">
          <ProfileIdentityBindingsSection
            :user="user"
            :linuxdo-enabled="linuxdoEnabled"
            :dingtalk-enabled="dingtalkEnabled"
            :oidc-enabled="oidcEnabled"
            :oidc-provider-name="oidcProviderName"
            :wechat-enabled="wechatEnabled"
            :wechat-open-enabled="wechatOpenEnabled"
            :wechat-mp-enabled="wechatMpEnabled"
            embedded
            compact
          />
        </section>
      </div>

      <div data-testid="profile-side-column" class="profile-side-column">
        <section v-if="sourceHints.length" class="profile-sources-panel">
          <div class="profile-sources-heading">
            <h3>{{ t('profile.linkedProfileSources') }}</h3>
            <p>{{ t('profile.linkedProfileSourcesDescription') }}</p>
          </div>
          <div class="profile-sources-list">
            <div v-for="hint in sourceHints" :key="hint.key" class="profile-source-item">
              <Icon name="link" size="sm" />
              <span>{{ hint.text }}</span>
            </div>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ProfileAvatarCard from '@/components/user/profile/ProfileAvatarCard.vue'
import ProfileEditForm from '@/components/user/profile/ProfileEditForm.vue'
import ProfileIdentityBindingsSection from '@/components/user/profile/ProfileIdentityBindingsSection.vue'
import type { User, UserAuthBindingStatus, UserAuthProvider, UserProfileSourceContext } from '@/types'

const props = withDefaults(defineProps<{
  user: User | null
  linuxdoEnabled?: boolean
  dingtalkEnabled?: boolean
  oidcEnabled?: boolean
  oidcProviderName?: string
  wechatEnabled?: boolean
  wechatOpenEnabled?: boolean
  wechatMpEnabled?: boolean
}>(), {
  linuxdoEnabled: false,
  dingtalkEnabled: false,
  oidcEnabled: false,
  oidcProviderName: 'OIDC',
  wechatEnabled: false,
  wechatOpenEnabled: undefined,
  wechatMpEnabled: undefined,
})

const { t, locale } = useI18n()

function normalizeBindingStatus(binding: boolean | UserAuthBindingStatus | undefined): boolean | null {
  if (typeof binding === 'boolean') {
    return binding
  }
  if (!binding) {
    return null
  }
  if (typeof binding.bound === 'boolean') {
    return binding.bound
  }
  return Boolean(binding.provider_subject || binding.issuer || binding.provider_key)
}

function isEmailBound(user: User | null | undefined): boolean {
  if (typeof user?.email_bound === 'boolean') {
    return user.email_bound
  }

  const nested = user?.auth_bindings?.email ?? user?.identity_bindings?.email
  const normalized = normalizeBindingStatus(nested)
  return normalized ?? false
}

const avatarUrl = computed(() => props.user?.avatar_url?.trim() || '')
const displayName = computed(() => props.user?.username?.trim() || props.user?.email?.trim() || t('profile.user'))
const primaryEmailDisplay = computed(() => {
  const email = props.user?.email?.trim() || ''
  if (!email) {
    return ''
  }
  if (email.endsWith('.invalid') && !isEmailBound(props.user)) {
    return ''
  }
  return email
})
const avatarInitial = computed(() => displayName.value.charAt(0).toUpperCase() || 'U')
const memberSinceLabel = computed(() => {
  const raw = props.user?.created_at?.trim()
  if (!raw) {
    return '-'
  }

  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) {
    return '-'
  }

  return new Intl.DateTimeFormat(locale.value, {
    year: 'numeric',
    month: 'short',
  }).format(date)
})

const providerLabels = computed<Record<UserAuthProvider, string>>(() => ({
  email: t('profile.authBindings.providers.email'),
  linuxdo: t('profile.authBindings.providers.linuxdo'),
  dingtalk: t('profile.authBindings.providers.dingtalk'),
  oidc: t('profile.authBindings.providers.oidc', { providerName: props.oidcProviderName }),
  wechat: t('profile.authBindings.providers.wechat'),
  github: 'GitHub',
  google: 'Google'
}))

function formatCurrency(value: number): string {
  return `$${value.toFixed(2)}`
}

function normalizeProvider(value: string): UserAuthProvider | null {
  const normalized = value.trim().toLowerCase()
  if (
    normalized === 'email' ||
    normalized === 'linuxdo' ||
    normalized === 'dingtalk' ||
    normalized === 'wechat' ||
    normalized === 'github' ||
    normalized === 'google'
  ) {
    return normalized
  }
  if (normalized === 'oidc' || normalized.startsWith('oidc:') || normalized.startsWith('oidc/')) {
    return 'oidc'
  }
  return null
}

function readObjectString(source: Record<string, unknown>, ...keys: string[]): string {
  for (const key of keys) {
    const value = source[key]
    if (typeof value === 'string' && value.trim()) {
      return value.trim()
    }
  }
  return ''
}

function resolveThirdPartySource(
  rawSource: string | UserProfileSourceContext | null | undefined
): { provider: UserAuthProvider; label: string } | null {
  if (!rawSource) {
    return null
  }

  if (typeof rawSource === 'string') {
    const provider = normalizeProvider(rawSource)
    if (!provider || provider === 'email') {
      return null
    }
    return {
      provider,
      label: providerLabels.value[provider]
    }
  }

  const sourceRecord = rawSource as Record<string, unknown>
  const provider = normalizeProvider(
    readObjectString(sourceRecord, 'provider', 'source', 'provider_type', 'auth_provider')
  )
  if (!provider || provider === 'email') {
    return null
  }

  const explicitLabel = readObjectString(
    sourceRecord,
    'provider_label',
    'label',
    'provider_name',
    'providerName'
  )

  return {
    provider,
    label: explicitLabel || providerLabels.value[provider]
  }
}

const sourceHints = computed(() => {
  const currentUser = props.user
  if (!currentUser) {
    return []
  }

  const hints: Array<{ key: string; text: string }> = []
  const avatarSource = resolveThirdPartySource(
    currentUser.profile_sources?.avatar ?? currentUser.avatar_source
  )
  const usernameSource = resolveThirdPartySource(
    currentUser.profile_sources?.username ??
      currentUser.profile_sources?.display_name ??
      currentUser.profile_sources?.nickname ??
      currentUser.display_name_source ??
      currentUser.username_source ??
      currentUser.nickname_source
  )

  if (avatarSource) {
    hints.push({
      key: 'avatar',
      text: t('profile.authBindings.source.avatar', { providerName: avatarSource.label })
    })
  }

  if (usernameSource) {
    hints.push({
      key: 'username',
      text: t('profile.authBindings.source.username', { providerName: usernameSource.label })
    })
  }

  return hints
})
</script>

<style scoped>
.profile-information, .profile-details, .profile-main-column { display: grid; min-width: 0; gap: 20px; }
.profile-side-column:empty { display: none; }
.profile-overview {
  position: relative;
  isolation: isolate;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 24px;
  padding: 26px;
  border: 1px solid var(--color-border);
  border-radius: 20px;
  color: var(--color-text-primary);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-md);
}
.profile-overview::before {
  position: absolute;
  z-index: -1;
  inset: 0;
  border-radius: inherit;
  background: var(--color-surface);
  content: '';
  pointer-events: none;
}
.profile-overview-identity { display: flex; align-items: center; gap: 18px; min-width: 0; }
.profile-overview-avatar { display: grid; width: 66px; height: 66px; flex-shrink: 0; place-items: center; overflow: hidden; border: 1px solid var(--color-primary-border); border-radius: 20px; color: var(--color-primary-hover); background: var(--color-primary-soft); font-size: 26px; font-weight: 650; }
.profile-overview-name { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 7px; }
.profile-overview-name h2 { margin-right: 3px; font-size: 23px; font-weight: 650; letter-spacing: -.025em; line-height: 1.35; overflow-wrap: anywhere; }
.profile-overview-email { margin-top: 7px; color: var(--color-text-secondary); font-size: 13px; line-height: 1.65; overflow-wrap: anywhere; }
.profile-overview-sources { display: flex; flex-wrap: wrap; gap: 7px 14px; margin-top: 9px; color: var(--color-text-muted); font-size: 12px; line-height: 1.5; }
.profile-overview-sources span { display: inline-flex; align-items: flex-start; gap: 5px; min-width: 0; overflow-wrap: anywhere; }
.profile-overview-sources :deep(svg) { margin-top: 1px; flex-shrink: 0; }
.profile-overview-metrics { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); min-width: 365px; }
.profile-overview-metric { min-width: 0; padding: 3px 18px; border-left: 1px solid var(--color-border); }
.profile-overview-metric p { margin-bottom: 8px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.profile-overview-metric strong { display: block; color: var(--color-text-primary); font-size: 20px; font-weight: 650; line-height: 1.4; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.profile-overview-metric:last-child strong { font-size: 16px; }
.profile-basics-content { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 24px; align-items: stretch; }
.profile-avatar-column, .profile-edit-column { min-width: 0; }
.profile-avatar-column { display: flex; align-items: center; }
.profile-avatar-column :deep(.profile-avatar-body) { align-items: center; }
.profile-edit-column { display: flex; align-items: center; padding-left: 24px; border-left: 1px solid var(--color-border); }
.profile-edit-column :deep(.profile-embedded) { width: 100%; }
.profile-edit-column :deep(form) { width: 100%; }
.profile-bindings-panel { padding: 0; }
.profile-sources-panel { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px 24px; padding: 18px 22px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface-soft); }
.profile-sources-heading { min-width: 0; }
.profile-sources-heading h3 { font-size: 14px; font-weight: 600; color: var(--color-text-primary); }
.profile-sources-heading p { margin-top: 5px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.65; overflow-wrap: anywhere; }
.profile-sources-list { display: flex; flex-wrap: wrap; gap: 8px 18px; min-width: 0; }
.profile-source-item { display: flex; align-items: flex-start; gap: 8px; min-width: 0; color: var(--color-text-secondary); font-size: 12px; line-height: 1.65; overflow-wrap: anywhere; }
.profile-source-item :deep(svg) { flex-shrink: 0; margin-top: 3px; color: var(--color-primary-hover); }
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .profile-overview::before { background: var(--glass-bg); -webkit-backdrop-filter: blur(var(--glass-blur)) saturate(var(--glass-saturate)); backdrop-filter: blur(var(--glass-blur)) saturate(var(--glass-saturate)); }
}
@media (max-width: 1200px) {
  .profile-overview { grid-template-columns: minmax(0, 1fr); gap: 22px; }
  .profile-overview-metrics { min-width: 0; padding-top: 20px; border-top: 1px solid var(--color-border); }
  .profile-overview-metric:first-child { padding-left: 0; border-left: 0; }
}
@media (max-width: 767px) {
  .profile-basics-content { grid-template-columns: minmax(0, 1fr); gap: 22px; }
  .profile-avatar-column, .profile-edit-column { display: block; }
  .profile-avatar-column :deep(.profile-avatar-body) { align-items: flex-start; }
  .profile-edit-column { padding-top: 22px; padding-left: 0; border-top: 1px solid var(--color-border); border-left: 0; }
}
@media (max-width: 639px) {
  .profile-information, .profile-details, .profile-main-column { gap: 18px; }
  .profile-overview { padding: 20px 18px; border-radius: 18px; }
  .profile-overview-identity { align-items: flex-start; gap: 13px; }
  .profile-overview-avatar { width: 52px; height: 52px; border-radius: 16px; font-size: 22px; }
  .profile-overview-name h2 { width: 100%; font-size: 21px; margin-bottom: 2px; }
  .profile-overview-metric { padding-inline: 11px; }
  .profile-overview-metric strong { font-size: 18px; }
  .profile-overview-metric:last-child strong { font-size: 13px; }
  .profile-sources-panel { padding: 16px 18px; }
}
@media (prefers-reduced-transparency: reduce) {
  .profile-overview::before { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; }
}
@media (forced-colors: active) {
  .profile-overview, .profile-overview-avatar, .profile-sources-panel { border-color: CanvasText; box-shadow: none; }
  .profile-overview::before { background: Canvas; -webkit-backdrop-filter: none; backdrop-filter: none; }
}
</style>
