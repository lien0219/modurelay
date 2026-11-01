<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-5 p-4 sm:p-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div><h1 class="text-2xl font-bold text-gray-900 dark:text-white">{{ title }}</h1>
          <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ subtitle }}</p></div>
        <button type="button" class="btn btn-primary" :disabled="loading" @click="refreshSource('all')">
          {{ loading ? (english ? 'Checking…' : '核验中…') : (english ? 'Refresh official sources' : '获取官方最新来源') }}
        </button>
      </header>
      <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
      <p v-if="notice" role="status" class="text-sm text-amber-600 dark:text-amber-400">{{ notice }}</p>
      <div class="grid gap-3 sm:grid-cols-3">
        <div v-for="stat in stats" :key="stat.label" class="card p-4">
          <p class="text-xs text-gray-500">{{ stat.label }}</p><p class="mt-1 text-2xl font-semibold">{{ stat.value }}</p>
        </div>
      </div>
      <div class="flex flex-wrap gap-2" role="tablist">
        <button v-for="tab in tabs" :key="tab.id" class="btn" :class="active===tab.id?'btn-primary':'btn-secondary'" :aria-selected="active===tab.id" role="tab" @click="active=tab.id">{{ tab.label }}</button>
      </div>
      <section class="card p-4">
        <div class="mb-4 flex flex-wrap gap-3">
          <input v-model="query" class="input min-w-0 flex-1" :placeholder="english ? 'Search provider / model' : '搜索厂商 / 模型'" aria-label="Search model"/>
          <select v-model="provider" class="input w-48" aria-label="Provider">
            <option value="all">{{ english?'All providers':'全部厂商' }}</option>
            <option v-for="s in sources" :key="s.provider" :value="s.provider">{{ s.provider }}</option>
          </select>
        </div>
        <template v-if="active==='official'">
          <p class="mb-3 text-sm text-amber-600">{{ english ? 'Source retrieval is not a verified price extraction. Do not treat references as official quotes.' : '官方网页抓取仅证明来源可访问，不等于官方单价已解析核实。第三方参考价不得作为官方报价。' }}</p>
          <div class="overflow-x-auto"><table class="w-full text-left text-sm"><thead><tr class="border-b dark:border-dark-600">
            <th class="p-2">{{ english?'Provider':'厂商' }}</th><th class="p-2">{{ english?'Official source':'官方来源' }}</th><th class="p-2">{{ english?'Checked at':'上次检查' }}</th><th class="p-2">{{ english?'Price verification':'价格核验' }}</th><th class="p-2">{{ english?'Action':'操作' }}</th>
          </tr></thead><tbody><tr v-for="s in filteredSources" :key="s.provider" class="border-b dark:border-dark-700">
            <td class="p-2 font-medium">{{ s.provider }}</td><td class="p-2"><a class="text-primary-600 underline" :href="s.url" rel="noopener noreferrer" target="_blank">{{ english?'Open official page':'打开官方定价页' }}</a></td>
            <td class="p-2">{{ snapshot(s.provider)?.checked_at ? new Date(snapshot(s.provider)!.checked_at).toLocaleString() : '—' }}</td>
            <td class="p-2">{{ english?'Review required':'待人工核验具体价格' }}</td>
            <td class="p-2"><button class="btn btn-secondary btn-sm" :disabled="loading" @click="refreshSource(s.provider)">{{ english?'Check':'检查' }}</button></td>
          </tr></tbody></table></div>
          <div class="mt-6 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
            <h2 class="font-semibold">{{ english ? 'Discover new official models (optional key)' : '获取官方最新模型列表（临时 API Key）' }}</h2>
            <p class="my-2 text-xs text-gray-500">{{ english?'Uses canonical official Models APIs. The key is never saved; visible models do not prove price or invocation access.':'调用官方 Models API，Key 不保存；查询结果只代表当前 Key 可见模型，不代表价格或调用权限已验证。' }}</p>
            <div class="flex flex-wrap gap-2">
              <select v-model="discoveryProvider" class="input w-36" aria-label="Official model provider">
                <option value="openai">OpenAI</option><option value="anthropic">Anthropic</option><option value="gemini">Gemini</option>
              </select>
              <input v-model="officialKey" type="password" autocomplete="off" class="input min-w-0 flex-1" :placeholder="english?'Temporary official API Key':'临时官方 API Key'" aria-label="Temporary official API Key"/>
              <button type="button" class="btn btn-secondary" :disabled="discovering||!officialKey" @click="discoverOfficialModels">{{ discovering?(english?'Fetching…':'获取中…'):(english?'Get models':'获取模型') }}</button>
            </div>
            <p v-if="discoveryStatus" class="mt-2 text-sm">{{ discoveryStatus }}</p>
            <div v-if="discoveredModels.length" class="mt-2 max-h-52 overflow-y-auto rounded-lg bg-gray-50 p-3 font-mono text-xs dark:bg-dark-900">
              <div v-for="name in discoveredModels" :key="name" class="flex items-center justify-between gap-2 py-1">
                <span>{{ name }} <span v-if="newModels.includes(name)" class="text-amber-600">{{ english?'(new to local catalogue)':'（本地目录尚无）' }}</span></span>
                <button class="shrink-0 underline" @click="copy(name)">{{ english?'Copy':'复制' }}</button>
              </div>
            </div>
          </div>
          <section class="mt-5 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
            <h2 class="font-semibold">{{ english?'xAI official model price API':'xAI 官方模型价格 API 同步' }}</h2>
            <p class="my-2 text-xs text-amber-600">{{ english?'Account-visible models on global standard endpoint only. Regional/priority/batch pricing needs separate verification; key is not stored.':'仅获取该 Key 可见的全球标准档位模型价格；区域、优先级和 Batch 需单独核验，Key 不保存。' }}</p>
            <div class="flex flex-wrap gap-2">
              <input v-model="xaiKey" type="password" autocomplete="off" class="input min-w-0 flex-1" :placeholder="english?'Temporary xAI API Key':'临时 xAI API Key'" aria-label="Temporary xAI API Key"/>
              <button class="btn btn-secondary" :disabled="xaiSyncing||!xaiKey" @click="syncXAI">{{ xaiSyncing?(english?'Syncing…':'同步中…'):(english?'Sync official xAI rates':'同步 xAI 官方价格') }}</button>
            </div>
            <p v-if="xaiStatus" class="mt-2 text-xs" role="status">{{ xaiStatus }}</p>
          </section>
          <section class="mt-5 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
            <h2 class="font-semibold">{{ english?'Review official price evidence (manual)':'官方价格证据人工核验录入' }}</h2>
            <p class="my-2 text-xs text-amber-600">{{ english?'Manual entries are not provider-certified prices and never update billing. Verify the official source and model tier before saving.':'人工录入不代表厂商认证，绝不会自动修改平台扣费。保存前须核对官方页面、模型与计费档位。' }}</p>
            <div class="grid gap-2 sm:grid-cols-3">
              <select v-model="review.provider" class="input" aria-label="Quote provider"><option v-for="s in sources" :key="s.provider" :value="s.provider">{{ s.provider }}</option></select>
              <input v-model="review.model" class="input" placeholder="model-id" aria-label="Exact model ID"/>
              <select v-model="review.metric" class="input" aria-label="Price metric">
                <option v-for="v in ['input','output','cache_read','cache_write','cache_write_1h','image','video','request','web_search','audio_input','audio_output','audio_minute','cache_storage']" :key="v">{{ v }}</option>
              </select>
              <select v-model="review.unit" class="input" aria-label="Pricing unit"><option value="1m_tokens">1m_tokens</option><option value="image">image</option><option value="second">second</option><option value="request">request</option><option value="minute">minute</option><option value="1m_token_hour">1m_token_hour</option></select>
              <select v-model="review.currency" class="input" aria-label="Currency"><option>USD</option><option>CNY</option></select>
              <input v-model="review.amount_decimal" class="input" placeholder="0.000001" aria-label="Exact decimal price"/>
              <input v-model="review.region" class="input" placeholder="Region (optional)" aria-label="Region"/>
              <select v-model="review.service_tier" class="input" aria-label="Tier"><option v-for="v in ['standard','batch','flex','fast','priority','reserved']" :key="v">{{ v }}</option></select>
              <input v-model="review.review_note" class="input" :placeholder="english?'Review note':'核验说明'" aria-label="Review note" maxlength="500"/>
            </div>
            <p class="mt-2 text-xs text-gray-500">{{ english?'Source snapshot':'来源快照' }}: {{ selectedSnapshot?.id||'—' }} · {{ review.effective_at }}</p>
            <button class="btn btn-secondary mt-3" :disabled="reviewBusy||!selectedSnapshot||!review.model||!review.amount_decimal" @click="submitReview">{{ english?'Save reviewed evidence':'保存人工核验记录' }}</button>
            <div class="mt-4 max-h-60 overflow-auto"><table class="w-full text-left text-xs">
              <thead><tr><th class="p-2">{{ english?'Provider / Model':'供应商 / 模型' }}</th><th class="p-2">{{ english?'Metric / Tier':'指标 / 档位' }}</th><th class="p-2">{{ english?'Exact price':'精确价格' }}</th><th class="p-2">{{ english?'Attestation':'核验状态' }}</th></tr></thead>
              <tbody><tr v-for="q in reviewedQuotes.slice(0,100)" :key="q.id" class="border-b dark:border-dark-700"><td class="p-2">{{ q.provider }} / {{ q.model }}</td><td class="p-2">{{ q.metric }} / {{ q.service_tier }} / {{ q.unit }}</td><td class="p-2"><button class="underline" @click="copy(q.amount_decimal)">{{ q.amount_decimal }} ⧉</button></td><td class="p-2">{{ q.attestation }}</td></tr></tbody>
            </table></div>
          </section>
          <div v-if="provider==='azure'||provider==='all'" class="mt-6">
            <h2 class="mb-2 font-semibold">{{ english ? 'Azure official retail meters (USD)' : 'Azure 官方零售计量价格（USD）' }}</h2>
            <p class="mb-3 text-xs text-gray-500">{{ english ? 'Rates are for exact Azure meters, units and regions; do not copy into model token billing without checking mapping.' : '价格对应具体 Azure SKU、单位与区域，未经计费映射核实不可直接写入模型 Token 单价。' }}</p>
            <div class="overflow-x-auto">
              <table class="w-full text-left text-xs"><thead><tr class="border-b dark:border-dark-600"><th class="p-2">SKU</th><th class="p-2">{{ english?'Meter':'计量名称' }}</th><th class="p-2">{{ english?'Region':'区域' }}</th><th class="p-2">{{ english?'Unit':'单位' }}</th><th class="p-2">{{ english?'Price':'价格' }}</th></tr></thead>
              <tbody><tr v-for="m in filteredMeters.slice(0,150)" :key="m.meter_id+m.sku_name+m.region+m.unit" class="border-b dark:border-dark-700"><td class="p-2">{{ m.sku_name }}</td><td class="p-2">{{ m.meter_name }}</td><td class="p-2">{{ m.region }}</td><td class="p-2">{{ m.unit }}</td><td class="p-2"><button class="underline" @click="copy(m.price)">{{ m.price }} ⧉</button></td></tr></tbody></table>
            </div>
            <p v-if="filteredMeters.length>150" class="mt-2 text-xs text-gray-500">{{ english?'Showing 150 of':'显示前 150 条，共' }} {{ filteredMeters.length }}</p>
          </div>
        </template>
        <template v-else-if="active==='billing'">
          <p class="mb-3 text-sm text-amber-600">{{ english?'Actual channel configuration is shown separately from LiteLLM references. Neither is a verified official quote or final user charge.':'此处分别展示渠道已配置计费值与 LiteLLM 参考价；两者都不是已验证官方报价，且渠道基础价不等于最终用户扣费。' }}</p>
          <h2 class="mb-2 font-semibold">{{ english?'Configured channel rates (raw units)':'渠道实际配置的基础计费价格（原始单位）' }}</h2>
          <div class="mb-6 overflow-x-auto">
            <table class="w-full text-left text-xs sm:text-sm"><thead><tr class="border-b dark:border-dark-600"><th class="p-2">{{ english?'Channel':'渠道' }}</th><th class="p-2">{{ english?'Model':'模型' }}</th><th class="p-2">{{ english?'Mode':'模式' }}</th><th class="p-2">{{ english?'Input / token':'输入 / Token' }}</th><th class="p-2">{{ english?'Output / token':'输出 / Token' }}</th><th class="p-2">{{ english?'Cache read / token':'缓存读 / Token' }}</th></tr></thead>
            <tbody><tr v-for="r in filteredChannelRates.slice(0,250)" :key="r.channel_id+r.platform+r.model" class="border-b dark:border-dark-700">
              <td class="p-2">{{ r.channel_name }}</td><td class="p-2 font-mono">{{ r.model }}</td><td class="p-2">{{ r.billing_mode }}</td>
              <td class="p-2"><button class="underline" :disabled="r.input_price_per_token===null" @click="copyNumber(r.input_price_per_token!)">{{ r.input_price_per_token===null?'—':fmt(r.input_price_per_token) }} ⧉</button></td>
              <td class="p-2"><button class="underline" :disabled="r.output_price_per_token===null" @click="copyNumber(r.output_price_per_token!)">{{ r.output_price_per_token===null?'—':fmt(r.output_price_per_token) }} ⧉</button></td>
              <td class="p-2"><button class="underline" :disabled="r.cache_read_price_per_token===null" @click="copyNumber(r.cache_read_price_per_token!)">{{ r.cache_read_price_per_token===null?'—':fmt(r.cache_read_price_per_token) }} ⧉</button></td>
            </tr></tbody></table>
          </div>
          <h2 class="mb-2 font-semibold">{{ english?'Advisory reconciliation against manually reviewed evidence':'与人工核验价格证据的建议性对账' }}</h2>
          <p class="mb-2 text-xs text-amber-600">{{ english?'Only exact USD global standard token rates without tiered rules are compared. This is NOT the final customer bill.':'仅比较模型完全匹配、USD、全球标准档位、无阶梯规则的 Token 单价；不代表用户最终扣费。' }}</p>
          <div class="mb-6 max-h-72 overflow-auto"><table class="w-full text-left text-xs">
          <thead><tr><th class="p-2">{{ english?'Channel / Model':'渠道 / 模型' }}</th><th class="p-2">{{ english?'Metric':'指标' }}</th><th class="p-2">{{ english?'Configured USD/MTok':'配置 USD/百万' }}</th><th class="p-2">{{ english?'Reviewed USD/MTok':'核验 USD/百万' }}</th><th class="p-2">{{ english?'Difference':'差异' }}</th></tr></thead>
          <tbody><tr v-for="r in filteredReviewedReconciliation.slice(0,150)" :key="r.channel_id+r.model+r.metric+r.quote_id" class="border-b dark:border-dark-700"><td class="p-2">{{ r.channel_name }} / {{ r.model }}</td><td class="p-2">{{ r.metric }}</td>
          <td class="p-2"><button class="underline" @click="copy(r.configured_usd_per_mtok)">{{ r.configured_usd_per_mtok }} ⧉</button></td>
          <td class="p-2"><button class="underline" @click="copy(r.reviewed_usd_per_mtok)">{{ r.reviewed_usd_per_mtok }} ⧉</button></td>
          <td class="p-2"><button class="underline" @click="copy(r.delta_usd_per_mtok)">{{ r.delta_usd_per_mtok }} ⧉</button></td></tr></tbody></table></div>
          <h2 class="mb-2 font-semibold">{{ english?'Differences from unverified reference prices':'渠道与未核验参考目录的差异' }}</h2>
          <p class="mb-2 text-xs text-amber-600">{{ english?'These differences do NOT mean incorrect official billing; verify the source, model alias, group multiplier, region and tier.':'这里的差异不是官方计费错误结论；需要核实来源、模型映射、分组倍率、区域和计费档位。' }}</p>
          <div class="mb-6 max-h-72 overflow-auto"><table class="w-full text-left text-xs">
            <thead><tr class="border-b dark:border-dark-700"><th class="p-2">{{ english?'Channel / Model':'渠道 / 模型' }}</th><th class="p-2">{{ english?'Metric':'指标' }}</th><th class="p-2">{{ english?'Configured / token':'配置价 / Token' }}</th><th class="p-2">{{ english?'Reference / token':'参考价 / Token' }}</th><th class="p-2">{{ english?'Difference / token':'差值 / Token' }}</th><th class="p-2">{{ english?'Result':'比较结果' }}</th></tr></thead>
            <tbody><tr v-for="r in filteredDifferences.slice(0,250)" :key="r.channel_id+r.model+r.metric" class="border-b dark:border-dark-700">
              <td class="p-2">{{ r.channel_name }} / {{ r.model }}</td><td class="p-2">{{ r.metric }}</td>
              <td class="p-2"><button class="underline" @click="copy(r.channel_per_token)">{{ r.channel_per_token }} ⧉</button></td>
              <td class="p-2"><button class="underline" @click="copy(r.reference_per_token)">{{ r.reference_per_token }} ⧉</button></td>
              <td class="p-2"><button class="underline" @click="copy(r.difference_per_token)">{{ r.difference_per_token }} ⧉</button></td>
              <td class="p-2">{{ r.classification }}</td>
            </tr></tbody>
          </table></div>
          <h2 class="mb-2 font-semibold">{{ english?'Unverified reference catalogue (USD / MTok)':'未核验参考目录（USD / 百万 Token）' }}</h2>
          <div class="overflow-x-auto"><table class="w-full text-left text-xs sm:text-sm"><thead><tr class="border-b dark:border-dark-600">
            <th class="p-2">{{ english?'Provider':'厂商' }}</th><th class="p-2">{{ english?'Model':'模型' }}</th><th class="p-2">{{ english?'Input / MTok':'输入 / 百万' }}</th><th class="p-2">{{ english?'Output / MTok':'输出 / 百万' }}</th><th class="p-2">{{ english?'Cache read / MTok':'缓存读 / 百万' }}</th><th class="p-2">{{ english?'Status':'状态' }}</th>
          </tr></thead><tbody><tr v-for="row in filteredReference.slice(0,300)" :key="row.provider+row.model" class="border-b dark:border-dark-700">
            <td class="p-2">{{ row.provider }}</td><td class="p-2 font-mono">{{ row.model }}</td>
            <td class="p-2"><button class="underline decoration-dotted" @click="copyNumber(row.input_per_mtok)">{{ fmt(row.input_per_mtok) }} ⧉</button></td>
            <td class="p-2"><button class="underline decoration-dotted" @click="copyNumber(row.output_per_mtok)">{{ fmt(row.output_per_mtok) }} ⧉</button></td>
            <td class="p-2"><button class="underline decoration-dotted" @click="copyNumber(row.cache_read_per_mtok)">{{ fmt(row.cache_read_per_mtok) }} ⧉</button></td>
            <td class="p-2">{{ english?'Reference only':'仅参考' }}</td>
          </tr></tbody></table></div>
          <p v-if="filteredReference.length>300" class="pt-3 text-xs text-gray-500">{{ english?'Showing first 300 matching records. Narrow the filter.':'显示前 300 条，请缩小筛选范围。' }}</p>
          <router-link class="mt-4 inline-block text-primary-600 underline" to="/admin/channels/pricing">{{ english?'Manage channel pricing':'前往渠道价格配置' }}</router-link>
        </template>
        <template v-else>
          <p class="mb-3 text-sm text-gray-500">{{ english?'Source-check history and independently verified Azure meter changes':'官方来源检查历史，以及 Azure 已获取计量价格变更。' }}</p>
          <div v-if="reviewedChanges.length" class="mb-5 overflow-x-auto">
            <h2 class="mb-2 font-semibold">{{ english?'Manually reviewed price changes':'人工核验价格涨跌记录' }}</h2>
            <table class="w-full text-left text-xs"><thead><tr><th class="p-2">{{ english?'Model':'模型' }}</th><th class="p-2">{{ english?'Metric':'指标' }}</th><th class="p-2">{{ english?'Before':'调整前' }}</th><th class="p-2">{{ english?'After':'调整后' }}</th><th class="p-2">{{ english?'Kind':'类型' }}</th></tr></thead>
              <tbody><tr v-for="r in reviewedChanges.slice(0,150)" :key="r.key" class="border-b dark:border-dark-700"><td class="p-2">{{ r.provider }} / {{ r.model }}</td><td class="p-2">{{ r.metric }}</td><td class="p-2"><button class="underline" @click="copy(r.before)">{{ r.before }} ⧉</button></td><td class="p-2"><button class="underline" @click="copy(r.after)">{{ r.after }} ⧉</button></td><td class="p-2">{{ r.kind }}</td></tr></tbody>
            </table>
          </div>
          <div v-if="sourceChanges.length" class="mb-5 overflow-x-auto">
            <h2 class="mb-2 font-semibold">{{ english?'Official source document changes (not price changes)':'官方来源内容变化（不等于价格变化）' }}</h2>
            <table class="w-full text-left text-sm"><thead><tr class="border-b dark:border-dark-700"><th class="p-2">{{ english?'Provider':'厂商' }}</th><th class="p-2">{{ english?'Comparable':'可比较' }}</th><th class="p-2">{{ english?'Document changed':'内容变更' }}</th></tr></thead>
            <tbody><tr v-for="r in sourceChanges" :key="r.provider" class="border-b dark:border-dark-700">
              <td class="p-2">{{ r.provider }}</td><td class="p-2">{{ r.comparable?(english?'Yes':'是'):(english?'No':'否') }}</td>
              <td class="p-2">{{ !r.comparable?'—':r.content_changed?(english?'Changed – verify prices':'已变化，需复核价格'):(english?'Unchanged':'未变化') }}</td>
            </tr></tbody></table>
          </div>
          <div v-if="azureChanges.length" class="mb-5 overflow-x-auto"><h2 class="mb-2 font-semibold">{{ english?'Azure meter changes':'Azure 计量价格变更' }}</h2><table class="w-full text-left text-sm"><thead><tr><th class="p-2">SKU / Region</th><th class="p-2">{{ english?'Before':'调整前' }}</th><th class="p-2">{{ english?'After':'调整后' }}</th><th class="p-2">{{ english?'Type':'变更类型' }}</th></tr></thead><tbody><tr v-for="r in azureChanges.slice(0,150)" :key="r.key" class="border-b dark:border-dark-700"><td class="p-2">{{ r.meter.sku_name }} / {{ r.meter.region }} / {{ r.meter.unit }}</td><td class="p-2"><button @click="copy(r.previous_price||'')" class="underline">{{ r.previous_price||'—' }} ⧉</button></td><td class="p-2"><button @click="copy(r.latest_price||'')" class="underline">{{ r.latest_price||'—' }} ⧉</button></td><td class="p-2">{{ r.kind }}</td></tr></tbody></table></div>
          <div class="overflow-x-auto"><table class="w-full text-left text-sm"><thead><tr class="border-b dark:border-dark-600"><th class="p-2">ID</th><th class="p-2">{{ english?'Provider':'厂商' }}</th><th class="p-2">{{ english?'Date':'日期' }}</th><th class="p-2">SHA-256</th><th class="p-2">{{ english?'Status':'状态' }}</th></tr></thead>
          <tbody><tr v-for="r in filteredHistory" :key="r.id" class="border-b dark:border-dark-700"><td class="p-2">{{ r.id }}</td><td class="p-2">{{ r.provider }}</td><td class="p-2">{{ new Date(r.checked_at).toLocaleString() }}</td><td class="p-2"><button class="font-mono text-xs underline" @click="copy(r.source_sha256)">{{ r.source_sha256.slice(0,12) }}… ⧉</button></td><td class="p-2">{{ r.status }}</td></tr></tbody></table></div>
        </template>
      </section>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import officialPricingAPI, { type OfficialSource,type OfficialSnapshot,type ReferencePrice,type ConfiguredChannelRate,type ReferenceDifference,type ReviewedQuote,type ReviewedQuoteChange,type ReviewedQuoteInput } from '@/api/admin/officialPricing'
const { locale } = useI18n()
const english=computed(()=>locale.value.toLowerCase().startsWith('en'))
const title=computed(()=>english.value?'Official Pricing & Billing':'官方价格与计费中心')
const subtitle=computed(()=>english.value?'Official source monitoring, platform references and audit history':'官方来源监控、平台参考价格与审计历史（不会自动调整售卖价格）')
const tabs=computed(()=>[{id:'official',label:english.value?'Official sources':'官方价格监控'},{id:'billing',label:english.value?'Billing references':'平台计费参考'},{id:'history',label:english.value?'Check history':'检查历史'}])
const active=ref('official'),query=ref(''),provider=ref('all'),loading=ref(false),error=ref(''),notice=ref('')
const discoveryProvider=ref('openai'),officialKey=ref(''),discovering=ref(false),discoveryStatus=ref(''),discoveredModels=ref<string[]>([]),newModels=ref<string[]>([])
interface ReviewedMatch {channel_id:number;channel_name:string;model:string;metric:string;quote_id:number;configured_usd_per_mtok:string;reviewed_usd_per_mtok:string;delta_usd_per_mtok:string}
interface SourceChange {provider:string;comparable:boolean;content_changed:boolean;current_hash:string;previous_hash?:string;current_status:string}
interface AzureMeter {meter_id:string;meter_name:string;sku_name:string;region:string;unit:string;price:string}
interface AzureChange {key:string;meter:AzureMeter;previous_price?:string;latest_price?:string;kind:string}
const sources=ref<OfficialSource[]>([]),snapshots=ref<OfficialSnapshot[]>([]),history=ref<OfficialSnapshot[]>([]),reference=ref<ReferencePrice[]>([]),channelRates=ref<ConfiguredChannelRate[]>([]),differences=ref<ReferenceDifference[]>([]),azureMeters=ref<AzureMeter[]>([]),azureChanges=ref<AzureChange[]>([]),sourceChanges=ref<SourceChange[]>([])
const unwrap=(v:unknown):any=>{const value=v as any;return value?.data?.data ?? value?.data ?? {}}
const xaiKey=ref(''),xaiSyncing=ref(false),xaiStatus=ref('')
async function syncXAI(){
 if(!xaiKey.value)return
 xaiSyncing.value=true;xaiStatus.value=''
 try{
  const result=unwrap(await officialPricingAPI.syncXAI(xaiKey.value))
  xaiStatus.value=(english.value?'Price rows saved: ':'已保存官方 API 价格行：')+result.price_rows
  await load()
 }catch(e){xaiStatus.value=e instanceof Error?e.message:String(e)}finally{xaiKey.value='';xaiSyncing.value=false}
}
const reviewedQuotes=ref<ReviewedQuote[]>([]),reviewedChanges=ref<ReviewedQuoteChange[]>([]),reviewedMatches=ref<ReviewedMatch[]>([]),reviewBusy=ref(false)
const review=ref<ReviewedQuoteInput>({provider:'openai',model:'',metric:'input',unit:'1m_tokens',currency:'USD',amount_decimal:'',region:'',service_tier:'standard',context_min:0,context_max:0,effective_at:new Date().toISOString(),source_snapshot_id:0,review_note:''})
const selectedSnapshot=computed(()=>snapshots.value.find(s=>s.provider===review.value.provider))
async function submitReview(){
 if(!selectedSnapshot.value){notice.value=english.value?'Check an official source first':'请先检查官方来源';return}
 reviewBusy.value=true;error.value=''
 try{
  review.value.source_snapshot_id=selectedSnapshot.value.id
  await officialPricingAPI.reviewQuote({...review.value})
  review.value.amount_decimal='';review.value.model=''
  notice.value=english.value?'Reviewed record saved. Runtime pricing was not modified.':'已保存人工核验价格记录，平台计费未修改'
  await load()
 }catch(e){error.value=e instanceof Error?e.message:String(e)}finally{reviewBusy.value=false}
}
const snapshot=(p:string)=>snapshots.value.find(s=>s.provider===p)
const filteredSources=computed(()=>sources.value.filter(s=>(provider.value==='all'||s.provider===provider.value)&&s.provider.toLowerCase().includes(query.value.toLowerCase())))
const filteredHistory=computed(()=>history.value.filter(s=>(provider.value==='all'||s.provider===provider.value)&&s.provider.includes(query.value.toLowerCase())))
const filteredReviewedReconciliation=computed(()=>reviewedMatches.value.filter(r=>(r.channel_name+" "+r.model+" "+r.metric).toLowerCase().includes(query.value.toLowerCase())))
const filteredDifferences=computed(()=>differences.value.filter(r=>(provider.value==='all'||r.platform===provider.value)&&(r.channel_name+' '+r.model+' '+r.metric).toLowerCase().includes(query.value.toLowerCase())))
const filteredChannelRates=computed(()=>channelRates.value.filter(r=>(provider.value==='all'||r.platform===provider.value)&&(r.channel_name+' '+r.platform+' '+r.model).toLowerCase().includes(query.value.toLowerCase())))
const filteredMeters=computed(()=>azureMeters.value.filter(m=>(m.sku_name+' '+m.meter_name+' '+m.region).toLowerCase().includes(query.value.toLowerCase())))
const filteredReference=computed(()=>reference.value.filter(r=>(provider.value==='all'||r.provider===provider.value)&&(r.model+' '+r.provider).toLowerCase().includes(query.value.toLowerCase())))
const stats=computed(()=>[{label:english.value?'Supported sources':'支持来源',value:sources.value.length},{label:english.value?'Checked providers':'已检查厂商',value:snapshots.value.length},{label:english.value?'Unverified reference models':'未核实参考模型',value:reference.value.length}])
const fmt=(v:number)=>Number.isFinite(v)?String(v):'—'
async function copy(v:string){try{await navigator.clipboard.writeText(v);notice.value=english.value?'Copied':'已复制'}catch{notice.value=english.value?'Copy failed':'复制失败'}}
function copyNumber(v:number){void copy(fmt(v))}
async function load(){loading.value=true;error.value='';try{const [a,b,m,d,s,q,qc,rc]=await Promise.all([officialPricingAPI.list(),officialPricingAPI.history(),officialPricingAPI.azureMeters(),officialPricingAPI.azureChanges(),officialPricingAPI.sourceChanges(),officialPricingAPI.quotes(),officialPricingAPI.quoteChanges(),officialPricingAPI.reviewedReconciliation()]);const dashboard=unwrap(a);sources.value=dashboard.sources||[];snapshots.value=dashboard.snapshots||[];reference.value=dashboard.reference_prices||[];channelRates.value=dashboard.channel_prices||[];differences.value=dashboard.reference_differences||[];history.value=unwrap(b).items||[];azureMeters.value=unwrap(m).items||[];azureChanges.value=unwrap(d).items||[];sourceChanges.value=unwrap(s).items||[];reviewedQuotes.value=unwrap(q).items||[];reviewedChanges.value=unwrap(qc).items||[];reviewedMatches.value=unwrap(rc).items||[]}catch(e){error.value=e instanceof Error?e.message:String(e)}finally{loading.value=false}}
async function refreshSource(name='all'){loading.value=true;notice.value='';error.value='';try{const r=await officialPricingAPI.refresh(name);const result=unwrap(r);const rows=result.results||[];notice.value=rows.map((x:{provider:string;status:string})=>x.provider+': '+x.status).join(' · ');await load()}catch(e){error.value=e instanceof Error?e.message:String(e);loading.value=false}}
async function discoverOfficialModels(){
 if(!officialKey.value)return
 discovering.value=true;discoveryStatus.value='';discoveredModels.value=[];newModels.value=[]
 try {
  const data=unwrap(await officialPricingAPI.discoverModels(discoveryProvider.value,officialKey.value))
  discoveredModels.value=data.models||[];newModels.value=data.new_to_local_catalog||[]
  discoveryStatus.value=(english.value?'Discovery status: ':'发现状态：')+data.status+' · '+discoveredModels.value.length+(english.value?' models':' 个模型')
 }catch(e){discoveryStatus.value=e instanceof Error?e.message:String(e)}finally{
  officialKey.value='';discovering.value=false
 }
}
onMounted(()=>{void load()})
</script>
