<template>
  <div class="table-page-layout" :class="{ 'mobile-mode': isMobile }">
    <div v-if="$slots.heading" class="layout-section-fixed layout-section-heading">
      <slot name="heading" />
    </div>
    <!-- 固定区域：操作按钮 -->
    <div v-if="$slots.actions" class="layout-section-fixed layout-section-actions">
      <slot name="actions" />
    </div>

    <!-- 固定区域：搜索和过滤器 -->
    <div v-if="$slots.filters" class="layout-section-fixed layout-section-filters">
      <slot name="filters" />
    </div>

    <!-- 滚动区域：表格 -->
    <div class="layout-section-scrollable">
      <div class="card table-scroll-container">
        <slot name="table" />
      </div>
    </div>

    <!-- 固定区域：分页器 -->
    <div v-if="$slots.pagination" class="layout-section-fixed">
      <slot name="pagination" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'

const isMobile = ref(false)

const checkMobile = () => {
  isMobile.value = window.innerWidth < 1024
}

onMounted(() => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})
</script>

<style scoped>
/* 桌面端：Flexbox 布局 */
.table-page-layout {
  @apply flex flex-col gap-6;
  position: relative;
  isolation: isolate;
  height: calc(100vh - 64px - 4rem); /* 减去 header + lg:p-8 的上下padding */
}

.layout-section-fixed {
  @apply flex-shrink-0;
}

.layout-section-actions {
  position: relative;
  z-index: 30;
}

.layout-section-filters {
  position: relative;
  z-index: 20;
  padding: 12px;
  border: 1px solid var(--glass-border);
  border-radius: 12px;
  background-color: var(--glass-bg-strong);
  box-shadow: var(--shadow-sm), inset 0 1px 0 var(--glass-highlight);
  -webkit-backdrop-filter: blur(var(--glass-blur-strong)) saturate(var(--glass-saturate));
  backdrop-filter: blur(var(--glass-blur-strong)) saturate(var(--glass-saturate));
}

.layout-section-scrollable {
  @apply flex-1 min-h-0 flex flex-col;
  position: relative;
  z-index: 0;
}

/* 表格滚动容器 - 增强版表体滚动方案 */
.table-scroll-container {
  @apply flex h-full flex-col overflow-hidden rounded-2xl;
  border: 1px solid var(--color-border);
  background-color: var(--color-surface);
  box-shadow: var(--shadow-sm);
}

.table-scroll-container :deep(.table-wrapper) {
  @apply flex-1 overflow-x-auto overflow-y-auto;
  /* 确保横向滚动条显示在最底部 */
  overscroll-behavior: contain;
  /* 无纵向溢出时让表格铺满，避免预留空的滚动条轨道 */
  scrollbar-gutter: auto;
}

.table-scroll-container :deep(table) {
  @apply w-full;
  min-width: max-content; /* 关键：确保表格宽度根据内容撑开，从而触发横向滚动 */
  display: table; /* 使用标准 table 布局以支持 sticky 列 */
}

.table-scroll-container :deep(thead) {
  background-color: var(--color-surface-raised);
}

.table-scroll-container :deep(tbody) {
  /* 保持默认 table-row-group 显示，不使用 block */
}

.table-scroll-container :deep(th) {
  @apply border-b border-gray-200 px-5 py-3 text-left text-sm font-medium text-gray-600 dark:border-dark-700 dark:text-dark-300;
}

/* DataTable owns its sticky header separator; do not add another cell border. */
.table-scroll-container :deep(.table-header th) {
  border-bottom-width: 0;
}

.table-scroll-container :deep(td) {
  @apply border-b border-gray-100 px-5 py-3 text-sm text-gray-700 dark:border-dark-800 dark:text-gray-300;
}

.table-scroll-container :deep(tbody tr:last-child td) {
  border-bottom-width: 0;
}

/* 移动端：恢复正常滚动 */
.table-page-layout.mobile-mode .table-scroll-container {
  @apply h-auto overflow-visible;
}

.table-page-layout.mobile-mode .layout-section-scrollable {
  @apply flex-none min-h-fit;
}

.table-page-layout.mobile-mode .table-scroll-container :deep(table) {
  @apply flex-none;
  display: table;
  min-width: 100%;
}

@supports not ((-webkit-backdrop-filter: blur(1px)) or (backdrop-filter: blur(1px))) {
  .layout-section-filters {
    background-color: var(--glass-fallback-strong);
  }
}

@media (max-width: 1023px) {
  .table-page-layout {
    gap: 16px;
    height: auto;
  }

  .layout-section-filters {
    padding: 10px;
  }
}
</style>
