<template>
  <aside
    id="app-sidebar"
    ref="sidebarRef"
    class="sidebar console-sidebar"
    :aria-label="t('nav.myAccount')"
    :aria-hidden="drawerHidden ? 'true' : undefined"
    :inert="drawerHidden ? true : undefined"
    :data-placement="consoleTheme ? navigationPlacement : undefined"
    @keydown="handleSidebarKeydown"
    :class="[
      sidebarCompact ? 'w-[72px]' : 'w-64',
      { '-translate-x-full lg:translate-x-0': !mobileOpen && !bottomNavigation, 'console-sidebar--compact': sidebarCompact, 'console-sidebar--open': mobileOpen },
      consoleTheme ? `console-sidebar--${navigationPlacement}` : undefined
    ]"
  >
    <!-- Logo/Brand -->
    <div class="sidebar-header" :class="{ 'sidebar-header-collapsed': sidebarCompact }">
      <!-- Custom Logo or Default Logo -->
      <router-link
        :to="homePath"
        :aria-label="siteName"
        class="sidebar-logo flex h-9 w-9 items-center justify-center overflow-hidden rounded-lg transition-opacity hover:opacity-80"
        @click="handleMenuItemClick(homePath)"
      >
        <img v-if="settingsLoaded" :src="siteLogo || brand.logo" :alt="brand.name" class="h-full w-full object-contain" />
      </router-link>
      <div class="sidebar-brand" :class="{ 'sidebar-brand-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'" :inert="sidebarCompact ? true : undefined">
        <router-link
          :to="homePath"
          class="sidebar-brand-title text-lg font-bold text-gray-900 transition-colors hover:text-primary-600 dark:text-white dark:hover:text-primary-400"
          @click="handleMenuItemClick(homePath)"
        >
          {{ siteName }}
        </router-link>
        <!-- Version Badge -->
        <VersionBadge :version="siteVersion" />
      </div>
      <button v-if="consoleTheme && !bottomNavigation" type="button" class="console-sidebar-close" :aria-label="t('common.close')" @click="closeMobile">
        <Icon name="x" size="sm" />
      </button>
    </div>

    <!-- Navigation -->
    <div class="console-sidebar-nav-shell">
      <button
        v-if="bottomNavigation"
        type="button"
        class="console-dock-scroll console-dock-scroll--previous"
        :disabled="!canScrollPrevious"
        :aria-label="t('nav.scrollPrevious')"
        @click="scrollDock(-1)"
      >
        <Icon name="chevronLeft" size="sm" aria-hidden="true" />
      </button>
    <nav
      ref="sidebarNavRef"
      class="sidebar-nav scrollbar-hide"
      :class="{ 'console-dock-dragging': dockDragging }"
      @wheel="handleDockWheel"
      @scroll.passive="handleNavigationScroll"
      @focusin="handleNavigationFocus"
      @pointerdown="handleDockPointerDown"
      @lostpointercapture="handleDockPointerEnd"
      @click.capture="handleDockClick"
      @dragstart="handleDockNativeDrag"
    >
      <div class="sidebar-section">
        <div class="sidebar-section-title" :class="{ 'sidebar-section-title-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">
          <span class="sidebar-section-title-text" :class="{ 'sidebar-section-title-text-collapsed': sidebarCompact }">
            {{ t('nav.website') }}
          </span>
        </div>

        <router-link
          v-for="item in siteNavItems"
          :key="item.path"
          :to="item.path"
          :target="item.openInNewTab ? '_blank' : undefined"
          :rel="item.openInNewTab ? 'noopener noreferrer' : undefined"
          class="sidebar-link mb-1"
          :class="{ 'sidebar-link-active': isActive(item.path), 'sidebar-link-collapsed': sidebarCompact }"
          :title="sidebarCompact || bottomNavigation ? item.label : undefined"
          :aria-label="item.label"
          :aria-current="isActive(item.path) ? 'page' : undefined"
          @click="handleMenuItemClick(item.path)"
        >
          <component :is="item.icon" class="h-5 w-5 flex-shrink-0" aria-hidden="true" />
          <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ item.label }}</span>
        </router-link>
      </div>

      <!-- Admin View: Admin menu first, then personal menu -->
      <template v-if="isAdmin">
        <!-- Admin Section -->
        <div class="sidebar-section">
          <div v-if="consoleTheme" class="console-nav-heading" :class="{ 'console-nav-heading--compact': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ t('admin.users.roles.admin') }}</div>
          <template v-for="item in adminNavItems" :key="item.path">
            <!-- Collapsible group (has children) -->
            <template v-if="item.children?.length">
              <button
                type="button"
                class="sidebar-link mb-1 w-full"
                :class="{
                  'sidebar-link-active': isGroupActive(item) && (floatingNavigation || sidebarCompact || !isGroupExpanded(item)),
                  'sidebar-link-collapsed': sidebarCompact
                }"
                :title="sidebarCompact || bottomNavigation ? item.label : undefined"
                :aria-label="item.label"
                :aria-expanded="floatingNavigation ? floatingGroupPath === item.path : !sidebarCompact && isGroupExpanded(item)"
                :aria-controls="groupId(item)"
                :aria-haspopup="floatingNavigation ? 'menu' : undefined"
                @click="handleGroupClick(item, $event)"
                @keydown.down.prevent="openGroupFromKeyboard(item, $event)"
                @keydown.up.prevent="openGroupFromKeyboard(item, $event, true)"
              >
                <component :is="item.icon" class="h-5 w-5 flex-shrink-0" />
                <span
                  class="sidebar-label sidebar-label-flex"
                  :class="{ 'sidebar-label-collapsed': sidebarCompact }"
                  :aria-hidden="sidebarCompact ? 'true' : 'false'"
                >
                  <span class="min-w-0 truncate">{{ item.label }}</span>
                  <ChevronDownIcon
                    class="h-4 w-4 flex-shrink-0 transition-transform duration-200"
                    :class="(floatingNavigation ? floatingGroupPath === item.path : isGroupExpanded(item)) ? 'rotate-180' : ''"
                  />
                </span>
              </button>
              <!-- Children -->
              <div v-if="!floatingNavigation && !sidebarCompact && isGroupExpanded(item)" :id="groupId(item)" class="console-sidebar-children mb-1 ml-4 border-l border-[color:var(--color-border)] pl-2">
                <router-link
                  v-for="child in item.children"
                  :key="child.path"
                  :to="child.path"
                  class="sidebar-link mb-0.5 py-1.5 text-sm"
                  :class="{ 'sidebar-link-active': route.path === child.path }"
                  :aria-current="route.path === child.path ? 'page' : undefined"
                  @click="handleMenuItemClick(child.path)"
                >
                  <component :is="child.icon" class="h-4 w-4 flex-shrink-0" />
                  <span>{{ child.label }}</span>
                </router-link>
              </div>
            </template>
            <!-- Normal item (no children) -->
            <router-link
              v-else
              :to="item.path"
              class="sidebar-link mb-1"
              :class="{
                'sidebar-link-active': isActive(item.path),
                'sidebar-link-collapsed': sidebarCompact,
                'sidebar-link-has-unread': item.path === SUPPORT_CHAT_PATH && supportChatUnreadLabel
              }"
              :title="sidebarCompact || bottomNavigation ? adminNavLabel(item) : undefined"
              :aria-label="adminNavLabel(item)"
              :aria-current="isActive(item.path) ? 'page' : undefined"
              :id="
                item.path === '/admin/accounts'
                  ? 'sidebar-channel-manage'
                  : item.path === '/admin/groups'
                    ? 'sidebar-group-manage'
                    : item.path === '/admin/redeem'
                      ? 'sidebar-wallet'
                      : undefined
              "
              @click.capture="handleMenuItemClick(item.path, $event)"
            >
              <span v-if="item.iconSvg" class="h-5 w-5 flex-shrink-0 sidebar-svg-icon" v-html="sanitizeSvg(item.iconSvg)"></span>
              <component v-else :is="item.icon" class="h-5 w-5 flex-shrink-0" />
              <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ item.label }}</span>
              <span
                v-if="item.path === SUPPORT_CHAT_PATH && supportChatUnreadLabel"
                class="sidebar-support-unread"
                aria-hidden="true"
                data-testid="support-chat-unread-count"
              >{{ supportChatUnreadLabel }}</span>
            </router-link>
          </template>
        </div>

        <!-- Personal Section for Admin (hidden in simple mode) -->
        <div v-if="!authStore.isSimpleMode" class="sidebar-section">
          <div class="sidebar-section-title" :class="{ 'sidebar-section-title-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">
            <span class="sidebar-section-title-text" :class="{ 'sidebar-section-title-text-collapsed': sidebarCompact }">
              {{ t('nav.myAccount') }}
            </span>
          </div>

          <template v-for="item in personalNavItems" :key="item.path">
            <a
              v-if="item.externalUrl"
              :href="item.externalUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="sidebar-link mb-1"
              :class="{ 'sidebar-link-collapsed': sidebarCompact }"
              :title="sidebarCompact || bottomNavigation ? item.label : undefined"
              :aria-label="item.label"
              @click.capture="handleMenuItemClick(item.path, $event)"
            >
              <component :is="item.icon" class="h-5 w-5 flex-shrink-0" aria-hidden="true" />
              <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ item.label }}</span>
            </a>
            <router-link
              v-else
              :to="item.path"
              class="sidebar-link mb-1"
              :class="{ 'sidebar-link-active': isActive(item.path), 'sidebar-link-collapsed': sidebarCompact }"
              :title="sidebarCompact || bottomNavigation ? item.label : undefined"
              :aria-label="item.label"
              :aria-current="isActive(item.path) ? 'page' : undefined"
              :data-tour="item.path === '/keys' ? 'sidebar-my-keys' : undefined"
              @click.capture="handleMenuItemClick(item.path, $event)"
            >
              <span v-if="item.iconSvg" class="h-5 w-5 flex-shrink-0 sidebar-svg-icon" v-html="sanitizeSvg(item.iconSvg)"></span>
              <component v-else :is="item.icon" class="h-5 w-5 flex-shrink-0" />
              <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ item.label }}</span>
            </router-link>
          </template>
        </div>
      </template>

      <!-- Regular User View -->
      <template v-else-if="!appStore.backendModeEnabled">
        <div class="sidebar-section">
          <div v-if="consoleTheme" class="console-nav-heading" :class="{ 'console-nav-heading--compact': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ t('nav.myAccount') }}</div>
          <template v-for="(item, index) in userNavItems" :key="item.path">
            <a
              v-if="item.externalUrl"
              :href="item.externalUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="sidebar-link mb-1"
              :class="{ 'sidebar-link-collapsed': sidebarCompact, 'console-nav-break': index > 0 && navigationSection(item.path) !== navigationSection(userNavItems[index - 1].path) }"
              :title="sidebarCompact || bottomNavigation ? item.label : undefined"
              :aria-label="item.label"
              @click.capture="handleMenuItemClick(item.path, $event)"
            >
              <component :is="item.icon" class="h-5 w-5 flex-shrink-0" aria-hidden="true" />
              <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ item.label }}</span>
            </a>
            <router-link
              v-else
              :to="item.path"
              class="sidebar-link mb-1"
              :class="{ 'sidebar-link-active': isActive(item.path), 'sidebar-link-collapsed': sidebarCompact, 'console-nav-break': index > 0 && navigationSection(item.path) !== navigationSection(userNavItems[index - 1].path) }"
              :title="sidebarCompact || bottomNavigation ? item.label : undefined"
              :aria-label="item.label"
              :aria-current="isActive(item.path) ? 'page' : undefined"
              :data-tour="item.path === '/keys' ? 'sidebar-my-keys' : undefined"
              @click.capture="handleMenuItemClick(item.path, $event)"
            >
              <span v-if="item.iconSvg" class="h-5 w-5 flex-shrink-0 sidebar-svg-icon" v-html="sanitizeSvg(item.iconSvg)"></span>
              <component v-else :is="item.icon" class="h-5 w-5 flex-shrink-0" />
              <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ item.label }}</span>
            </router-link>
          </template>
        </div>
      </template>
    </nav>
      <button
        v-if="bottomNavigation"
        type="button"
        class="console-dock-scroll console-dock-scroll--next"
        :disabled="!canScrollNext"
        :aria-label="t('nav.scrollNext')"
        @click="scrollDock(1)"
      >
        <Icon name="chevronRight" size="sm" aria-hidden="true" />
      </button>
    </div>

    <!-- Bottom Section -->
    <div class="sidebar-footer mt-auto p-3">
      <!-- Theme Toggle -->
      <button
        type="button"
        @click="toggleTheme"
        class="sidebar-footer-action sidebar-link mb-1 w-full"
        :class="{ 'sidebar-link-collapsed': sidebarCompact }"
        :title="sidebarCompact || bottomNavigation ? (isDark ? t('nav.lightMode') : t('nav.darkMode')) : undefined"
        :aria-label="isDark ? t('nav.lightMode') : t('nav.darkMode')"
      >
        <SunIcon v-if="isDark" class="h-5 w-5 flex-shrink-0" aria-hidden="true" />
        <MoonIcon v-else class="h-5 w-5 flex-shrink-0" aria-hidden="true" />
        <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">
          {{ isDark ? t('nav.lightMode') : t('nav.darkMode') }}
        </span>
      </button>

      <!-- Collapse Button -->
      <button
        v-if="!bottomNavigation"
        type="button"
        @click="toggleSidebar"
        class="sidebar-footer-action sidebar-link w-full"
        :class="{ 'sidebar-link-collapsed': sidebarCompact }"
        :title="sidebarCollapsed ? t('nav.expand') : t('nav.collapse')"
        :aria-label="sidebarCollapsed ? t('nav.expand') : t('nav.collapse')"
      >
        <ChevronDoubleLeftIcon v-if="!sidebarCollapsed" class="h-5 w-5 flex-shrink-0" />
        <ChevronDoubleRightIcon v-else class="h-5 w-5 flex-shrink-0" />
        <span class="sidebar-label" :class="{ 'sidebar-label-collapsed': sidebarCompact }" :aria-hidden="sidebarCompact ? 'true' : 'false'">{{ t('nav.collapse') }}</span>
      </button>
    </div>
  </aside>

  <Teleport to="body">
    <Transition name="console-nav-popover" @before-leave="disableFloatingPanel">
      <div
        v-if="floatingGroup"
        :id="groupId(floatingGroup)"
        ref="floatingPanelRef"
        class="console-nav-popover"
        role="menu"
        :aria-label="floatingGroup.label"
        :style="floatingPanelStyle"
        @keydown="handleFloatingGroupKeydown"
      >
        <div class="console-nav-popover-title" aria-hidden="true">{{ floatingGroup.label }}</div>
        <router-link
          v-for="child in floatingGroup.children"
          :key="child.path"
          :to="child.path"
          role="menuitem"
          class="sidebar-link"
          :class="{ 'sidebar-link-active': route.path === child.path }"
          :aria-current="route.path === child.path ? 'page' : undefined"
          @click="handleMenuItemClick(child.path)"
        >
          <component :is="child.icon" class="h-4 w-4 flex-shrink-0" aria-hidden="true" />
          <span>{{ child.label }}</span>
        </router-link>
      </div>
    </Transition>
  </Teleport>

  <!-- Mobile Overlay -->
  <transition name="fade">
    <div
      v-if="mobileOpen && !bottomNavigation"
      class="console-sidebar-scrim fixed inset-0 z-30 bg-black/50 lg:hidden"
      @click="closeMobile"
    ></div>
  </transition>
</template>

<script setup lang="ts">
import { computed, h, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { brand } from '@/config/brand'
import { useAdminSettingsStore, useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import VersionBadge from '@/components/common/VersionBadge.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeSvg } from '@/utils/sanitize'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, makeSidebarFlag } from '@/utils/featureFlags'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import { toggleThemeWithTransition } from '@/utils/themeTransition'
import { navigateToWorkspaceUrlWithTransition } from '@/utils/workspaceModeTransition'
import { isConsoleThemeRoute } from '@/composables/useConsoleThemeScope'
import { useThemeMode } from '@/composables/useThemeMode'
import { usePrefersReducedMotion } from '@/composables/usePrefersReducedMotion'
import { listenToMediaQuery } from '@/utils/mediaQuery'
import { buildTelegramSupportUrl } from '@/utils/telegramSupport'
import { adminSupportChatAPI } from '@/api/supportChat'
import { useSupportChatPolling } from '@/components/support/useSupportChatThread'

const SUPPORT_CHAT_PATH = '/admin/support-chat'

interface NavItem {
  path: string
  label: string
  icon: unknown
  iconSvg?: string
  externalUrl?: string
  openInNewTab?: boolean
  hideInSimpleMode?: boolean
  children?: NavItem[]
  /**
   * When true, the parent item only toggles the expand/collapse state and
   * does NOT navigate to its `path`. The `path` is purely a stable key.
   */
  expandOnly?: boolean
  /**
   * 可选的功能开关 getter。返回 false 时菜单项被隐藏；返回 undefined/true 时显示。
   * 宽容策略（undefined → 显示）避免 public settings 未加载完成时菜单闪烁消失。
   * Getter 里访问的 reactive 来源（store / composable）会被 computed 自动追踪，
   * 开关切换时菜单自动更新。
   */
  featureFlag?: () => boolean | undefined
}

// applyFeatureFlags 递归过滤掉 featureFlag() === false 的节点（含子节点）。
// 使用 `!== false` 宽容语义：undefined（设置未加载）或 true 都视为显示。
function applyFeatureFlags(items: NavItem[]): NavItem[] {
  const out: NavItem[] = []
  for (const item of items) {
    if (item.featureFlag && item.featureFlag() === false) continue
    if (item.children) {
      out.push({ ...item, children: applyFeatureFlags(item.children) })
    } else {
      out.push(item)
    }
  }
  return out
}

const { t } = useI18n()

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const adminSettingsStore = useAdminSettingsStore()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()

const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const mobileOpen = computed(() => appStore.mobileOpen)
const isAdmin = computed(() => authStore.isAdmin)
const sidebarNavRef = ref<HTMLElement | null>(null)
const sidebarRef = ref<HTMLElement | null>(null)
const consoleTheme = computed(() => isConsoleThemeRoute(route))
const canShowSupportUnread = computed(() => consoleTheme.value && isAdmin.value && authStore.isAuthenticated)
const supportChatUnreadCount = ref(0)
const supportChatUnreadLabel = computed(() => {
  const count = supportChatUnreadCount.value
  if (!canShowSupportUnread.value || count <= 0) return ''
  return count > 99 ? '99+' : String(count)
})

useSupportChatPolling(() => canShowSupportUnread.value, async signal => {
  // The polling scheduler backs off failures while retaining the known count.
  const count = await adminSupportChatAPI.unreadCount(signal)
  if (!signal.aborted) supportChatUnreadCount.value = count
}, 5_000)
watch(canShowSupportUnread, enabled => {
  if (!enabled) supportChatUnreadCount.value = 0
}, { flush: 'sync' })

function adminNavLabel(item: NavItem) {
  return item.path === SUPPORT_CHAT_PATH && supportChatUnreadLabel.value
    ? t('supportChat.unreadNavigation', { title: item.label, count: supportChatUnreadLabel.value })
    : item.label
}

const navigationPlacement = computed(() => appStore.navigationPlacement)
const bottomNavigation = computed(() => consoleTheme.value && navigationPlacement.value === 'bottom')
const desktopQuery = window.matchMedia('(min-width: 1024px)')
const isDesktop = ref(desktopQuery.matches)
const drawerOpen = computed(() => consoleTheme.value && !bottomNavigation.value && !isDesktop.value && mobileOpen.value)
const drawerHidden = computed(() => consoleTheme.value && !bottomNavigation.value && !isDesktop.value && !mobileOpen.value)
const sidebarCompact = computed(() => !bottomNavigation.value && sidebarCollapsed.value && !drawerOpen.value)
const floatingNavigation = computed(() => consoleTheme.value && (bottomNavigation.value || sidebarCompact.value))
const prefersReducedMotion = usePrefersReducedMotion()
const canScrollPrevious = ref(false)
const canScrollNext = ref(false)
const dockDragging = ref(false)
let dockPointer: { id: number; x: number; y: number; scrollLeft: number } | null = null
let suppressDockClick = false
const floatingGroupPath = ref<string | null>(null)
const floatingPanelRef = ref<HTMLElement | null>(null)
const floatingPanelStyle = ref({ left: '0px', top: '0px', maxHeight: '0px', visibility: 'hidden' as 'hidden' | 'visible' })
let floatingTrigger: HTMLElement | null = null
let resizeObserver: ResizeObserver | undefined
let stopDesktopListener: (() => void) | undefined
let drawerOpener: HTMLElement | null = null

// Keep every shell theme control on the same persisted theme source.
const savedTheme = localStorage.getItem('theme')
if (savedTheme !== 'light') document.documentElement.classList.add('dark')
const isDark = useThemeMode()

watch(drawerOpen, async (open, previous) => {
  document.body.classList.toggle('console-sidebar-open', open)
  if (open) {
    drawerOpener = document.activeElement as HTMLElement | null
    await nextTick()
    if (drawerOpen.value) sidebarRef.value?.querySelector<HTMLElement>('a[href], button:not(:disabled)')?.focus()
  } else if (previous) {
    if (!isDesktop.value) drawerOpener?.focus()
    drawerOpener = null
  }
}, { immediate: true, flush: 'post' })

function updateDesktopState() {
  isDesktop.value = desktopQuery.matches
}

function handleSidebarKeydown(event: KeyboardEvent) {
  if (!drawerOpen.value || event.defaultPrevented) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeMobile()
    return
  }
  if (event.key !== 'Tab') return
  const items = [...(sidebarRef.value?.querySelectorAll<HTMLElement>('a[href], button:not(:disabled), [tabindex="0"]') || [])]
    .filter(element => !element.closest('[inert]') && getComputedStyle(element).display !== 'none')
  const first = items[0]
  const last = items[items.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last?.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first?.focus()
  }
}

function navigationSection(path: string): string {
  if (/^\/(?:tickets|telegram-support)$/.test(path)) return 'support'
  if (/^\/(?:quick-start|tools)$/.test(path)) return 'tools'
  if (/^\/(?:plan-catalog|subscriptions|crypto-recharge|purchase|recharge|orders|invoices)$/.test(path)) return 'billing'
  if (/^\/(?:activities|resource-center|redeem|affiliate|distribution)$/.test(path)) return 'community'
  if (/^\/(?:profile|settings|custom)(?:\/|$)/.test(path)) return 'account'
  return 'workspace'
}

function groupId(item: NavItem): string {
  return `sidebar-group-${item.path.replace(/[^a-zA-Z0-9-]/g, '-')}`
}

const homePath = computed(() => (isAdmin.value ? '/admin/dashboard' : '/dashboard'))

// Per-group expand/collapse overrides. A group with no entry follows the
// automatic behavior (expanded while the active route is one of its children);
// a chevron click records the user's choice, which wins over the automatic
// state so an active group can still be collapsed manually.
const groupExpandOverrides = ref<Map<string, boolean>>(new Map())

// Site settings from appStore (cached, no flicker)
const siteName = computed(() => appStore.siteName || brand.name)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteVersion = computed(() => appStore.siteVersion)
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)
const telegramSupportUrl = computed(() => buildTelegramSupportUrl(appStore.cachedPublicSettings?.telegram_support_username))

// SVG Icon Components
const TelegramIcon = {
  render: () => h('svg', {
    fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5',
    'stroke-linecap': 'round', 'stroke-linejoin': 'round'
  }, [h('path', { d: 'M22 2 15 22l-4-9-9-4 20-7ZM22 2 11 13' })])
}

const DashboardIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M3.75 6A2.25 2.25 0 016 3.75h2.25A2.25 2.25 0 0110.5 6v2.25a2.25 2.25 0 01-2.25 2.25H6a2.25 2.25 0 01-2.25-2.25V6zM3.75 15.75A2.25 2.25 0 016 13.5h2.25a2.25 2.25 0 012.25 2.25V18a2.25 2.25 0 01-2.25 2.25H6A2.25 2.25 0 013.75 18v-2.25zM13.5 6a2.25 2.25 0 012.25-2.25H18A2.25 2.25 0 0120.25 6v2.25A2.25 2.25 0 0118 10.5h-2.25a2.25 2.25 0 01-2.25-2.25V6zM13.5 15.75a2.25 2.25 0 012.25-2.25H18a2.25 2.25 0 012.25 2.25V18A2.25 2.25 0 0118 20.25h-2.25A2.25 2.25 0 0113.5 18v-2.25z'
        })
      ]
    )
}

const KeyIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15.75 5.25a3 3 0 013 3m3 0a6 6 0 01-7.029 5.912c-.563-.097-1.159.026-1.563.43L10.5 17.25H8.25v2.25H6v2.25H2.25v-2.818c0-.597.237-1.17.659-1.591l6.499-6.499c.404-.404.527-1 .43-1.563A6 6 0 1121.75 8.25z'
        })
      ]
    )
}

const BatchImageIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M6.827 6.175A2.31 2.31 0 015.186 7.23c-.38.054-.757.112-1.134.175C2.999 7.58 2.25 8.507 2.25 9.574V18a2.25 2.25 0 002.25 2.25h15A2.25 2.25 0 0021.75 18V9.574c0-1.067-.75-1.994-1.802-2.169a47.865 47.865 0 00-1.134-.175 2.31 2.31 0 01-1.64-1.055l-.822-1.316a2.25 2.25 0 00-1.906-1.059H9.554a2.25 2.25 0 00-1.906 1.059l-.821 1.316z'
        }),
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M16.5 12.75a4.5 4.5 0 11-9 0 4.5 4.5 0 019 0zM18.75 10.5h.008v.008h-.008V10.5z'
        })
      ]
    )
}

const ChartIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M3 13.125C3 12.504 3.504 12 4.125 12h2.25c.621 0 1.125.504 1.125 1.125v6.75C7.5 20.496 6.996 21 6.375 21h-2.25A1.125 1.125 0 013 19.875v-6.75zM9.75 8.625c0-.621.504-1.125 1.125-1.125h2.25c.621 0 1.125.504 1.125 1.125v11.25c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 01-1.125-1.125V8.625zM16.5 4.125c0-.621.504-1.125 1.125-1.125h2.25C20.496 3 21 3.504 21 4.125v15.75c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 01-1.125-1.125V4.125z'
        })
      ]
    )
}

const MessageIcon = {
  render: () => h('svg', { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' }, [
    h('path', { 'stroke-linecap': 'round', 'stroke-linejoin': 'round', d: 'M8.625 9.75h6.75m-6.75 3h4.5M5.25 19.5l1.64-2.05A8.25 8.25 0 1 1 19.5 12c0 4.556-3.358 7.5-7.5 7.5H5.25Z' })
  ])
}

const GiftIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M21 11.25v8.25a1.5 1.5 0 01-1.5 1.5H5.25a1.5 1.5 0 01-1.5-1.5v-8.25M12 4.875A2.625 2.625 0 109.375 7.5H12m0-2.625V7.5m0-2.625A2.625 2.625 0 1114.625 7.5H12m0 0V21m-8.625-9.75h18c.621 0 1.125-.504 1.125-1.125v-1.5c0-.621-.504-1.125-1.125-1.125h-18c-.621 0-1.125.504-1.125 1.125v1.5c0 .621.504 1.125 1.125 1.125z'
        })
      ]
    )
}

const CalendarIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M6.75 3v2.25M17.25 3v2.25M3 18.75V7.5a2.25 2.25 0 012.25-2.25h13.5A2.25 2.25 0 0121 7.5v11.25m-18 0A2.25 2.25 0 005.25 21h13.5A2.25 2.25 0 0021 18.75m-18 0v-7.5A2.25 2.25 0 015.25 9h13.5A2.25 2.25 0 0121 11.25v7.5'
        })
      ]
    )
}

const UserIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15.75 6a3.75 3.75 0 11-7.5 0 3.75 3.75 0 017.5 0zM4.501 20.118a7.5 7.5 0 0114.998 0A17.933 17.933 0 0112 21.75c-2.676 0-5.216-.584-7.499-1.632z'
        })
      ]
    )
}

const UsersIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15 19.128a9.38 9.38 0 002.625.372 9.337 9.337 0 004.121-.952 4.125 4.125 0 00-7.533-2.493M15 19.128v-.003c0-1.113-.285-2.16-.786-3.07M15 19.128v.106A12.318 12.318 0 018.624 21c-2.331 0-4.512-.645-6.374-1.766l-.001-.109a6.375 6.375 0 0111.964-3.07M12 6.375a3.375 3.375 0 11-6.75 0 3.375 3.375 0 016.75 0zm8.25 2.25a2.625 2.625 0 11-5.25 0 2.625 2.625 0 015.25 0z'
        })
      ]
    )
}

const FolderIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M2.25 12.75V12A2.25 2.25 0 014.5 9.75h15A2.25 2.25 0 0121.75 12v.75m-8.69-6.44l-2.12-2.12a1.5 1.5 0 00-1.061-.44H4.5A2.25 2.25 0 002.25 6v12a2.25 2.25 0 002.25 2.25h15A2.25 2.25 0 0021.75 18V9a2.25 2.25 0 00-2.25-2.25h-5.379a1.5 1.5 0 01-1.06-.44z'
        })
      ]
    )
}

const ChannelIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M6.429 9.75L2.25 12l4.179 2.25m0-4.5l5.571 3 5.571-3m-11.142 0L2.25 7.5 12 2.25l9.75 5.25-4.179 2.25m0 0l4.179 2.25L12 17.25 2.25 12m15.321-2.25l4.179 2.25L12 17.25l-9.75-5.25'
        })
      ]
    )
}

const CreditCardIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M2.25 8.25h19.5M2.25 9h19.5m-16.5 5.25h6m-6 2.25h3m-3.75 3h15a2.25 2.25 0 002.25-2.25V6.75A2.25 2.25 0 0019.5 4.5h-15a2.25 2.25 0 00-2.25 2.25v10.5A2.25 2.25 0 004.5 19.5z'
        })
      ]
    )
}

const RechargeSubscriptionIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'currentColor', viewBox: '0 0 1024 1024' },
      [
        h('path', {
          d: 'M512 992C247.3 992 32 776.7 32 512S247.3 32 512 32s480 215.3 480 480c0 84.4-22.2 167.4-64.2 240-8.9 15.3-28.4 20.6-43.7 11.7-15.3-8.8-20.5-28.4-11.7-43.7 36.4-62.9 55.6-134.8 55.6-208 0-229.4-186.6-416-416-416S96 282.6 96 512s186.6 416 416 416c17.7 0 32 14.3 32 32s-14.3 32-32 32z'
        }),
        h('path', {
          d: 'M640 512H384c-17.7 0-32-14.3-32-32s14.3-32 32-32h256c17.7 0 32 14.3 32 32s-14.3 32-32 32zM640 640H384c-17.7 0-32-14.3-32-32s14.3-32 32-32h256c17.7 0 32 14.3 32 32s-14.3 32-32 32z'
        }),
        h('path', {
          d: 'M512 480c-8.2 0-16.4-3.1-22.6-9.4l-128-128c-12.5-12.5-12.5-32.8 0-45.3s32.8-12.5 45.3 0l128 128c12.5 12.5 12.5 32.8 0 45.3-6.3 6.3-14.5 9.4-22.7 9.4z'
        }),
        h('path', {
          d: 'M512 480c-8.2 0-16.4-3.1-22.6-9.4-12.5-12.5-12.5-32.8 0-45.3l128-128c12.5-12.5 32.8-12.5 45.3 0s12.5 32.8 0 45.3l-128 128c-6.3 6.3-14.5 9.4-22.7 9.4z'
        }),
        h('path', {
          d: 'M512 736c-17.7 0-32-14.3-32-32V448c0-17.7 14.3-32 32-32s32 14.3 32 32v256c0 17.7-14.3 32-32 32zM896 992H512c-17.7 0-32-14.3-32-32s14.3-32 32-32h306.8l-73.4-73.4c-12.5-12.5-12.5-32.8 0-45.3s32.8-12.5 45.3 0l128 128c9.2 9.2 11.9 22.9 6.9 34.9S908.9 992 896 992z'
        })
      ]
    )
}

const GlobeIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M12 21a9.004 9.004 0 008.716-6.747M12 21a9.004 9.004 0 01-8.716-6.747M12 21c2.485 0 4.5-4.03 4.5-9S14.485 3 12 3m0 18c-2.485 0-4.5-4.03-4.5-9S9.515 3 12 3m0 0a8.997 8.997 0 017.843 4.582M12 3a8.997 8.997 0 00-7.843 4.582m15.686 0A11.953 11.953 0 0112 10.5c-2.998 0-5.74-1.1-7.843-2.918m15.686 0A8.959 8.959 0 0121 12c0 .778-.099 1.533-.284 2.253m0 0A17.919 17.919 0 0112 16.5c-3.162 0-6.133-.815-8.716-2.247m0 0A9.015 9.015 0 013 12c0-1.605.42-3.113 1.157-4.418'
        })
      ]
    )
}

const ServerIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M5.25 14.25h13.5m-13.5 0a3 3 0 01-3-3m3 3a3 3 0 100 6h13.5a3 3 0 100-6m-16.5-3a3 3 0 013-3h13.5a3 3 0 013 3m-19.5 0a4.5 4.5 0 01.9-2.7L5.737 5.1a3.375 3.375 0 012.7-1.35h7.126c1.062 0 2.062.5 2.7 1.35l2.587 3.45a4.5 4.5 0 01.9 2.7m0 0a3 3 0 01-3 3m0 3h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008zm-3 6h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008z'
        })
      ]
    )
}

const PluginIcon = {
  render: () => h(Icon, { name: 'cube' })
}

const DistributionIcon = {
  render: () => h(Icon, { name: 'userPlus' })
}

const QuickStartIcon = {
  render: () => h(Icon, { name: 'terminal' })
}

const CanvasIcon = {
  render: () => h(Icon, { name: 'group' })
}

const SiteHomeIcon = {
  render: () => h(Icon, { name: 'home' })
}

const ArcadeIcon = {
  render: () => h('svg', {
    fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.6',
    'stroke-linecap': 'round', 'stroke-linejoin': 'round'
  }, [
    h('path', { d: 'M7.2 8.25h9.6a4.05 4.05 0 0 1 3.93 3.08l.8 3.22a2.16 2.16 0 0 1-3.53 2.15l-2.1-1.78H8.1L6 16.7a2.16 2.16 0 0 1-3.53-2.15l.8-3.22A4.05 4.05 0 0 1 7.2 8.25Z' }),
    h('path', { d: 'M7.5 10.5v3m-1.5-1.5h3m6.25-.75h.01m2.25 1.5h.01' })
  ])
}

const AboutIcon = {
  render: () => h(Icon, { name: 'infoCircle' })
}

const MCPIcon = {
  render: () => h(Icon, { name: 'mcp' })
}

const BellIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M14.857 17.082a23.848 23.848 0 005.454-1.31A8.967 8.967 0 0118 9.75V9a6 6 0 10-12 0v.75a8.967 8.967 0 01-2.312 6.022c1.733.64 3.56 1.085 5.455 1.31m5.714 0a24.255 24.255 0 01-5.714 0m5.714 0a3 3 0 11-5.714 0'
        })
      ]
    )
}

const TicketIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M16.5 6v.75m0 3v.75m0 3v.75m0 3V18m-9-5.25h5.25M7.5 15h3M3.375 5.25c-.621 0-1.125.504-1.125 1.125v3.026a2.999 2.999 0 010 5.198v3.026c0 .621.504 1.125 1.125 1.125h17.25c.621 0 1.125-.504 1.125-1.125v-3.026a2.999 2.999 0 010-5.198V6.375c0-.621-.504-1.125-1.125-1.125H3.375z'
        })
      ]
    )
}

const CogIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.324.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 011.37.49l1.296 2.247a1.125 1.125 0 01-.26 1.431l-1.003.827c-.293.24-.438.613-.431.992a6.759 6.759 0 010 .255c-.007.378.138.75.43.99l1.005.828c.424.35.534.954.26 1.43l-1.298 2.247a1.125 1.125 0 01-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.57 6.57 0 01-.22.128c-.331.183-.581.495-.644.869l-.213 1.28c-.09.543-.56.941-1.11.941h-2.594c-.55 0-1.02-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 01-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 01-1.369-.49l-1.297-2.247a1.125 1.125 0 01.26-1.431l1.004-.827c.292-.24.437-.613.43-.992a6.932 6.932 0 010-.255c.007-.378-.138-.75-.43-.99l-1.004-.828a1.125 1.125 0 01-.26-1.43l1.297-2.247a1.125 1.125 0 011.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.087.22-.128.332-.183.582-.495.644-.869l.214-1.281z'
        }),
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15 12a3 3 0 11-6 0 3 3 0 016 0z'
        })
      ]
    )
}

const SunIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M12 3v2.25m6.364.386l-1.591 1.591M21 12h-2.25m-.386 6.364l-1.591-1.591M12 18.75V21m-4.773-4.227l-1.591 1.591M5.25 12H3m4.227-4.773L5.636 5.636M15.75 12a3.75 3.75 0 11-7.5 0 3.75 3.75 0 017.5 0z'
        })
      ]
    )
}

const MoonIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M21.752 15.002A9.718 9.718 0 0118 15.75c-5.385 0-9.75-4.365-9.75-9.75 0-1.33.266-2.597.748-3.752A9.753 9.753 0 003 11.25C3 16.635 7.365 21 12.75 21a9.753 9.753 0 009.002-5.998z'
        })
      ]
    )
}

const ChevronDoubleLeftIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'm18.75 4.5-7.5 7.5 7.5 7.5m-6-15L5.25 12l7.5 7.5'
        })
      ]
    )
}

const OrderIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9 12h3.75M9 15h3.75M9 18h3.75m3 .75H18a2.25 2.25 0 002.25-2.25V6.108c0-1.135-.845-2.098-1.976-2.192a48.424 48.424 0 00-1.123-.08m-5.801 0c-.065.21-.1.433-.1.664 0 .414.336.75.75.75h4.5a.75.75 0 00.75-.75 2.25 2.25 0 00-.1-.664m-5.8 0A2.251 2.251 0 0113.5 2.25H15a2.25 2.25 0 012.15 1.586m-5.8 0c-.376.023-.75.05-1.124.08C9.095 4.01 8.25 4.973 8.25 6.108V8.25m0 0H4.875c-.621 0-1.125.504-1.125 1.125v11.25c0 .621.504 1.125 1.125 1.125h9.75c.621 0 1.125-.504 1.125-1.125V9.375c0-.621-.504-1.125-1.125-1.125H8.25zM6.75 12h.008v.008H6.75V12zm0 3h.008v.008H6.75V15zm0 3h.008v.008H6.75V18z'
        })
      ]
    )
}

const OrderListIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M19.5 14.25v-2.625a3.375 3.375 0 00-3.375-3.375h-1.5A1.125 1.125 0 0113.5 7.125v-1.5a3.375 3.375 0 00-3.375-3.375H8.25m0 12.75h7.5m-7.5 3H12M10.5 2.25H5.625c-.621 0-1.125.504-1.125 1.125v17.25c0 .621.504 1.125 1.125 1.125h12.75c.621 0 1.125-.504 1.125-1.125V11.25a9 9 0 00-9-9z'
        })
      ]
    )
}

const ChevronDoubleRightIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'm5.25 4.5 7.5 7.5-7.5 7.5m6-15 7.5 7.5-7.5 7.5'
        })
      ]
    )
}

const SignalIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9.348 14.651a3.75 3.75 0 010-5.303m5.304 0a3.75 3.75 0 010 5.303m-7.425 2.122a6.75 6.75 0 010-9.546m9.546 0a6.75 6.75 0 010 9.546M5.106 18.894c-3.808-3.807-3.808-9.98 0-13.788m13.788 0c3.808 3.807 3.808 9.98 0 13.788M12 12h.008v.008H12V12zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z'
        })
      ]
    )
}

const ShieldIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9 12.75L11.25 15 15 9.75m-3-7.036A11.959 11.959 0 013.598 6 11.99 11.99 0 003 9.749c0 5.592 3.824 10.29 9 11.623 5.176-1.332 9-6.03 9-11.622 0-1.31-.21-2.571-.598-3.751h-.152c-3.196 0-6.1-1.248-8.25-3.285z'
        })
      ]
    )
}

const PriceTagIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9.568 3H5.25A2.25 2.25 0 003 5.25v4.318c0 .597.237 1.17.659 1.591l9.581 9.581c.699.699 1.78.872 2.607.33a18.095 18.095 0 005.223-5.223c.542-.827.369-1.908-.33-2.607L11.16 3.66A2.25 2.25 0 009.568 3z'
        }),
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M6 6h.008v.008H6V6z'
        })
      ]
    )
}

const ResourceCenterIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M7.5 8.25h9m-9 3h6m-6 3h3m6.75 5.25H6.75A3.75 3.75 0 013 15.75V6.375A3.375 3.375 0 016.375 3h11.25A3.375 3.375 0 0121 6.375v9.375a3.75 3.75 0 01-3.75 3.75z',
        }),
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M8.25 21h7.5',
        }),
      ],
    ),
}

const ChevronDownIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'm19.5 8.25-7.5 7.5-7.5-7.5'
        })
      ]
    )
}

// Public-settings flags go through the registry in utils/featureFlags.ts,
// which handles the opt-in vs opt-out fallback when settings haven't loaded
// yet. Admin-only flags (not in public settings) stay inline below.
const flagChannelMonitor = makeSidebarFlag(FeatureFlags.channelMonitor)
const flagPayment = makeSidebarFlag(FeatureFlags.payment)
const flagInvoices = makeSidebarFlag(FeatureFlags.invoices)
const flagCryptoRecharge = makeSidebarFlag(FeatureFlags.cryptoRecharge)
const flagRechargeCenter = makeSidebarFlag(FeatureFlags.rechargeCenter)
const flagAvailableChannels = makeSidebarFlag(FeatureFlags.availableChannels)
const flagSmsService = makeSidebarFlag(FeatureFlags.smsService)
const flagEmailService = makeSidebarFlag(FeatureFlags.emailService)
const flagSubscription = makeSidebarFlag(FeatureFlags.subscription)

// 购买入口文案随站点计费模式切换：仅充值 → 「充值」，仅订阅 → 「订阅」，否则「充值/订阅」。
const purchaseNavLabel = computed(() => {
  switch (resolveSiteBillingMode(appStore.cachedPublicSettings)) {
    case 'recharge_only':
      return t('nav.recharge')
    case 'subscription_only':
      return t('nav.subscribe')
    default:
      return t('nav.buySubscription')
  }
})
const flagAffiliate = makeSidebarFlag(FeatureFlags.affiliate)
const flagRiskControl = makeSidebarFlag(FeatureFlags.riskControl)
const flagPluginManagement = makeSidebarFlag(FeatureFlags.pluginManagement)
const flagMCP = makeSidebarFlag(FeatureFlags.mcp)
const flagOpsMonitoring = () => adminSettingsStore.opsMonitoringEnabled
const flagAdminPayment = () => adminSettingsStore.paymentEnabled
const flagBatchImageAccess = () => canUseBatchImage.value
const flagResourceCenter = makeSidebarFlag(FeatureFlags.resourceCenter)
const flagActivityCenter = makeSidebarFlag(FeatureFlags.activityCenter)
const flagCanvas = makeSidebarFlag(FeatureFlags.canvas)
const flagPlanCatalog = makeSidebarFlag(FeatureFlags.planCatalog)
const flagToolCenter = makeSidebarFlag(FeatureFlags.toolCenter)

const siteNavItems = computed((): NavItem[] => [
  { path: '/home', label: t('nav.home'), icon: SiteHomeIcon },
  { path: '/about', label: t('nav.aboutUs'), icon: AboutIcon },
  { path: '/arcade', label: t('nav.arcade'), icon: ArcadeIcon, openInNewTab: true },
])

// 简易模式不显示管理员的个人区，两种布局仍使用相同的渠道入口和开关。
function channelNavItems(): NavItem[] {
  return [
    { path: '/available-channels', label: t('nav.availableChannels'), icon: ChannelIcon, featureFlag: flagAvailableChannels },
    { path: '/monitor', label: t('nav.channelStatus'), icon: SignalIcon, featureFlag: flagChannelMonitor },
  ]
}

// buildSelfNavItems 构造用户自己的导航项（用户端主菜单和管理员的"我的账户"子菜单共享这组声明）。
// withDashboard=true 时包含仪表盘（用户端），false 时不含（管理员的个人区已经有独立仪表盘入口）。
//
// 条目顺序按用户完成任务的路径组织：工作区 → API 与用量 → 渠道与接码 →
// 上手/工具 → 订阅支付 → 活动社区 → 分销/资料。
// 可用渠道和渠道状态相邻，接码服务及记录也保持在同一组内。
function buildSelfNavItems(withDashboard: boolean): NavItem[] {
  const items: NavItem[] = []
  if (withDashboard) {
    items.push({ path: '/dashboard', label: t('nav.dashboard'), icon: DashboardIcon })
  }
  items.push(
    { path: '/canvas', label: t('nav.canvas'), icon: CanvasIcon, featureFlag: flagCanvas },
    { path: '/batch-image', label: t('nav.batchImage'), icon: BatchImageIcon, hideInSimpleMode: true, featureFlag: flagBatchImageAccess },
    { path: '/keys', label: t('nav.apiKeys'), icon: KeyIcon },
    { path: '/usage', label: t('nav.usage'), icon: ChartIcon, hideInSimpleMode: true },
    ...channelNavItems(),
    { path: '/sms', label: t('nav.smsService'), icon: MessageIcon, hideInSimpleMode: true, featureFlag: flagSmsService },
    { path: '/email', label: t('nav.emailService'), icon: MessageIcon, hideInSimpleMode: true, featureFlag: flagEmailService },
    { path: '/verification-records', label: t('nav.verificationRecords'), icon: OrderIcon, hideInSimpleMode: true },
    { path: '/quick-start', label: t('nav.quickStart'), icon: QuickStartIcon },
    { path: '/tools', label: t('nav.tools'), icon: PluginIcon, featureFlag: flagToolCenter },
    { path: '/plan-catalog', label: t('nav.planCatalog'), icon: CreditCardIcon, featureFlag: flagPlanCatalog },
    { path: '/subscriptions', label: t('nav.mySubscriptions'), icon: CreditCardIcon, hideInSimpleMode: true, featureFlag: flagSubscription },
    { path: '/crypto-recharge', label: t('cryptoRecharge.nav'), icon: RechargeSubscriptionIcon, featureFlag: flagCryptoRecharge },
    { path: '/purchase', label: purchaseNavLabel.value, icon: RechargeSubscriptionIcon, hideInSimpleMode: true, featureFlag: flagPayment },
    { path: '/recharge', label: t('nav.rechargeCenter'), icon: RechargeSubscriptionIcon, featureFlag: flagRechargeCenter },
    { path: '/orders', label: t('nav.myOrders'), icon: OrderListIcon, hideInSimpleMode: !flagCryptoRecharge() },
    { path: '/invoices', label: t('invoices.title'), icon: OrderIcon, featureFlag: flagInvoices },
    { path: '/activities', label: t('nav.activityCenter'), icon: CalendarIcon, featureFlag: flagActivityCenter },
    { path: '/resource-center', label: t('nav.resourceCenter'), icon: ResourceCenterIcon, featureFlag: flagResourceCenter },
    { path: '/tickets', label: t('nav.supportTickets'), icon: MessageIcon },
    ...(telegramSupportUrl.value
      ? [{ path: '/telegram-support', label: t('nav.telegramSupport'), icon: TelegramIcon, externalUrl: telegramSupportUrl.value }]
      : []),
    { path: '/redeem', label: t('nav.redeem'), icon: GiftIcon, hideInSimpleMode: true },
    { path: '/affiliate', label: t('nav.affiliate'), icon: UsersIcon, hideInSimpleMode: true, featureFlag: flagAffiliate },
    { path: '/distribution', label: t('nav.distribution'), icon: DistributionIcon },
    { path: '/settings/mcp', label: t('mcp.title'), icon: MCPIcon, featureFlag: flagMCP },
    ...customMenuItemsForUser.value.map((item): NavItem => ({
      path: `/custom/${item.id}`,
      label: item.label,
      icon: null,
      iconSvg: item.icon_svg,
    })),
    { path: '/profile', label: t('nav.profile'), icon: UserIcon },
  )
  return items
}

// finalizeNav 合并三重过滤：featureFlag 过滤 + simple 模式过滤。
function finalizeNav(items: NavItem[]): NavItem[] {
  const visible = applyFeatureFlags(items)
  return authStore.isSimpleMode ? visible.filter(item => !item.hideInSimpleMode) : visible
}

// User navigation items (for regular users)
const userNavItems = computed((): NavItem[] => finalizeNav(buildSelfNavItems(true)))

// Personal navigation items (for admin's "My Account" section, without Dashboard).
// In simple mode the channel links move into the single admin menu.
const personalNavItems = computed((): NavItem[] => finalizeNav(buildSelfNavItems(false)))

// Custom menu items filtered by visibility
const customMenuItemsForUser = computed(() => {
  const items = appStore.cachedPublicSettings?.custom_menu_items ?? []
  return items
    .filter((item) => item.visibility === 'user')
    .sort((a, b) => a.sort_order - b.sort_order)
})

const customMenuItemsForAdmin = computed(() => {
  return adminSettingsStore.customMenuItems
    .filter((item) => item.visibility === 'admin')
    .sort((a, b) => a.sort_order - b.sort_order)
})

// Admin navigation items
const adminNavItems = computed((): NavItem[] => {
  const monitor: NavItem = {
    path: '/admin/channels/monitor', label: t('nav.channelMonitor'), icon: SignalIcon, featureFlag: flagChannelMonitor
  }
  const baseItems: NavItem[] = [
    { path: '/admin/dashboard', label: t('nav.dashboard'), icon: DashboardIcon },
    { path: '/admin/ops', label: t('nav.ops'), icon: ChartIcon, featureFlag: flagOpsMonitoring },
    { path: '/admin/detection-center', label: t('nav.detectionCenter'), icon: SignalIcon },
    { path: '/admin/official-pricing', label: t('nav.officialPricing'), icon: PriceTagIcon },
    { path: '/admin/users', label: t('nav.users'), icon: UsersIcon, hideInSimpleMode: true },
    { path: SUPPORT_CHAT_PATH, label: t('supportChat.title'), icon: MessageIcon },
    { path: '/admin/tickets', label: t('admin.tickets.title'), icon: MessageIcon },
    { path: '/admin/groups', label: t('nav.groups'), icon: FolderIcon },
    {
      path: '/admin/channels',
      label: t('nav.channelManagement'),
      icon: ChannelIcon,
      hideInSimpleMode: true,
      expandOnly: true,
      children: [
        { path: '/admin/channels/pricing', label: t('nav.channelPricing'), icon: PriceTagIcon },
        monitor,
      ],
    },
    { path: '/admin/accounts', label: t('nav.accounts'), icon: GlobeIcon },
    { path: '/admin/proxies', label: t('nav.proxies'), icon: ServerIcon },
    { path: '/admin/plugins', label: t('nav.plugins'), icon: PluginIcon, featureFlag: flagPluginManagement },
    { path: '/admin/plan-catalog', label: t('nav.planCatalogManagement'), icon: CreditCardIcon },
    // 「仅充值」站点连管理端的「订阅管理」入口也一并收起（路由本身不拦截）。
    { path: '/admin/subscriptions', label: t('nav.subscriptions'), icon: CreditCardIcon, hideInSimpleMode: true, featureFlag: flagSubscription },
    {
      path: '/admin/orders',
      label: t('nav.orderManagement'),
      icon: OrderIcon,
      hideInSimpleMode: true,
      expandOnly: true,
      children: [
        { path: '/admin/orders/dashboard', label: t('nav.paymentDashboard'), icon: ChartIcon },
        { path: '/admin/orders', label: t('nav.orderManagement'), icon: OrderIcon },
        { path: '/admin/orders/plans', label: t('nav.paymentPlans'), icon: CreditCardIcon, featureFlag: flagAdminPayment },
      ],
    },
    { path: '/admin/invoices', label: t('invoices.adminTitle'), icon: OrderIcon },
    { path: '/admin/sms', label: t('nav.smsManagement'), icon: MessageIcon, hideInSimpleMode: true },
    { path: '/admin/email', label: t('nav.emailManagement'), icon: MessageIcon, hideInSimpleMode: true },
    { path: '/admin/verification-records', label: t('nav.verificationRecords'), icon: OrderIcon, hideInSimpleMode: true },
    { path: '/admin/usage', label: t('nav.usage'), icon: ChartIcon },
    { path: '/admin/announcements', label: t('nav.announcements'), icon: BellIcon },
    { path: '/admin/resource-center', label: t('nav.resourceCenterAdmin'), icon: ResourceCenterIcon },
    { path: '/admin/activities', label: t('nav.activityManagement'), icon: CalendarIcon },
    {
      path: '/admin/security-audit',
      label: t('nav.securityAudit'),
      icon: ShieldIcon,
      expandOnly: true,
      featureFlag: flagRiskControl,
      children: [
        { path: '/admin/risk-control', label: t('nav.contentModeration'), icon: ShieldIcon },
        { path: '/admin/prompt-audit', label: t('nav.promptAudit'), icon: ShieldIcon },
      ],
    },
    { path: '/admin/redeem', label: t('nav.redeemCodes'), icon: TicketIcon, hideInSimpleMode: true },
    { path: '/admin/promo-codes', label: t('nav.promoCodes'), icon: GiftIcon, hideInSimpleMode: true },
    { path: '/admin/distribution', label: t('nav.distributionManagement'), icon: DistributionIcon },
    {
      path: '/admin/affiliates',
      label: t('nav.affiliateManagement'),
      icon: UsersIcon,
      hideInSimpleMode: true,
      expandOnly: true,
      featureFlag: flagAffiliate,
      children: [
        { path: '/admin/affiliates/invites', label: t('nav.affiliateInviteRecords'), icon: UsersIcon },
        { path: '/admin/affiliates/rebates', label: t('nav.affiliateRebateRecords'), icon: OrderIcon },
        { path: '/admin/affiliates/transfers', label: t('nav.affiliateTransferRecords'), icon: CreditCardIcon },
      ],
    },
    { path: '/admin/audit-logs', label: t('nav.auditLogs'), icon: ShieldIcon, hideInSimpleMode: true }
  ]

  const visible = applyFeatureFlags(baseItems)

  // 简易模式保留监控配置，不展开渠道定价、订阅等完整管理菜单。
  if (authStore.isSimpleMode) {
    const filtered = visible.filter(item => !item.hideInSimpleMode)
    if (flagChannelMonitor()) filtered.push(monitor)
    filtered.push({ path: '/keys', label: t('nav.apiKeys'), icon: KeyIcon })
    filtered.push(...applyFeatureFlags(channelNavItems()))
    if (flagMCP()) filtered.push({ path: '/settings/mcp', label: t('mcp.title'), icon: MCPIcon })
    filtered.push({ path: '/admin/settings', label: t('nav.settings'), icon: CogIcon })
    for (const cm of customMenuItemsForAdmin.value) {
      filtered.push({ path: `/custom/${cm.id}`, label: cm.label, icon: null, iconSvg: cm.icon_svg })
    }
    return filtered
  }

  visible.push({ path: '/admin/settings', label: t('nav.settings'), icon: CogIcon })
  for (const cm of customMenuItemsForAdmin.value) {
    visible.push({ path: `/custom/${cm.id}`, label: cm.label, icon: null, iconSvg: cm.icon_svg })
  }
  return visible
})

const floatingGroup = computed(() => floatingNavigation.value
  ? adminNavItems.value.find(item => item.path === floatingGroupPath.value && item.children?.length)
  : undefined)

function updateDockOverflow() {
  const nav = sidebarNavRef.value
  canScrollPrevious.value = !!nav && bottomNavigation.value && nav.scrollLeft > 1
  canScrollNext.value = !!nav && bottomNavigation.value && nav.scrollLeft + nav.clientWidth < nav.scrollWidth - 1
}

function closeFloatingGroup(restoreFocus = false) {
  const trigger = floatingTrigger
  floatingGroupPath.value = null
  floatingTrigger = null
  if (restoreFocus && trigger?.isConnected) trigger.focus({ preventScroll: true })
}

function disableFloatingPanel(element: Element) {
  element.setAttribute('inert', '')
  element.setAttribute('aria-hidden', 'true')
}

function positionFloatingGroup() {
  const panel = floatingPanelRef.value
  if (!panel || !floatingTrigger) return
  const trigger = floatingTrigger.getBoundingClientRect()
  const width = Math.min(panel.offsetWidth || 260, window.innerWidth - 24)
  const height = Math.min(panel.scrollHeight || 160, window.innerHeight - 24)
  const desiredLeft = bottomNavigation.value
    ? trigger.left + (trigger.width - width) / 2
    : navigationPlacement.value === 'right' ? trigger.left - width - 12 : trigger.right + 12
  const desiredTop = bottomNavigation.value ? trigger.top - height - 12 : trigger.top
  floatingPanelStyle.value = {
    left: `${Math.max(12, Math.min(desiredLeft, window.innerWidth - width - 12))}px`,
    top: `${Math.max(12, Math.min(desiredTop, window.innerHeight - height - 12))}px`,
    maxHeight: `${window.innerHeight - 24}px`,
    visibility: 'visible'
  }
}

async function openFloatingGroup(item: NavItem, event: Event | HTMLElement, last = false) {
  if (!floatingNavigation.value) return
  floatingTrigger = event instanceof HTMLElement ? event : event.currentTarget as HTMLElement
  floatingPanelStyle.value.visibility = 'hidden'
  floatingGroupPath.value = item.path
  await nextTick()
  if (floatingGroupPath.value !== item.path) return
  positionFloatingGroup()
  // Wait until the measured panel is visible before moving focus. Browsers
  // ignore focus requests while the previous visibility:hidden style remains.
  await nextTick()
  if (floatingGroupPath.value !== item.path) return
  const links = floatingPanelRef.value?.querySelectorAll<HTMLElement>('a[href]')
  links?.[last ? links.length - 1 : 0]?.focus({ preventScroll: true })
}

function openGroupFromKeyboard(item: NavItem, event: KeyboardEvent, last = false) {
  if (floatingNavigation.value) void openFloatingGroup(item, event, last)
  else if (!sidebarCompact.value) groupExpandOverrides.value.set(item.path, true)
}

function handleFloatingGroupKeydown(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeFloatingGroup(true)
    return
  }
  if (event.key === 'Tab') {
    const items = [...(sidebarRef.value?.querySelectorAll<HTMLElement>('a[href], button:not(:disabled)') || [])]
      .filter(element => !element.closest('[inert]') && getComputedStyle(element).display !== 'none')
    const triggerIndex = floatingTrigger ? items.indexOf(floatingTrigger) : -1
    const next = items[triggerIndex + (event.shiftKey ? -1 : 1)]
    if (next) {
      event.preventDefault()
      closeFloatingGroup()
      next.focus()
    } else closeFloatingGroup(true)
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const links = [...(floatingPanelRef.value?.querySelectorAll<HTMLElement>('a[href]') || [])]
  const current = links.indexOf(document.activeElement as HTMLElement)
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? links.length - 1
    : (current + (event.key === 'ArrowDown' ? 1 : -1) + links.length) % links.length
  links[next]?.focus()
}

function handleFloatingOutside(event: PointerEvent) {
  if (!floatingGroupPath.value) return
  const target = event.target as Node
  if (!floatingPanelRef.value?.contains(target) && !floatingTrigger?.contains(target)) closeFloatingGroup()
}

function handleNavigationScroll() {
  updateDockOverflow()
  // Focusing a partially visible dock trigger may queue a native scroll after
  // the popup opens. Keep its anchor current instead of cancelling keyboard focus.
  positionFloatingGroup()
}

function ensureDockItemVisible(item: HTMLElement | null) {
  const nav = sidebarNavRef.value
  if (!bottomNavigation.value || !nav || !item || !nav.contains(item)) return
  const bounds = nav.getBoundingClientRect()
  const target = item.getBoundingClientRect()
  if (target.left < bounds.left + 8) nav.scrollLeft += target.left - bounds.left - 8
  else if (target.right > bounds.right - 8) nav.scrollLeft += target.right - bounds.right + 8
  updateDockOverflow()
}

function handleNavigationFocus(event: FocusEvent) {
  ensureDockItemVisible((event.target as HTMLElement)?.closest<HTMLElement>('.sidebar-link'))
}

function scrollDock(direction: -1 | 1) {
  const nav = sidebarNavRef.value
  if (!bottomNavigation.value || !nav) return
  nav.scrollBy({ left: direction * Math.max(160, nav.clientWidth * 0.7), behavior: prefersReducedMotion.value ? 'auto' : 'smooth' })
}

function handleDockWheel(event: WheelEvent) {
  const nav = sidebarNavRef.value
  if (!bottomNavigation.value || !nav || event.ctrlKey || event.metaKey || Math.abs(event.deltaX) >= Math.abs(event.deltaY)) return
  const distance = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? nav.clientWidth : 1)
  const remaining = distance > 0 ? nav.scrollWidth - nav.clientWidth - nav.scrollLeft : nav.scrollLeft
  if (remaining <= 1) return
  event.preventDefault()
  nav.scrollLeft += distance
}

function finishDockDrag() {
  const pointerId = dockPointer?.id
  dockPointer = null
  dockDragging.value = false
  document.removeEventListener('pointermove', handleDockPointerMove)
  document.removeEventListener('pointerup', handleDockPointerEnd)
  document.removeEventListener('pointercancel', handleDockPointerEnd)
  window.removeEventListener('blur', finishDockDrag)
  const nav = sidebarNavRef.value
  if (pointerId !== undefined && nav?.hasPointerCapture?.(pointerId)) nav.releasePointerCapture(pointerId)
}

function handleDockPointerDown(event: PointerEvent) {
  // A new gesture clears any click left over from a cancelled/outside release.
  suppressDockClick = false
  const nav = sidebarNavRef.value
  if (!bottomNavigation.value || !nav || event.pointerType !== 'mouse' || !event.isPrimary
    || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey
    || nav.scrollWidth <= nav.clientWidth + 1) return
  finishDockDrag()
  dockPointer = { id: event.pointerId, x: event.clientX, y: event.clientY, scrollLeft: nav.scrollLeft }
  // Listen only for the duration of a gesture; touch scrolling remains native.
  document.addEventListener('pointermove', handleDockPointerMove, { passive: false })
  document.addEventListener('pointerup', handleDockPointerEnd)
  document.addEventListener('pointercancel', handleDockPointerEnd)
  window.addEventListener('blur', finishDockDrag)
}

function handleDockPointerMove(event: PointerEvent) {
  const nav = sidebarNavRef.value
  if (!dockPointer || event.pointerId !== dockPointer.id || !nav) return
  if (!(event.buttons & 1)) {
    finishDockDrag()
    return
  }
  const dx = event.clientX - dockPointer.x
  const dy = event.clientY - dockPointer.y
  if (!dockDragging.value) {
    if (Math.abs(dy) >= 6 && Math.abs(dy) > Math.abs(dx)) {
      finishDockDrag()
      return
    }
    if (Math.abs(dx) < 6) return
    dockDragging.value = true
    suppressDockClick = true
    closeFloatingGroup()
    nav.setPointerCapture?.(event.pointerId)
  }
  event.preventDefault()
  nav.scrollLeft = Math.max(0, Math.min(nav.scrollWidth - nav.clientWidth, dockPointer.scrollLeft - dx))
  updateDockOverflow()
}

function handleDockPointerEnd(event: PointerEvent) {
  if (event.pointerId === dockPointer?.id) finishDockDrag()
}

function handleDockClick(event: MouseEvent) {
  // Capture before RouterLink and group handlers. Keyboard clicks have detail 0.
  if (!suppressDockClick || event.detail === 0) return
  suppressDockClick = false
  event.preventDefault()
  event.stopPropagation()
}

function handleDockNativeDrag(event: DragEvent) {
  if (dockPointer) event.preventDefault()
}

function handleViewportResize() {
  finishDockDrag()
  updateDockOverflow()
  positionFloatingGroup()
}

watch([navigationPlacement, isDesktop, consoleTheme], async () => {
  finishDockDrag()
  closeFloatingGroup()
  if (consoleTheme.value && mobileOpen.value) appStore.setMobileOpen(false)
  await nextTick()
  ensureDockItemVisible(sidebarNavRef.value?.querySelector<HTMLElement>('.sidebar-link-active') || null)
  updateDockOverflow()
})

watch(() => route.fullPath, async () => {
  finishDockDrag()
  closeFloatingGroup()
  await nextTick()
  ensureDockItemVisible(sidebarNavRef.value?.querySelector<HTMLElement>('.sidebar-link-active') || null)
})

watch(floatingNavigation, () => closeFloatingGroup())

watch([userNavItems, personalNavItems, adminNavItems], async () => {
  await nextTick()
  updateDockOverflow()
})

watch(floatingGroup, value => {
  // Feature settings can remove an open group while the shell remains mounted.
  if (!value && floatingGroupPath.value) closeFloatingGroup()
})

function toggleSidebar() {
  appStore.toggleSidebar()
}

function toggleTheme(event?: MouseEvent) {
  toggleThemeWithTransition(isDark.value, event)
}

function closeMobile() {
  appStore.setMobileOpen(false)
}

function handleMenuItemClick(itemPath: string, event?: MouseEvent) {
  closeFloatingGroup()
  const shouldAnimateCanvasNavigation = itemPath === '/canvas'
    && event?.button === 0
    && !event.metaKey
    && !event.ctrlKey
    && !event.shiftKey
    && !event.altKey

  if (shouldAnimateCanvasNavigation) {
    event.preventDefault()
    void navigateToWorkspaceUrlWithTransition('/infinite-canvas/canvas', 'to-canvas')
  }

  if (mobileOpen.value) {
    setTimeout(() => {
      appStore.setMobileOpen(false)
    }, 150)
  }

  // Map paths to tour selectors
  const pathToSelector: Record<string, string> = {
    '/admin/groups': '#sidebar-group-manage',
    '/admin/accounts': '#sidebar-channel-manage',
    '/keys': '[data-tour="sidebar-my-keys"]'
  }

  const selector = pathToSelector[itemPath]
  if (selector && onboardingStore.isCurrentStep(selector)) {
    onboardingStore.nextStep(500)
  }
}

function isActive(path: string): boolean {
  const [routePath, hash = ''] = path.split('#')
  if (hash) return route.path === routePath && route.hash === `#${hash}`
  if (routePath === '/home' && route.hash) return false
  return route.path === routePath || route.path.startsWith(routePath + '/')
}

function isGroupActive(item: NavItem): boolean {
  if (!item.children) return false
  return item.children.some(child => route.path === child.path)
}

function isGroupExpanded(item: NavItem): boolean {
  const override = groupExpandOverrides.value.get(item.path)
  if (override !== undefined) return override
  return isGroupActive(item)
}

function toggleGroup(item: NavItem) {
  groupExpandOverrides.value.set(item.path, !isGroupExpanded(item))
}

/**
 * Click handler for collapsible parent items.
 * - Official compact rails and the bottom dock open an anchored child menu.
 * - Authored legacy collapsed sidebars retain their existing behavior.
 * - When `expandOnly` is true: only toggle expand state.
 * - Otherwise (default, e.g. /admin/orders): navigate to the parent path
 *   (router-link semantics) and ensure the group is expanded.
 */
function handleGroupClick(item: NavItem, event: MouseEvent) {
  if (floatingNavigation.value) {
    if (floatingGroupPath.value === item.path) closeFloatingGroup(true)
    else if (!item.expandOnly && route.path !== item.path) {
      const trigger = event.currentTarget as HTMLElement
      void router.push(item.path).then(() => {
        if (trigger.isConnected) void openFloatingGroup(item, trigger)
      })
    } else void openFloatingGroup(item, event)
    return
  }
  if (sidebarCompact.value) return
  if (item.expandOnly) {
    toggleGroup(item)
    return
  }
  // Push to path and ensure expanded
  if (route.path !== item.path) {
    router.push(item.path)
  }
  groupExpandOverrides.value.set(item.path, true)
}

// Fetch admin settings (for feature-gated nav items like Ops).
watch(
  isAdmin,
  (v) => {
    if (v) {
      adminSettingsStore.fetch()
    }
  },
  { immediate: true }
)

onMounted(() => {
  stopDesktopListener = listenToMediaQuery(desktopQuery, updateDesktopState)
  document.addEventListener('pointerdown', handleFloatingOutside)
  window.addEventListener('resize', handleViewportResize, { passive: true })
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(updateDockOverflow)
    if (sidebarNavRef.value) resizeObserver.observe(sidebarNavRef.value)
  }
  void refreshBatchImageAccess()
  if (isAdmin.value) {
    adminSettingsStore.fetch()
  }
  // Restore sidebar scroll position after route change re-mounts the component
  if (!bottomNavigation.value && appStore.sidebarScrollTop > 0 && sidebarNavRef.value) {
    void nextTick(() => {
      if (sidebarNavRef.value) {
        sidebarNavRef.value.scrollTop = appStore.sidebarScrollTop
      }
    })
  }
  void nextTick(() => {
    ensureDockItemVisible(sidebarNavRef.value?.querySelector<HTMLElement>('.sidebar-link-active') || null)
    updateDockOverflow()
  })
})

onBeforeUnmount(() => {
  finishDockDrag()
  stopDesktopListener?.()
  resizeObserver?.disconnect()
  document.removeEventListener('pointerdown', handleFloatingOutside)
  window.removeEventListener('resize', handleViewportResize)
  document.body.classList.remove('console-sidebar-open')
  if (!bottomNavigation.value && sidebarNavRef.value) {
    appStore.sidebarScrollTop = sidebarNavRef.value.scrollTop
  }
})
</script>

<style scoped>
.console-sidebar-nav-shell {
  display: contents;
}

.sidebar-logo {
  flex: 0 0 2.25rem;
  min-width: 2.25rem;
}

.sidebar-footer {
  border-top: 1px solid var(--color-border);
}

.sidebar-footer-action {
  min-height: 44px;
}

.sidebar-header-collapsed {
  gap: 0;
  padding-left: 1.125rem;
  padding-right: 1.125rem;
}

.sidebar-brand {
  display: flex;
  min-width: 0;
  flex: 1 1 auto;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  white-space: nowrap;
  transition:
    max-width 0.22s ease,
    opacity 0.14s ease,
    transform 0.14s ease;
  max-width: 12rem;
}

.sidebar-brand-collapsed {
  max-width: 0;
  overflow: hidden;
  opacity: 0;
  transform: translateX(-4px);
  pointer-events: none;
}

.sidebar-brand-title {
  display: block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar-link-collapsed {
  gap: 0;
  padding-left: 0.875rem;
  padding-right: 0.875rem;
}

.sidebar-section-title {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 1.25rem;
  overflow: hidden;
  white-space: nowrap;
}

.sidebar-section-title-text {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition:
    opacity 0.16s ease,
    transform 0.16s ease;
}

.sidebar-section-title::after {
  content: '';
  position: absolute;
  left: 0.75rem;
  right: 0.75rem;
  top: 50%;
  height: 1px;
  background: var(--color-border);
  opacity: 0;
  transform: translateY(-50%);
  transition: opacity 0.18s ease;
}

.sidebar-section-title-text-collapsed {
  opacity: 0;
  transform: translateX(-4px);
}

.sidebar-section-title-collapsed::after {
  opacity: 1;
  transition-delay: 0.08s;
}

.sidebar-label {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition:
    max-width 0.2s ease,
    opacity 0.12s ease,
    transform 0.12s ease;
  max-width: 12rem;
}

.sidebar-label-flex {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.sidebar-label-collapsed {
  max-width: 0;
  opacity: 0;
  transform: translateX(-4px);
  pointer-events: none;
}

/* Custom SVG icon in sidebar: constrain size without overriding uploaded SVG colors */
.sidebar-svg-icon {
  color: currentColor;
}

.sidebar-svg-icon :deep(svg) {
  display: block;
  width: 1.25rem;
  height: 1.25rem;
}

@media (prefers-reduced-motion: reduce) {
  .sidebar-label {
    transition-duration: 1ms;
  }
}
</style>
