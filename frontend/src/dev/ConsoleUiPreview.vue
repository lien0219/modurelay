<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import Input from '@/components/common/Input.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Select from '@/components/common/Select.vue'
import Checkbox from '@/components/common/Checkbox.vue'
import Toggle from '@/components/common/Toggle.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import SubmitButton from '@/components/common/SubmitButton.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import Toast from '@/components/common/Toast.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useThemeMode } from '@/composables/useThemeMode'
import { toggleThemeWithTransition } from '@/utils/themeTransition'

const appStore = useAppStore()
const isDark = useThemeMode()
const activeTab = ref('all')
const search = ref('')
const name = ref('开发环境示例')
const password = ref('preview-password')
const invalidValue = ref('')
const selected = ref<string | number | boolean | null>('balanced')
const dialogSelected = ref<string | number | boolean | null>('balanced')
const checked = ref(true)
const enabled = ref(true)
const radioValue = ref('balanced')
const showDialog = ref(false)
const showConfirm = ref(false)
const longContent = ref(false)
const submitStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle')
const timers = new Set<ReturnType<typeof setTimeout>>()

const today = new Date()
const formatDate = (value: Date) => `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, '0')}-${String(value.getDate()).padStart(2, '0')}`
const startDate = ref(formatDate(new Date(today.getFullYear(), today.getMonth(), today.getDate() - 6)))
const endDate = ref(formatDate(today))

const options = [
  { label: '均衡模式 · Balanced', value: 'balanced' },
  { label: '低延迟模式 · Low latency', value: 'latency' },
  { label: '长名称示例 · Production workspace with a longer descriptive label', value: 'long' },
  { label: '暂不可用的选项', value: 'disabled', disabled: true, disabledLabel: '不可用', disabledReason: '用于查看禁用选项的说明与显示效果' },
  ...Array.from({ length: 12 }, (_, index) => ({ label: `示例工作区 ${String(index + 1).padStart(2, '0')}`, value: `workspace-${index + 1}` })),
]

const rows = [
  { id: 'req-preview-001', model: 'example-model-a', name: '交互式组件示例', status: '运行中', type: 'active', requests: '1,248', cost: '$0.1284' },
  { id: 'req-preview-002', model: 'example-model-b-long-context-preview', name: 'Long English workspace name for overflow inspection', status: '已完成', type: 'complete', requests: '832', cost: '$0.0832' },
  { id: 'req-preview-003', model: 'example-model-c', name: '暂停状态示例', status: '已暂停', type: 'paused', requests: '0', cost: '$0.0000' },
]

const filteredRows = computed(() => rows.filter((row) => {
  const matchesTab = activeTab.value === 'all' || row.type === activeTab.value
  const matchesSearch = `${row.id} ${row.model} ${row.name}`.toLowerCase().includes(search.value.toLowerCase())
  return matchesTab && matchesSearch
}))

function defer(action: () => void, delay: number) {
  const timer = setTimeout(() => {
    timers.delete(timer)
    action()
  }, delay)
  timers.add(timer)
}

function simulateSave() {
  if (submitStatus.value === 'loading' || submitStatus.value === 'success') return
  submitStatus.value = 'loading'
  defer(() => {
    submitStatus.value = 'success'
    appStore.showSuccess('本地示例已保存，没有发送网络请求')
    defer(() => { submitStatus.value = 'idle' }, 1400)
  }, 900)
}

function confirmExample() {
  showConfirm.value = false
  appStore.showInfo('已完成确认示例，未修改任何业务数据')
}

function showNotification(tone: 'success' | 'warning' | 'error' | 'info') {
  const messages = {
    success: '操作成功 · 这是一条本地状态示例',
    warning: '请检查当前设置 · 这是一条提示示例',
    error: '操作未完成 · 这是一条错误状态示例',
    info: '组件预览使用本地示例数据',
  }
  appStore.showToast(tone, messages[tone], 5000)
}

onBeforeUnmount(() => {
  for (const timer of timers) clearTimeout(timer)
  appStore.clearAllToasts()
})
</script>

<template>
  <div class="console-preview">
    <header class="preview-header glass-panel">
      <a href="#preview-main" class="preview-brand" aria-label="跳至组件预览内容">
        <span class="preview-brand-mark" aria-hidden="true"><Icon name="grid" size="lg" /></span>
        <span><strong>ModuRelay</strong><small>控制台组件预览 · 开发环境</small></span>
      </a>
      <button class="btn btn-secondary" type="button" @click="toggleThemeWithTransition(isDark)">
        <Icon :name="isDark ? 'sun' : 'moon'" size="sm" />
        {{ isDark ? '浅色模式' : '深色模式' }}
      </button>
    </header>

    <main id="preview-main" class="preview-main">
      <div class="preview-intro">
        <div>
          <p class="preview-eyebrow">FOREST / MINT</p>
          <h1>统一材质，从每一次操作开始</h1>
          <p>用于验收深浅主题、玻璃材质与组件状态。全部使用本地示例数据，不连接账户或业务接口。</p>
        </div>
        <span class="preview-dev-label">仅开发环境可用</span>
      </div>

      <section class="preview-section" aria-labelledby="buttons-heading">
        <div class="preview-section-heading"><span class="preview-index">01</span><div><h2 id="buttons-heading">按钮与操作反馈</h2><p>默认、加载、完成、错误与禁用状态</p></div></div>
        <div class="preview-surface">
          <div class="preview-actions">
            <button type="button" class="btn btn-primary" @click="showDialog = true">主要操作<Icon name="arrowRight" size="sm" /></button>
            <button type="button" class="btn btn-secondary" @click="showNotification('info')">次要操作</button>
            <button type="button" class="btn btn-ghost" @click="showNotification('info')">文字操作</button>
            <button type="button" class="btn btn-danger" @click="showConfirm = true">危险操作</button>
            <button type="button" class="btn btn-primary" disabled>禁用状态</button>
          </div>
          <div class="preview-divider" />
          <div class="preview-actions">
            <SubmitButton type="button" label="模拟保存" :status="submitStatus" @click="simulateSave" />
            <SubmitButton type="button" label="加载状态" status="loading" />
            <SubmitButton type="button" label="完成状态" status="success" success-label="保存成功" />
            <SubmitButton type="button" label="错误状态" status="error" error-label="重试操作" @click="showNotification('error')" />
          </div>
        </div>
      </section>

      <section class="preview-section" aria-labelledby="inputs-heading">
        <div class="preview-section-heading"><span class="preview-index">02</span><div><h2 id="inputs-heading">输入与选择</h2><p>聚焦、校验、密码、搜索与长选项</p></div></div>
        <div class="preview-surface preview-form-grid">
          <Input v-model="name" label="工作区名称" placeholder="请输入工作区名称" hint="支持中文与英文，检查聚焦和输入状态" />
          <Input v-model="password" label="密码示例" type="password" autocomplete="new-password" hint="可切换显示，仅为本地示例" />
          <Input v-model="invalidValue" label="错误状态" placeholder="请输入名称" error="名称不能为空，请补充后重试" required />
          <Input model-value="已通过校验" label="成功状态" success="内容格式正确" />
          <Input model-value="正在检查" label="校验中状态" validating validating-message="正在校验本地示例内容" />
          <Input model-value="只读示例内容" label="只读状态" readonly />
          <Input model-value="不可修改的内容" label="禁用状态" disabled />
          <Select v-model="selected" :options="options" label="可搜索选择器" searchable clearable placeholder="请选择工作区" />
          <Select model-value="balanced" :options="options" label="禁用选择器" disabled />
          <Select :model-value="null" :options="options" label="错误选择器" error placeholder="请选择一项" />
          <div class="preview-field"><label class="input-label mb-1.5 block">日期范围</label><DateRangePicker v-model:start-date="startDate" v-model:end-date="endDate" /></div>
          <div class="preview-field"><label class="input-label mb-1.5 block" for="preview-textarea">多行输入</label><textarea id="preview-textarea" class="input" rows="3" placeholder="检查长文本、边界与调整尺寸" /></div>
        </div>
      </section>

      <section class="preview-section" aria-labelledby="choices-heading">
        <div class="preview-section-heading"><span class="preview-index">03</span><div><h2 id="choices-heading">轻量控制与状态</h2><p>选择、切换、帮助提示与通知</p></div></div>
        <div class="preview-surface preview-choice-grid">
          <div class="preview-control-group"><Checkbox v-model="checked" label="接收工作区通知" /><Checkbox :model-value="true" label="已选中且禁用" disabled /><Checkbox :model-value="false" label="未选中且禁用" disabled /></div>
          <div class="preview-control-group"><div class="preview-switch-row"><span>启用示例功能</span><Toggle v-model="enabled" label="启用示例功能" /></div><div class="preview-switch-row"><span>禁用开关</span><Toggle :model-value="true" disabled label="禁用开关" /></div></div>
          <fieldset class="preview-control-group"><legend>处理模式</legend><label class="preview-radio"><input v-model="radioValue" type="radio" value="balanced" name="preview-mode" />均衡</label><label class="preview-radio"><input v-model="radioValue" type="radio" value="latency" name="preview-mode" />低延迟</label></fieldset>
          <div class="preview-control-group"><p>帮助提示<HelpTooltip content="这是本地帮助提示。可检查鼠标悬停、键盘聚焦，以及提示浮层的材质和文字对比度。" /></p><div class="preview-actions"><button v-for="tone in (['success', 'warning', 'error', 'info'] as const)" :key="tone" type="button" class="btn btn-secondary btn-sm" @click="showNotification(tone)">{{ { success: '成功', warning: '警告', error: '错误', info: '信息' }[tone] }}</button></div></div>
        </div>
      </section>

      <section class="preview-section" aria-labelledby="data-heading">
        <div class="preview-section-heading"><span class="preview-index">04</span><div><h2 id="data-heading">筛选与数据表面</h2><p>清晰的列表、选中态、空状态与横向滚动</p></div></div>
        <div class="preview-data-surface">
          <div class="preview-toolbar">
            <div class="preview-tabs" aria-label="筛选示例记录">
              <button v-for="tab in [{ value: 'all', label: '全部' }, { value: 'active', label: '运行中' }, { value: 'paused', label: '已暂停' }]" :key="tab.value" type="button" :aria-pressed="activeTab === tab.value" :class="{ 'is-active': activeTab === tab.value }" @click="activeTab = tab.value">{{ tab.label }}</button>
            </div>
            <div class="preview-search"><SearchInput v-model="search" placeholder="搜索本地记录" /></div>
          </div>
          <div class="preview-table-scroll" tabindex="0" role="region" aria-label="示例数据，可横向滚动">
            <table class="preview-table"><thead><tr><th scope="col">工作区 / 请求</th><th scope="col">模型</th><th scope="col">状态</th><th scope="col" class="preview-number">请求量</th><th scope="col" class="preview-number">示例费用</th></tr></thead><tbody><tr v-for="row in filteredRows" :key="row.id"><td><span class="preview-row-name">{{ row.name }}</span><span class="preview-row-id">{{ row.id }}</span></td><td class="preview-code">{{ row.model }}</td><td><span class="preview-status" :class="`preview-status--${row.type}`">{{ row.status }}</span></td><td class="preview-number">{{ row.requests }}</td><td class="preview-number">{{ row.cost }}</td></tr><tr v-if="!filteredRows.length"><td colspan="5" class="preview-empty">没有匹配的本地记录，清空搜索后重试</td></tr></tbody></table>
          </div>
          <p class="preview-table-note">上述请求量、费用与模型名称均为界面示例</p>
        </div>
      </section>

      <section class="preview-section" aria-labelledby="overlays-heading">
        <div class="preview-section-heading"><span class="preview-index">05</span><div><h2 id="overlays-heading">弹窗与浮层</h2><p>验证浮层内选择器、滚动、主题切换和关闭后的焦点恢复</p></div></div>
        <div class="preview-surface preview-actions"><button type="button" class="btn btn-primary" @click="longContent = false; showDialog = true">标准弹窗</button><button type="button" class="btn btn-secondary" @click="longContent = true; showDialog = true">长内容弹窗</button><button type="button" class="btn btn-secondary" @click="showConfirm = true">确认弹窗</button></div>
      </section>
      <footer class="preview-footer">组件预览只服务本地视觉验收，不属于产品导航或业务流程</footer>
    </main>

    <BaseDialog :show="showDialog" :title="longContent ? '长内容与嵌套浮层' : '工作区设置示例'" @close="showDialog = false">
      <div class="preview-dialog-content"><p>检查弹窗内输入、下拉选择及主题同步。这些操作仅改变当前预览状态。</p><Input v-model="name" label="工作区名称" /><Select v-model="dialogSelected" :options="options" label="弹窗内选择器" searchable clearable /><div class="preview-switch-row"><span>预览深浅主题</span><button type="button" class="btn btn-secondary btn-sm" @click="toggleThemeWithTransition(isDark)">{{ isDark ? '切换浅色' : '切换深色' }}</button></div><template v-if="longContent"><div v-for="index in 8" :key="index" class="preview-long-block"><h4>内容分区 {{ index }}</h4><p>这是用于验证内部滚动的示例说明。检查窗口较小时标题、正文、操作区和选择器是否仍然清晰可用。</p></div></template></div>
      <template #footer><button type="button" class="btn btn-secondary" @click="showDialog = false">取消</button><button type="button" class="btn btn-primary" @click="showDialog = false; showNotification('success')">完成示例</button></template>
    </BaseDialog>
    <ConfirmDialog :show="showConfirm" title="确认示例操作" message="此操作仅用于查看确认弹窗，不会删除记录或修改任何业务数据。" confirm-text="确认示例" danger @cancel="showConfirm = false" @confirm="confirmExample" />
    <Toast />
  </div>
</template>

<style scoped>
.console-preview { min-height: 100vh; background: var(--color-bg); color: var(--color-text-primary); }
.preview-header { position: sticky; z-index: 30; top: 0; display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 18px max(24px, calc((100vw - 1240px) / 2)); border-width: 0 0 1px; border-radius: 0; }
.preview-brand { display: flex; min-width: 0; align-items: center; gap: 12px; color: var(--color-text-primary); }
.preview-brand strong { font-size: 17px; letter-spacing: -.02em; }
.preview-brand small { display: block; margin-top: 3px; color: var(--color-text-muted); font-size: 12px; }
.preview-brand-mark { display: grid; width: 42px; height: 42px; flex-shrink: 0; place-items: center; border: 1px solid var(--color-primary-border); border-radius: 13px; background: var(--color-primary-soft); color: var(--color-primary); box-shadow: inset 0 1px 0 var(--glass-highlight); }
.preview-main { width: min(1240px, calc(100% - 48px)); margin-inline: auto; padding: 48px 0 24px; }
.preview-intro { display: flex; align-items: flex-start; justify-content: space-between; gap: 24px; margin-bottom: 42px; }
.preview-eyebrow { margin-bottom: 10px; color: var(--color-primary); font-size: 11px; font-weight: 650; letter-spacing: .15em; }
.preview-intro h1 { font-size: clamp(24px, 3vw, 32px); font-weight: 650; line-height: 1.35; letter-spacing: -.025em; }
.preview-intro p:last-child { max-width: 620px; margin-top: 12px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.8; }
.preview-dev-label { flex-shrink: 0; margin-top: 8px; padding: 7px 10px; border: 1px solid var(--color-border); border-radius: 8px; color: var(--color-text-muted); font-size: 12px; }
.preview-section { min-width: 0; margin-top: 32px; }
.preview-section-heading { display: flex; align-items: center; gap: 12px; margin-bottom: 14px; }
.preview-index { display: grid; width: 34px; height: 34px; flex-shrink: 0; place-items: center; border: 1px solid var(--color-border); border-radius: 10px; color: var(--color-text-muted); font-family: ui-monospace, monospace; font-size: 12px; }
.preview-section-heading h2 { font-size: 16px; font-weight: 650; line-height: 1.5; }
.preview-section-heading p { margin-top: 3px; color: var(--color-text-muted); font-size: 12px; line-height: 1.6; }
.preview-surface, .preview-data-surface { min-width: 0; padding: 24px; border: 1px solid var(--color-border); border-radius: 18px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.preview-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
.preview-divider { height: 1px; margin: 22px 0; background: var(--color-border-subtle); }
.preview-form-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 24px; }
.preview-field { min-width: 0; }
.preview-field textarea { resize: vertical; min-height: 92px; }
.preview-choice-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 28px; }
.preview-control-group { display: flex; min-width: 0; flex-direction: column; align-items: flex-start; gap: 16px; color: var(--color-text-secondary); font-size: 14px; }
.preview-control-group legend { margin-bottom: 14px; color: var(--color-text-primary); font-size: 13px; font-weight: 550; }
.preview-switch-row { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 20px; color: var(--color-text-secondary); font-size: 14px; }
.preview-radio { display: inline-flex; min-height: 24px; align-items: center; gap: 9px; cursor: pointer; }
.preview-radio input { width: 16px; height: 16px; accent-color: var(--color-primary); }
.preview-data-surface { padding: 0; }
.preview-toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px; padding: 18px 20px; border-bottom: 1px solid var(--color-border); }
.preview-tabs { display: flex; padding: 4px; border: 1px solid var(--color-border); border-radius: 12px; background: var(--color-surface-soft); }
.preview-tabs button { padding: 7px 14px; border: 1px solid transparent; border-radius: 8px; color: var(--color-text-muted); font-size: 13px; transition: color 160ms ease, background-color 160ms ease, box-shadow 160ms ease; }
.preview-tabs button.is-active { border-color: var(--color-border); background: var(--color-surface); color: var(--color-primary); box-shadow: var(--shadow-xs), inset 0 1px 0 var(--glass-highlight); }
.preview-search { width: 280px; max-width: 100%; }
.preview-table-scroll { overflow-x: auto; border-radius: 0; }
.preview-table { width: 100%; min-width: 790px; border-collapse: collapse; text-align: left; font-size: 13px; }
.preview-table th { padding: 12px 20px; background: var(--color-surface-soft); color: var(--color-text-muted); font-size: 12px; font-weight: 550; white-space: nowrap; }
.preview-table td { padding: 16px 20px; border-top: 1px solid var(--color-border-subtle); color: var(--color-text-secondary); }
.preview-table tbody tr { transition: background-color 150ms ease; }
.preview-table tbody tr:hover { background: var(--color-surface-soft); }
.preview-row-name { display: block; max-width: 280px; overflow-wrap: anywhere; color: var(--color-text-primary); }
.preview-row-id { display: block; margin-top: 5px; color: var(--color-text-muted); font-size: 11px; }
.preview-code, .preview-number, .preview-row-id { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; }
.preview-number { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
.preview-status { display: inline-flex; padding: 4px 8px; border: 1px solid var(--color-border); border-radius: 6px; color: var(--color-text-secondary); font-size: 12px; white-space: nowrap; }
.preview-status--active { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); }
.preview-table-note { padding: 14px 20px; border-top: 1px solid var(--color-border-subtle); color: var(--color-text-muted); font-size: 12px; }
.preview-table .preview-empty { padding: 40px 20px; text-align: center; }
.preview-footer { margin-top: 40px; color: var(--color-text-muted); font-size: 12px; line-height: 1.8; }
.preview-dialog-content { display: flex; flex-direction: column; gap: 22px; }
.preview-dialog-content p { color: var(--color-text-secondary); font-size: 14px; line-height: 1.8; }
.preview-long-block { padding-top: 18px; border-top: 1px solid var(--color-border-subtle); }
.preview-long-block h4 { margin-bottom: 6px; color: var(--color-text-primary); font-size: 14px; font-weight: 600; }
@media (max-width: 900px) { .preview-form-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 600px) {
  .preview-header { gap: 10px; padding: 14px 18px; }
  .preview-header > .btn { min-height: 44px; padding: 9px 11px; font-size: 12px; }
  .preview-brand { gap: 9px; }
  .preview-brand-mark { width: 34px; height: 34px; border-radius: 10px; }
  .preview-brand strong { font-size: 15px; }
  .preview-brand small { max-width: 150px; font-size: 10px; }
  .preview-main { width: calc(100% - 36px); padding-top: 30px; }
  .preview-intro { flex-direction: column; gap: 8px; margin-bottom: 30px; }
  .preview-intro p:last-child { font-size: 13px; }
  .preview-dev-label { margin-top: 0; }
  .preview-form-grid, .preview-choice-grid { grid-template-columns: minmax(0, 1fr); }
  .preview-surface { padding: 20px 16px; border-radius: 14px; }
  .preview-actions { gap: 10px; }
  .preview-toolbar { padding: 16px; }
  .preview-search { width: 100%; }
  .preview-tabs { width: 100%; }
  .preview-tabs button { min-height: 38px; flex: 1; }
}
@media (prefers-reduced-motion: reduce) { .preview-tabs button, .preview-table tbody tr { transition: none; } }
@media (forced-colors: active) { .preview-tabs button.is-active, .preview-status, .preview-brand-mark { border-color: ButtonText; } }
</style>
