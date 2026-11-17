<template>
  <AppLayout>
    <div
      data-testid="profile-shell"
      class="profile-page console-data-page"
    >
      <header class="console-data-heading">
        <div>
          <h1 class="console-data-title">{{ t('profile.title') }}</h1>
          <p class="console-data-description">{{ t('profile.description') }}</p>
        </div>
      </header>
      <ProfileInfoCard
        :user="user"
        :linuxdo-enabled="linuxdoOAuthEnabled"
        :dingtalk-enabled="dingtalkOAuthEnabled"
        :oidc-enabled="oidcOAuthEnabled"
        :oidc-provider-name="oidcOAuthProviderName"
        :wechat-enabled="wechatOAuthEnabled"
        :wechat-open-enabled="wechatOAuthOpenEnabled"
        :wechat-mp-enabled="wechatOAuthMPEnabled"
      />

      <div
        v-if="contactInfo"
        class="profile-support"
      >
        <div class="profile-support-content">
          <div class="profile-support-icon">
            <Icon name="chat" size="lg" />
          </div>
          <div class="min-w-0">
            <h3 class="font-semibold">
              {{ t('common.contactSupport') }}
            </h3>
            <p class="mt-1 text-sm">{{ contactInfo }}</p>
          </div>
        </div>
      </div>

      <div class="profile-security-grid">
        <ProfilePasswordForm />
        <div class="profile-security-stack">
          <ProfileTotpCard />
          <ProfilePasskeyCard :enabled="passkeyEnabled" />
        </div>
      </div>

      <ProfileBalanceNotifyCard
        v-if="user && balanceLowNotifyEnabled"
        :enabled="user.balance_notify_enabled ?? true"
        :threshold="user.balance_notify_threshold"
        :extra-emails="user.balance_notify_extra_emails ?? []"
        :system-default-threshold="systemDefaultThreshold"
        :user-email="user.email"
      />

    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Icon } from '@/components/icons'
import AppLayout from '@/components/layout/AppLayout.vue'
import ProfileBalanceNotifyCard from '@/components/user/profile/ProfileBalanceNotifyCard.vue'
import ProfileInfoCard from '@/components/user/profile/ProfileInfoCard.vue'
import ProfilePasswordForm from '@/components/user/profile/ProfilePasswordForm.vue'
import ProfileTotpCard from '@/components/user/profile/ProfileTotpCard.vue'
import ProfilePasskeyCard from '@/components/user/profile/ProfilePasskeyCard.vue'
import { isWeChatWebOAuthEnabled } from '@/api/auth'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import '@/styles/console-data-pages.css'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const user = computed(() => authStore.user)

const contactInfo = ref('')
const balanceLowNotifyEnabled = ref(false)
const systemDefaultThreshold = ref(0)
const linuxdoOAuthEnabled = ref(false)
const dingtalkOAuthEnabled = ref(false)
const wechatOAuthEnabled = ref(false)
const wechatOAuthOpenEnabled = ref<boolean | undefined>(undefined)
const wechatOAuthMPEnabled = ref<boolean | undefined>(undefined)
const oidcOAuthEnabled = ref(false)
const oidcOAuthProviderName = ref('OIDC')
const passkeyEnabled = ref(false)

onMounted(async () => {
  const profileRefresh = authStore.refreshUser().catch((error) => {
    console.error('Failed to refresh profile:', error)
  })

  const settingsLoad = appStore.fetchPublicSettings()
    .then((settings) => {
      if (!settings) {
        return
      }
      contactInfo.value = settings.contact_info || ''
      balanceLowNotifyEnabled.value = settings.balance_low_notify_enabled ?? false
      systemDefaultThreshold.value = settings.balance_low_notify_threshold ?? 0
      linuxdoOAuthEnabled.value = settings.linuxdo_oauth_enabled ?? false
      dingtalkOAuthEnabled.value = settings.dingtalk_oauth_enabled ?? false
      wechatOAuthEnabled.value = isWeChatWebOAuthEnabled(settings)
      wechatOAuthOpenEnabled.value = typeof settings.wechat_oauth_open_enabled === 'boolean'
        ? settings.wechat_oauth_open_enabled
        : undefined
      wechatOAuthMPEnabled.value = typeof settings.wechat_oauth_mp_enabled === 'boolean'
        ? settings.wechat_oauth_mp_enabled
        : undefined
      oidcOAuthEnabled.value = settings.oidc_oauth_enabled ?? false
      oidcOAuthProviderName.value = settings.oidc_oauth_provider_name || 'OIDC'
      passkeyEnabled.value = settings.passkey_enabled === true
    })
    .catch((error) => {
      console.error('Failed to load settings:', error)
    })

  await Promise.all([profileRefresh, settingsLoad])
})
</script>

<style scoped>
.profile-page {
  width: 100%;
  max-width: none;
  margin-inline: auto;
  display: grid;
  gap: 22px;
}

.profile-security-grid {
  display: grid;
  grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr);
  gap: 20px;
  align-items: start;
}

.profile-security-stack { display: grid; min-width: 0; gap: 20px; }

.profile-page :deep(.profile-card:not(.profile-embedded)) {
  min-width: 0;
  border: 1px solid var(--color-border);
  border-radius: 18px;
  color: var(--color-text-primary);
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
  -webkit-backdrop-filter: none;
  backdrop-filter: none;
}

.profile-page :deep(.profile-card-header) {
  padding: 20px 22px 17px;
  border-bottom: 1px solid var(--color-border);
}

.profile-page :deep(.profile-card-header h2),
.profile-page :deep(.profile-card-header h3) {
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 650;
  line-height: 1.5;
}

.profile-page :deep(.profile-card-header p) {
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.65;
}

.profile-page :deep(.profile-card-body) { padding: 20px 22px 22px; }
.profile-page :deep(.profile-card .input) { min-width: 0; }
.profile-page :deep(.profile-card :is(h2, h3, p, label)) { overflow-wrap: anywhere; }
.profile-page :deep(.profile-form-actions) { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 10px; padding-top: 6px; }

.profile-support {
  min-width: 0;
  padding: 17px 20px;
  border: 1px solid var(--color-primary-border);
  border-radius: 16px;
  color: var(--color-text-secondary);
  background: var(--color-primary-soft);
  overflow-wrap: anywhere;
}

.profile-support h3 { color: var(--color-text-primary); font-size: 14px; }
.profile-support-content { display: flex; align-items: center; gap: 14px; }
.profile-support-icon { display: grid; width: 38px; height: 38px; flex-shrink: 0; place-items: center; border-radius: 12px; color: var(--color-primary-hover); background: var(--color-surface); }

@media (max-width: 1023px) {
  .profile-security-grid { grid-template-columns: minmax(0, 1fr); }
}

@media (max-width: 639px) {
  .profile-page { gap: 18px; }
  .profile-security-grid, .profile-security-stack { gap: 18px; }
  .profile-page :deep(.profile-card-header) { padding: 18px 18px 15px; }
  .profile-page :deep(.profile-card-body) { padding: 18px; }
  .profile-support { padding: 16px; }
}

@media (forced-colors: active) {
  .profile-page :deep(.profile-card:not(.profile-embedded)), .profile-support { border-color: CanvasText; box-shadow: none; }
}
</style>
