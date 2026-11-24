<template>
  <AppLayout>
    <div class="console-data-page console-admin-page console-admin-official-pricing w-full min-w-0 space-y-5">
      <header class="console-data-heading console-admin-heading flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="console-data-title text-2xl font-bold text-gray-900 dark:text-white">{{ english ? 'Official pricing source monitor' : '官方价格来源监控（只读版）' }}</h1>
          <p class="console-data-description mt-2 text-sm text-gray-500">{{ english ? 'MVP: source checks and historical evidence only. Model prices are NOT automatically verified.' : '上线 MVP：仅检查官方来源与历史证据。未自动核实所有模型单价，不修改平台计费。' }}</p>
        </div>
        <button v-if="featureEnabled" class="btn btn-primary" :disabled="loading" @click="refresh('all')">{{ loading ? (english?'Checking…':'检查中…') : (english?'Check official sources':'检查官方来源') }}</button>
      </header>
      <section class="card p-4 flex flex-wrap items-center justify-between gap-3">
        <div><h2 class="font-semibold">{{ english?'Enable official price monitoring':'启用官方价格监控' }}</h2>
        <p class="mt-1 text-xs text-gray-500">{{ english?'Off by default. Read-only billing monitoring; advanced features remain sealed.':'默认关闭。只读监控，不修改平台计费；高级功能继续封存。' }}</p></div>
        <label class="flex items-center gap-2"><input type="checkbox" role="switch" class="mr-switch-input sr-only" :checked="featureEnabled" :disabled="stateLoading||saving" :aria-label="english ? 'Enable official price monitoring' : '官方价格监控'" @change="toggleState" />
        <span class="mr-toggle-track" aria-hidden="true"><span class="mr-toggle-track__thumb" /></span>
        <span>{{ featureEnabled?(english?'Enabled':'已开启'):(english?'Disabled':'已关闭') }}</span></label>
      </section>
      <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
      <p v-if="notice" role="status" class="text-sm text-amber-600">{{ notice }}</p>
      <div v-if="featureEnabled" class="flex flex-wrap gap-2">
        <button v-for="t in tabs" :key="t.id" class="btn" :class="active===t.id?'btn-primary':'btn-secondary'" @click="active=t.id">{{ t.label }}</button>
      </div>
      <section v-if="featureEnabled" class="card p-4">
        <div class="mb-3 flex flex-wrap gap-2">
          <input v-model="search" class="input min-w-0 flex-1" :placeholder="english?'Search provider':'搜索供应商'"/>
          <Select
            v-model="provider"
            :aria-label="english ? 'Provider' : '供应商'"
            :options="[
              { value: 'all', label: (english?'All providers':'全部厂商') },
              ...sources.map((s) => ({ value: s.provider, label: (s.provider) }))
            ]"
          />
        </div>
        <template v-if="active==='sources'">
          <p class="mb-3 text-sm text-amber-600">{{ english?'A successful fetch proves only that the source was reachable; it is not proof of a correct official model rate.':'获取成功仅表示来源可访问，不代表模型单价或计费规则已核实。' }}</p>
          <div class="overflow-x-auto"><table class="w-full text-left text-sm">
            <thead><tr class="border-b dark:border-dark-700"><th class="p-2">{{ english?'Provider':'供应商' }}</th><th class="p-2">{{ english?'Source':'官方来源' }}</th><th class="p-2">{{ english?'Last check':'上次检查' }}</th><th class="p-2">{{ english?'Status':'状态' }}</th><th class="p-2"></th></tr></thead>
            <tbody><tr v-for="s in filteredSources" :key="s.provider" class="border-b dark:border-dark-700">
              <td class="p-2">{{ s.provider }}</td>
              <td class="p-2"><a :href="s.url" target="_blank" rel="noopener noreferrer" class="underline text-primary-600">{{ english?'Official page':'官方页面' }}</a></td>
              <td class="p-2">{{ last(s.provider)?.checked_at ? new Date(last(s.provider)!.checked_at).toLocaleString(locale) : '—' }}</td>
              <td class="p-2">{{ last(s.provider)?.status==='structured' ? (english?'Structured source':'结构化来源') : (english?'Pending price review':'价格待核验') }}</td>
              <td class="p-2"><button class="btn btn-secondary btn-sm" :disabled="loading" @click="refresh(s.provider)">{{ english?'Check':'检查' }}</button></td>
            </tr></tbody>
          </table></div>
        </template>
        <template v-else-if="active==='history'">
          <p class="mb-3 text-xs text-gray-500">{{ english?'Source SHA-256 changes do not necessarily mean pricing changes.':'来源哈希变化不等于官方价格变化。' }}</p>
          <div class="overflow-x-auto"><table class="w-full text-left text-sm">
            <thead><tr><th class="p-2">ID</th><th class="p-2">{{ english?'Provider':'供应商' }}</th><th class="p-2">{{ english?'Time':'时间' }}</th><th class="p-2">SHA-256</th><th class="p-2">{{ english?'Status':'状态' }}</th></tr></thead>
            <tbody><tr v-for="r in filteredHistory" :key="r.id" class="border-b dark:border-dark-700"><td class="p-2">{{ r.id }}</td><td class="p-2">{{ r.provider }}</td><td class="p-2">{{ new Date(r.checked_at).toLocaleString(locale) }}</td><td class="p-2"><button class="underline font-mono" @click="copy(r.source_sha256)">{{ r.source_sha256.slice(0,12) }}… ⧉</button></td><td class="p-2">{{ r.status }}</td></tr></tbody>
          </table></div>
        </template>
        <template v-else>
          <p class="mb-3 text-sm text-amber-600">{{ english?'Raw Azure Retail Prices meters are region/SKU/unit dependent; do not copy as a model charge without validation.':'Azure 原始计量价格依赖 SKU、区域、单位，不得未经映射直接作为平台模型价格。' }}</p>
          <div class="overflow-x-auto"><table class="w-full text-left text-sm">
            <thead><tr><th class="p-2">SKU</th><th class="p-2">{{ english?'Meter':'计量项' }}</th><th class="p-2">{{ english?'Region':'区域' }}</th><th class="p-2">{{ english?'Unit':'单位' }}</th><th class="p-2">{{ english?'USD price':'USD 价格' }}</th></tr></thead>
            <tbody><tr v-for="r in filteredMeters.slice(0,150)" :key="r.meter_id+r.sku_name+r.region+r.unit" class="border-b dark:border-dark-700"><td class="p-2">{{ r.sku_name }}</td><td class="p-2">{{ r.meter_name }}</td><td class="p-2">{{ r.region }}</td><td class="p-2">{{ r.unit }}</td><td class="p-2"><button class="underline" @click="copy(r.price)">{{ r.price }} ⧉</button></td></tr></tbody>
          </table></div>
          <p class="mt-3 text-xs text-gray-500">{{ english?'Displayed':'当前显示' }} {{ Math.min(filteredMeters.length,150) }} / {{ filteredMeters.length }}</p>
        </template>
      </section>
      <p class="text-xs text-gray-500">{{ english?'Advanced official rate extraction and billing reconciliation are frozen for a later release. No user charges are changed.':'高级官方单价解析、人工录价、模型发现与实际账单对账已封存至后续版本。本页面不会修改用户扣费。' }}</p>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import officialPricingAPI, { type OfficialSnapshot, type OfficialSource } from '@/api/admin/officialPricing'
interface Meter {meter_id:string;sku_name:string;meter_name:string;region:string;unit:string;price:string}
const { locale } = useI18n()
const english = computed(()=>locale.value.toLowerCase().startsWith('en'))
const tabs = computed(()=>[{id:'sources',label:english.value?'Official sources':'官方来源'},{id:'history',label:english.value?'History':'检查历史'},{id:'azure',label:english.value?'Azure meters':'Azure 计量价格'}])
const active=ref('sources'), search=ref(''),provider=ref('all'),loading=ref(false),error=ref(''),notice=ref('')
const featureEnabled=ref(false),stateLoading=ref(true),saving=ref(false)
const sources=ref<OfficialSource[]>([]),snapshots=ref<OfficialSnapshot[]>([]),history=ref<OfficialSnapshot[]>([]),meters=ref<Meter[]>([])
const unwrap=(r:unknown):any=>{const v=r as any;return v?.data?.data??v?.data??{}}
const last=(p:string)=>snapshots.value.find(x=>x.provider===p)
const filteredSources=computed(()=>sources.value.filter(s=>(provider.value==='all'||provider.value===s.provider)&&s.provider.includes(search.value.trim().toLowerCase())))
const filteredHistory=computed(()=>history.value.filter(s=>(provider.value==='all'||provider.value===s.provider)&&s.provider.includes(search.value.trim().toLowerCase())))
const filteredMeters=computed(()=>meters.value.filter(m=>(m.sku_name+' '+m.meter_name+' '+m.region).toLowerCase().includes(search.value.trim().toLowerCase())))
async function copy(s:string){try{await navigator.clipboard.writeText(s);notice.value=english.value?'Copied':'已复制'}catch{error.value=english.value?'Copy failed':'复制失败'}}
async function fetchState(){
 stateLoading.value=true;error.value=''
 try{
  const result=unwrap(await officialPricingAPI.state())
  featureEnabled.value=result.enabled===true
  if(featureEnabled.value)await load()
 }catch(e){error.value=errorText(e)}
 finally{stateLoading.value=false}
}
function errorText(e:unknown):string{
 if(typeof e==='object'&&e!==null&&'message' in e) return String((e as {message:unknown}).message)
 return typeof e==='string'?e:(english.value?'Request failed':'请求失败，请检查后端日志')
}
async function toggleState(event:Event){
 const target=event.target as HTMLInputElement
 const requested=target.checked
 saving.value=true;error.value='';notice.value=''
 try{
  const state=unwrap(await officialPricingAPI.setState(requested))
  featureEnabled.value=state.enabled===true
  notice.value=featureEnabled.value?(english.value?'Monitoring enabled':'监控已开启'):(english.value?'Monitoring disabled':'监控已关闭')
  if(featureEnabled.value)await load()
  else {snapshots.value=[];history.value=[];meters.value=[]}
 }catch(e){error.value=errorText(e)}
 finally{saving.value=false;target.checked=featureEnabled.value}
}
async function load(){
 loading.value=true;error.value=''
 try{
  const [a,b,c]=await Promise.all([officialPricingAPI.list(),officialPricingAPI.history(),officialPricingAPI.azureMeters()])
  const d=unwrap(a);sources.value=d.sources||[];snapshots.value=d.snapshots||[];history.value=unwrap(b).items||[];meters.value=unwrap(c).items||[]
 }catch(e){error.value=errorText(e)}finally{loading.value=false}
}
async function refresh(p:string){
 loading.value=true;notice.value='';error.value=''
 try{const res=unwrap(await officialPricingAPI.refresh(p));notice.value=(res.results||[]).map((x:{provider:string;status:string})=>x.provider+': '+x.status).join(' · ');await load()}
 catch(e){error.value=e instanceof Error?e.message:String(e);loading.value=false}
}
onMounted(()=>{void fetchState()})
</script>
