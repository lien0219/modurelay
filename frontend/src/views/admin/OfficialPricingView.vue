<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-5 p-4 sm:p-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div><h1 class="text-2xl font-bold text-gray-900 dark:text-white">{{ title }}</h1>
          <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ subtitle }}</p></div>
        <button type="button" class="btn btn-primary" :disabled="loading" @click="refreshSource">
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
        </template>
        <template v-else-if="active==='billing'">
          <p class="mb-3 text-sm text-amber-600">{{ english?'These are existing LiteLLM/fallback reference rates, NOT official pricing or actual selling rates. No automatic billing changes are made.':'以下是平台现有 LiteLLM/兜底参考价，不是官方已核验价，也不是用户实际售卖价格。此页面不会修改扣费。' }}</p>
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
          <p class="mb-3 text-sm text-gray-500">{{ english?'Source-check history (not verified model price changes)':'官方来源检查历史；不代表模型价格涨跌记录。' }}</p>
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
import officialPricingAPI, { type OfficialSource,type OfficialSnapshot,type ReferencePrice } from '@/api/admin/officialPricing'
const { locale } = useI18n()
const english=computed(()=>locale.value.toLowerCase().startsWith('en'))
const title=computed(()=>english.value?'Official Pricing & Billing':'官方价格与计费中心')
const subtitle=computed(()=>english.value?'Official source monitoring, platform references and audit history':'官方来源监控、平台参考价格与审计历史（不会自动调整售卖价格）')
const tabs=computed(()=>[{id:'official',label:english.value?'Official sources':'官方价格监控'},{id:'billing',label:english.value?'Billing references':'平台计费参考'},{id:'history',label:english.value?'Check history':'检查历史'}])
const active=ref('official'),query=ref(''),provider=ref('all'),loading=ref(false),error=ref(''),notice=ref('')
const sources=ref<OfficialSource[]>([]),snapshots=ref<OfficialSnapshot[]>([]),history=ref<OfficialSnapshot[]>([]),reference=ref<ReferencePrice[]>([])
const unwrap=(v:unknown):any=>{const value=v as any;return value?.data?.data ?? value?.data ?? {}}
const snapshot=(p:string)=>snapshots.value.find(s=>s.provider===p)
const filteredSources=computed(()=>sources.value.filter(s=>(provider.value==='all'||s.provider===provider.value)&&s.provider.toLowerCase().includes(query.value.toLowerCase())))
const filteredHistory=computed(()=>history.value.filter(s=>(provider.value==='all'||s.provider===provider.value)&&s.provider.includes(query.value.toLowerCase())))
const filteredReference=computed(()=>reference.value.filter(r=>(provider.value==='all'||r.provider===provider.value)&&(r.model+' '+r.provider).toLowerCase().includes(query.value.toLowerCase())))
const stats=computed(()=>[{label:english.value?'Supported sources':'支持来源',value:sources.value.length},{label:english.value?'Checked providers':'已检查厂商',value:snapshots.value.length},{label:english.value?'Unverified reference models':'未核实参考模型',value:reference.value.length}])
const fmt=(v:number)=>Number.isFinite(v)?String(v):'—'
async function copy(v:string){try{await navigator.clipboard.writeText(v);notice.value=english.value?'Copied':'已复制'}catch{notice.value=english.value?'Copy failed':'复制失败'}}
function copyNumber(v:number){void copy(fmt(v))}
async function load(){loading.value=true;error.value='';try{const [a,b]=await Promise.all([officialPricingAPI.list(),officialPricingAPI.history()]);const dashboard=unwrap(a);sources.value=dashboard.sources||[];snapshots.value=dashboard.snapshots||[];reference.value=dashboard.reference_prices||[];history.value=unwrap(b).items||[]}catch(e){error.value=e instanceof Error?e.message:String(e)}finally{loading.value=false}}
async function refreshSource(name='all'){loading.value=true;notice.value='';error.value='';try{const r=await officialPricingAPI.refresh(name);const result=unwrap(r);const rows=result.results||[];notice.value=rows.map((x:{provider:string;status:string})=>x.provider+': '+x.status).join(' · ');await load()}catch(e){error.value=e instanceof Error?e.message:String(e);loading.value=false}}
onMounted(()=>{void load()})
</script>
