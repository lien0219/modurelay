<template>
  <section
    class="home-service-responsibility prism-container"
    aria-labelledby="service-responsibility-title"
    data-testid="home-service-responsibility"
  >
    <div class="service-responsibility-panel">
      <header class="service-responsibility-heading">
        <div>
          <span class="prism-eyebrow">{{ copy.eyebrow }}</span>
          <h2 id="service-responsibility-title">{{ copy.title }}</h2>
        </div>
        <p>{{ copy.intro }}</p>
      </header>

      <div class="service-responsibility-grid">
        <article
          v-for="(item, index) in copy.items"
          :key="item.code"
          class="service-responsibility-item"
          data-responsibility-item
        >
          <div class="service-responsibility-meta">
            <span class="service-responsibility-icon" aria-hidden="true">
              <Icon :name="item.icon" size="sm" />
            </span>
            <span class="service-responsibility-index">0{{ index + 1 }} / {{ item.code }}</span>
          </div>
          <h3>{{ item.title }}</h3>
          <p>
            {{ item.description }}
            <strong v-if="item.emphasis">{{ item.emphasis }}</strong>
          </p>
        </article>
      </div>

      <footer class="service-responsibility-footer">
        <p>{{ copy.summaryNote }}</p>
        <button
          type="button"
          class="service-responsibility-details"
          data-testid="home-responsibility-details"
          aria-haspopup="dialog"
          @click="dialogOpen = true"
        >
          <span>{{ copy.detailsAction }}</span>
          <Icon name="arrowRight" size="sm" aria-hidden="true" />
        </button>
      </footer>
    </div>

    <BaseDialog
      :show="dialogOpen"
      :title="copy.title"
      width="wide"
      :z-index="100"
      overlay-class="home-responsibility-dialog-overlay"
      close-on-click-outside
      @close="dialogOpen = false"
    >
      <template #header="{ titleId }">
        <div class="service-responsibility-dialog-heading prism-surface service-responsibility-dialog-theme">
          <div>
            <span class="prism-eyebrow">{{ copy.dialogEyebrow }}</span>
            <h2 :id="titleId">{{ copy.title }}</h2>
            <p>{{ copy.dialogIntro }}</p>
          </div>
          <button
            type="button"
            class="service-responsibility-dialog-close"
            :aria-label="copy.closeDialog"
            @click="dialogOpen = false"
          >
            <Icon name="x" size="md" aria-hidden="true" />
          </button>
        </div>
      </template>

      <div class="service-responsibility-dialog-content prism-surface service-responsibility-dialog-theme">
        <article
          v-for="(item, index) in copy.details"
          :key="item.title"
          class="service-responsibility-detail"
        >
          <span class="service-responsibility-detail-index">0{{ index + 1 }}</span>
          <div>
            <h3>{{ item.title }}</h3>
            <p>{{ item.description }}</p>
          </div>
        </article>
        <p class="service-responsibility-legal-note">{{ copy.dialogNote }}</p>
      </div>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ locale: 'zh' | 'en' }>()
const dialogOpen = ref(false)

const zhCopy = {
  eyebrow: 'SERVICE SCOPE & RESPONSIBILITIES',
  title: '服务范围与使用责任',
  intro: '使用本平台前，请先了解适用的服务范围、使用要求及相关责任。',
  items: [
    {
      code: 'REGION',
      icon: 'globe' as const,
      title: '支持地区',
      description: '本平台仅在受支持的国家和地区提供服务。',
      emphasis: '不向中国大陆及平台列明的受限地区提供服务。'
    },
    {
      code: 'USAGE',
      icon: 'shield' as const,
      title: '合法合规使用',
      description: '使用本平台及相关服务时，须遵守适用法律法规、出口管制要求及相关服务政策。不得将服务用于违法、侵权、欺诈、规避适用限制或其他禁止用途。'
    },
    {
      code: 'DATA',
      icon: 'document' as const,
      title: '内容与数据保护',
      description: '提交内容或数据前，请确认已取得必要权利和授权，并依法处理个人信息及第三方数据。'
    },
    {
      code: 'DUTY',
      icon: 'arrowsUpDown' as const,
      title: '用户与平台责任',
      description: '请妥善保管账户凭证，并对通过账户发起的请求、提交内容及模型输出的使用负责。平台服务的具体范围与条件以适用于您的相关政策为准。'
    }
  ],
  summaryNote: '不同模型的可用地区、功能、速率限制及使用要求可能因服务提供方的政策而异。维护、故障、限流或政策调整可能影响服务可用性。',
  detailsAction: '阅读完整说明',
  dialogEyebrow: 'BEFORE YOU CONNECT',
  dialogIntro: '请在注册、充值或发起请求前，了解适用的服务范围与使用要求。',
  closeDialog: '关闭服务范围与使用责任说明',
  details: [
    {
      title: '服务范围',
      description: '本平台仅在其公布的受支持国家和地区提供服务，不向中国大陆及平台列明的受限地区提供服务。使用特定模型或相关服务时，还须遵守相应服务提供方当时适用的地区限制与使用政策。'
    },
    {
      title: '合法使用与数据授权',
      description: '使用本平台及相关服务时，须遵守适用法律法规、出口管制要求及平台与相关服务提供方适用的政策。提交内容或数据前，请确认已取得必要的权利和授权，并依法处理其中的个人信息及第三方数据。不得将服务用于违法、侵权、欺诈、规避适用限制或其他禁止用途。'
    },
    {
      title: '服务提供方政策与可用性',
      description: '不同模型可能适用各自服务提供方的条款、使用政策及地区限制。支持地区、功能和价格等信息可能调整；服务提供方的维护、故障、限流或政策变化可能导致服务中断或功能受限。请以平台及相关服务提供方公布的现行信息为准。'
    },
    {
      title: '用户和平台责任',
      description: '您应妥善保管账户及 API 凭证，并对通过账户发起的请求、提交内容及模型输出的使用负责。依赖模型输出前，请结合具体用途进行独立核验。平台服务的具体范围与条件，请以适用于您的相关政策为准。'
    }
  ],
  dialogNote: '本说明仅作概述。平台服务及相关模型的使用还须遵守适用法律、平台相关政策及相关服务提供方的适用要求。具体适用范围可能因地区或模型而异。'
}

const enCopy = {
  eyebrow: 'SERVICE SCOPE & RESPONSIBILITIES',
  title: 'Service Scope & Responsibilities',
  intro: 'Before using the platform, review the service availability, applicable usage requirements, and your responsibilities.',
  items: [
    {
      code: 'REGION',
      icon: 'globe' as const,
      title: 'Supported regions',
      description: 'The platform is available only in supported countries and regions. ',
      emphasis: 'It does not provide services in mainland China or any other region it designates as restricted.'
    },
    {
      code: 'USAGE',
      icon: 'shield' as const,
      title: 'Lawful use',
      description: 'You must comply with applicable laws and regulations, export controls, and relevant service policies. You may not use the platform or related services for unlawful, infringing, fraudulent, or otherwise prohibited activities, or to circumvent applicable restrictions.'
    },
    {
      code: 'DATA',
      icon: 'document' as const,
      title: 'Content and data protection',
      description: 'Before submitting content or data, confirm that you hold the rights and permissions required to do so, and handle personal information and third-party data in accordance with applicable law.'
    },
    {
      code: 'DUTY',
      icon: 'arrowsUpDown' as const,
      title: 'User and platform responsibilities',
      description: 'Keep your account credentials secure. You are responsible for requests made through your account, submitted content, and your use of model outputs. Refer to the applicable platform policies for service scope and conditions.'
    }
  ],
  summaryNote: 'Availability, features, rate limits, and usage requirements may vary by model and service provider. Maintenance, outages, rate limiting, or policy changes may affect service availability.',
  detailsAction: 'Read full details',
  dialogEyebrow: 'BEFORE YOU CONNECT',
  dialogIntro: 'Before registering, adding funds, or submitting requests, review the applicable service availability and usage requirements.',
  closeDialog: 'Close service scope and responsibilities',
  details: [
    {
      title: 'Service scope',
      description: 'The platform provides services only in the supported countries and regions it identifies. It does not provide services in mainland China or any other region it designates as restricted. Use of a specific model or related service is also subject to the regional restrictions and usage policies then in effect for the relevant service provider.'
    },
    {
      title: 'Lawful use and data authorization',
      description: 'When using the platform and related services, you must comply with applicable laws and regulations, export controls, and the applicable policies of the platform and relevant service providers. Before submitting content or data, confirm that you hold the rights and permissions required to do so and handle personal information and third-party data in accordance with applicable law. You may not use the services for unlawful, infringing, fraudulent, or otherwise prohibited activities, or to circumvent applicable restrictions.'
    },
    {
      title: 'Service provider policies and availability',
      description: 'The availability of each model is subject to the relevant service provider’s terms, policies, and regional restrictions. Supported regions, features, and pricing may change. A service provider’s maintenance, outages, rate limiting, or policy changes may interrupt service or limit functionality. Refer to current information published by the platform and relevant service providers.'
    },
    {
      title: 'User and platform responsibilities',
      description: 'You are responsible for safeguarding your account and API credentials, requests made through your account, content you submit, and your use of model outputs. Independently assess model outputs before relying on them, taking the intended use into account. Refer to the applicable platform policies for service scope and conditions.'
    }
  ],
  dialogNote: 'This notice is a summary only. Use of the platform and related models remains subject to applicable law, relevant platform policies, and the requirements of each service provider. Availability and requirements may vary by region or model.'
}

const copy = computed(() => props.locale === 'zh' ? zhCopy : enCopy)
</script>

<style scoped>
.home-service-responsibility {
  padding-bottom: 96px;
}
.service-responsibility-panel {
  padding: 38px 36px 28px;
  border: 1px solid var(--prism-border);
  border-radius: 22px;
  background: var(--home-panel);
  box-shadow: var(--home-glass-shadow);
}
.service-responsibility-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 36px;
  margin-bottom: 28px;
}
.service-responsibility-heading h2 {
  margin-top: 12px;
  color: var(--prism-text);
  font-size: 30px;
  font-weight: 650;
  line-height: 1.2;
  text-wrap: balance;
}
.service-responsibility-heading > p {
  max-width: 360px;
  color: var(--prism-body);
  font-size: 14px;
  line-height: 1.8;
}
.service-responsibility-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
}
.service-responsibility-item {
  min-width: 0;
  padding-inline: 24px;
  border-left: 1px solid var(--prism-border);
}
.service-responsibility-item:first-child {
  padding-left: 0;
  border-left: 0;
}
.service-responsibility-item:last-child {
  padding-right: 0;
}
.service-responsibility-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 18px;
}
.service-responsibility-icon {
  display: inline-flex;
  width: 42px;
  height: 42px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--prism-border);
  border-radius: 11px;
  color: var(--home-accent);
  background: color-mix(in srgb, var(--home-accent) 7%, var(--home-panel));
}
.service-responsibility-index {
  color: var(--prism-muted);
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 12px;
  letter-spacing: 0;
  white-space: nowrap;
}
.service-responsibility-item h3 {
  margin-bottom: 10px;
  color: var(--prism-text);
  font-size: 17px;
  font-weight: 650;
  line-height: 1.45;
}
.service-responsibility-item > p {
  color: var(--prism-body);
  font-size: 14px;
  line-height: 1.9;
  overflow-wrap: anywhere;
}
.service-responsibility-item > p strong {
  color: var(--prism-text);
  font-weight: 650;
}
.service-responsibility-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 28px;
  margin-top: 28px;
  padding-top: 22px;
  border-top: 1px solid var(--prism-border);
}
.service-responsibility-footer > p {
  max-width: 950px;
  color: var(--prism-body);
  font-size: 13px;
  line-height: 1.8;
}
.service-responsibility-details {
  display: inline-flex;
  min-height: 44px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 0 16px;
  border: 1px solid var(--prism-border);
  border-radius: 9px;
  color: var(--home-accent);
  font-size: 14px;
  font-weight: 650;
  transition: border-color var(--motion-fast), background-color var(--motion-fast);
}
.service-responsibility-details:hover {
  border-color: color-mix(in srgb, var(--home-accent) 42%, var(--prism-border));
  background: color-mix(in srgb, var(--home-accent) 6%, var(--home-panel));
}
.service-responsibility-details:focus-visible,
:global(.service-responsibility-dialog-close:focus-visible) {
  outline: 2px solid var(--home-accent);
  outline-offset: 3px;
}
:global(.service-responsibility-dialog-theme) {
  --home-accent: var(--prism-primary);
}
:global(.service-responsibility-dialog-heading) {
  display: flex;
  width: 100%;
  align-items: flex-start;
  justify-content: space-between;
  gap: 24px;
  padding: 16px 18px;
}
:global(.service-responsibility-dialog-heading h2) {
  margin-top: 12px;
  color: var(--prism-text);
  font-size: 24px;
  font-weight: 700;
  line-height: 1.3;
  text-wrap: balance;
}
:global(.service-responsibility-dialog-heading p) {
  margin-top: 10px;
  color: var(--prism-body);
  font-size: 14px;
  line-height: 1.75;
}
:global(.service-responsibility-dialog-close) {
  display: inline-flex;
  width: 40px;
  height: 40px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  color: var(--prism-body);
  background: color-mix(in srgb, var(--home-accent) 8%, var(--prism-panel));
}
:global(.service-responsibility-dialog-content) {
  margin: 8px;
  color: var(--prism-body);
}
:global(.service-responsibility-detail) {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr);
  gap: 14px;
  padding: 20px 18px;
  border-bottom: 1px solid var(--prism-border);
}
:global(.service-responsibility-detail-index) {
  padding-top: 2px;
  color: var(--home-accent);
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 14px;
}
:global(.service-responsibility-detail h3) {
  margin-bottom: 7px;
  color: var(--prism-text);
  font-size: 15px;
  font-weight: 700;
  line-height: 1.5;
}
:global(.service-responsibility-detail p),
:global(.service-responsibility-legal-note) {
  color: var(--prism-body);
  font-size: 14px;
  line-height: 1.85;
  overflow-wrap: anywhere;
}
:global(.service-responsibility-legal-note) {
  padding: 16px 18px;
}

@media (max-width: 960px) {
  .service-responsibility-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 24px 0;
  }
  .service-responsibility-item:nth-child(3) {
    padding-left: 0;
    border-left: 0;
  }
}

@media (max-width: 760px) {
  .home-service-responsibility {
    padding-bottom: 64px;
  }
  .service-responsibility-panel {
    padding: 26px 20px 20px;
    border-radius: 17px;
  }
  .service-responsibility-heading {
    align-items: flex-start;
    flex-direction: column;
    gap: 14px;
    margin-bottom: 24px;
  }
  .service-responsibility-heading h2 {
    font-size: 25px;
  }
  .service-responsibility-heading > p {
    max-width: none;
  }
  .service-responsibility-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
  }
  .service-responsibility-item,
  .service-responsibility-item:nth-child(3),
  .service-responsibility-item:first-child {
    padding: 20px 0 0;
    border: 0;
  }
  .service-responsibility-item + .service-responsibility-item {
    margin-top: 22px;
    border-top: 1px solid var(--prism-border);
  }
  .service-responsibility-meta {
    margin-bottom: 12px;
  }
  .service-responsibility-footer {
    align-items: stretch;
    flex-direction: column;
    gap: 16px;
    margin-top: 24px;
    padding-top: 18px;
  }
  .service-responsibility-details {
    align-self: flex-start;
  }
  :global(.service-responsibility-dialog-heading) {
    gap: 12px;
    padding: 14px 12px;
  }
  :global(.service-responsibility-dialog-heading h2) {
    font-size: 21px;
  }
  :global(.service-responsibility-detail) {
    grid-template-columns: 24px minmax(0, 1fr);
    gap: 10px;
    padding: 17px 12px;
  }
  :global(.service-responsibility-legal-note) {
    padding: 14px 12px;
  }
  :global(.service-responsibility-dialog-content) {
    margin: 4px;
  }
}
</style>
