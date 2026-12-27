<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, watchEffect } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'
import en from 'element-plus/es/locale/lang/en'
import zhCn from 'element-plus/es/locale/lang/zh-cn'

import { reportError } from '@/api/client'
import type { AnalyzerReadiness } from '@/api/types'
import ThemeSwitcher from '@/components/ThemeSwitcher.vue'
import { useTheme } from '@/composables/useTheme'
import { setLocale, type Locale } from '@/locales'
import { useSystemStore } from '@/stores/system'
import { useScanStore } from '@/stores/scan'

const { t, locale } = useI18n()

const route = useRoute()
const router = useRouter()

const { choice: themeChoice, setTheme } = useTheme()

const languageOptions: Array<{ value: Locale; label: string }> = [
  { value: 'en', label: 'English' },
  { value: 'zh', label: '中文' },
]

// 通过 config provider 覆盖 Element Plus 的界面语言
const elementLocale = computed(() => (locale.value === 'zh' ? zhCn : en))

// 命令式 ElMessage 只读取 config provider 的默认值，app.use 的选项对它无效
const MESSAGE_DURATION = 1800

// 默认偏移会让消息压在吸顶导航下方
const MESSAGE_OFFSET = 76

const elementConfig = computed(() => ({
  locale: elementLocale.value,
  message: { duration: MESSAGE_DURATION, showClose: false, offset: MESSAGE_OFFSET },
}))

function onLanguageChange(next: Locale) {
  setLocale(next)
}

const systemStore = useSystemStore()
const scanStore = useScanStore()
const { info, unavailable } = storeToRefs(systemStore)
// 实时扫描数以 SSE 活跃表为准，未建连或刚启动时以系统快照兜底
const runningTasks = computed(() => Math.max(scanStore.runningCount, info.value?.runningTasks ?? 0))
let unsubScan: (() => void) | null = null

// 顶栏阴影只在页面滚动后出现，静止时保持和 demo 一样的平面感
// passive + 只在跨越阈值时写一次 state，避免每个滚动像素都触发渲染
const scrolled = ref(false)

function onScroll() {
  const next = window.scrollY > 4
  if (next !== scrolled.value) scrolled.value = next
}

const navOrder = ['dashboard', 'projects', 'rules', 'system']

const navItems = computed(() =>
  navOrder
    .map((name) => {
      const record = router.getRoutes().find((r) => r.name === name)
      if (!record) return null
      return {
        name,
        path: record.path,
        titleKey: (record.meta.titleKey as string) ?? name,
      }
    })
    .filter((x): x is { name: string; path: string; titleKey: string } => x !== null),
)

// 详情页路由不属于导航项，需手动映射到父栏目才能高亮
const activeName = computed(() => {
  if (route.name === 'project-detail') return 'projects'
  if (route.name === 'issue-detail') return 'projects'
  return route.name as string
})

// 顶栏导航弹性滑动高亮底块（与 ThemeSwitcher / SegmentedSwitch 同源动效）
const navTabsRef = ref<HTMLElement>()
const navTabMap = new Map<string, HTMLElement>()
const navThumb = ref({ x: 0, w: 0 })
const navThumbReady = ref(false)
let navThumbRaf = 0
let navResizeObserver: ResizeObserver | null = null

function setNavTabRef(name: string, el: unknown) {
  const dom = (el as { $el?: unknown } | null)?.$el ?? el
  if (dom instanceof HTMLElement) {
    navTabMap.set(name, dom)
  } else {
    navTabMap.delete(name)
  }
}

function syncNavThumb() {
  const active = navTabMap.get(activeName.value)
  if (!active || active.offsetWidth <= 0) return
  navThumb.value = { x: active.offsetLeft, w: active.offsetWidth }
  if (!navThumbReady.value) {
    cancelAnimationFrame(navThumbRaf)
    navThumbRaf = requestAnimationFrame(() => {
      navThumbReady.value = true
    })
  }
}

const navThumbStyle = computed(() => ({
  width: `${navThumb.value.w}px`,
  transform: `translate3d(${navThumb.value.x}px, 0, 0)`,
  opacity: navThumb.value.w > 0 ? 1 : 0,
}))

watch([activeName, locale], () => void nextTick(syncNavThumb), { flush: 'post' })

function tooltipFor(items: AnalyzerReadiness[]): string {
  return items.map((a) => `${a.name}: ${(a.missingTools ?? []).join(', ')}`).join('\n')
}

// 标题跟随路由与语言变化
watchEffect(() => {
  const key = route.meta.titleKey as string | undefined
  document.title = key ? `${t(key)} · Fizzra` : 'Fizzra'
})

onMounted(async () => {
  window.addEventListener('scroll', onScroll, { passive: true })
  void nextTick(syncNavThumb)
  if (typeof ResizeObserver !== 'undefined' && navTabsRef.value) {
    navResizeObserver = new ResizeObserver(() => syncNavThumb())
    navResizeObserver.observe(navTabsRef.value)
  }
  // 全局订阅扫描事件，让顶栏「运行中」徽标随任意页面的扫描启停即时更新
  unsubScan = scanStore.subscribe((ev) => {
    if (ev.type === 'finished') {
      void systemStore.fetch(true).catch(() => {})
    }
  })
  try {
    await systemStore.fetch()
  } catch (error) {
    reportError(error, t('errors.loadSystem'))
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll)
  cancelAnimationFrame(navThumbRaf)
  navResizeObserver?.disconnect()
  navResizeObserver = null
  unsubScan?.()
  unsubScan = null
  scanStore.disconnect()
})
</script>

<template>
  <el-config-provider v-bind="elementConfig">
    <div class="shell" :class="{ 'is-scrolled': scrolled }">
      <header class="topnav">
        <div class="nav-inner">
          <router-link to="/" class="brand">
            <span class="brand-mark" aria-hidden="true"></span>
            <span class="brand-text">
              <span class="brand-name">Fizzra</span>
              <span class="brand-sub">{{ t('app.brandSub') }}</span>
            </span>
          </router-link>

          <nav ref="navTabsRef" class="tabs" :class="{ 'is-ready': navThumbReady }" :aria-label="t('app.sections')">
            <span class="nav-pill" :style="navThumbStyle" aria-hidden="true" />
            <router-link
              v-for="item in navItems"
              :key="item.name"
              :ref="(el) => setNavTabRef(item.name, el)"
              :to="item.path"
              class="tab"
              :class="{ 'tab-active': activeName === item.name }"
            >
              {{ t(item.titleKey) }}
            </router-link>
          </nav>

          <div class="nav-right">
            <ThemeSwitcher :model-value="themeChoice" @update:model-value="setTheme" />

            <el-select
              :model-value="locale"
              size="small"
              class="lang-select"
              :aria-label="t('language.label')"
              @change="onLanguageChange($event as Locale)"
            >
              <el-option
                v-for="option in languageOptions"
                :key="option.value"
                :value="option.value"
                :label="option.label"
              />
            </el-select>

            <el-tooltip
              v-if="unavailable.length"
              placement="bottom"
              :content="tooltipFor(unavailable)"
            >
              <span class="status-chip status-warn">
                {{ t('app.analyzersUnavailable', unavailable.length) }}
              </span>
            </el-tooltip>

            <span v-if="runningTasks" class="status-chip status-running">
              {{ t('app.tasksRunning', runningTasks) }}
            </span>

            <span v-if="info" class="version mono">{{ info.version }}</span>
          </div>
        </div>
      </header>

      <main class="page">
        <div :key="route.path" class="page-stage">
          <router-view v-slot="{ Component }">
            <component :is="Component" />
          </router-view>
        </div>
      </main>

      <footer class="footer">
        <div class="footer-inner">
          <span>Fizzra {{ info?.version ?? '' }}</span>
          <span class="soft">
            {{ t('app.footerCounts', { projects: info?.projectCount ?? 0, rules: info?.ruleCount ?? 0 }) }}
          </span>
        </div>
      </footer>
    </div>
  </el-config-provider>
</template>

<style scoped>
.shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}

.topnav {
  position: sticky;
  top: 0;
  z-index: 20;
  background: var(--bg);
  border-bottom: 1px solid var(--border);
  box-shadow: 0 4px 12px -4px rgba(0, 0, 0, 0);
  transition: box-shadow 0.25s var(--ease-out);
}

.shell.is-scrolled .topnav {
  box-shadow: 0 4px 12px -4px rgba(0, 0, 0, 0.08);
}

.nav-inner {
  max-width: 1440px;
  margin: 0 auto;
  height: 64px;
  padding: 0 var(--s-lg);
  display: flex;
  align-items: center;
  gap: var(--s-lg);
}

.brand {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  border-bottom: none;
  flex: 0 0 auto;
}

.brand:hover {
  border-bottom: none;
}

/* 品牌标记：墨色圆角方块，中间挖出纸色内芯。用 CSS 画，才能跟随主题 */
.brand-mark {
  width: 18px;
  height: 18px;
  flex: 0 0 auto;
  border-radius: 6px;
  background: var(--text);
  position: relative;
}

.brand-mark::after {
  content: '';
  position: absolute;
  inset: 6px;
  border-radius: 2px;
  background: var(--bg);
}

.brand-text {
  display: flex;
  flex-direction: column;
  line-height: 1.15;
}

.brand-name {
  font: var(--t-title-sm);
  color: var(--text);
}

.brand-sub {
  font: var(--t-caption);
  font-size: 11px;
  color: var(--text-soft);
}

.tabs {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin: 0 auto;
  isolation: isolate;
}

.nav-pill {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  border-radius: var(--r-sm);
  background: var(--surface-card);
  pointer-events: none;
  z-index: 0;
  will-change: transform, width;
}

.tabs.is-ready .nav-pill {
  transition:
    transform 0.28s cubic-bezier(0.34, 1.24, 0.64, 1),
    width 0.26s cubic-bezier(0.22, 1, 0.36, 1),
    opacity 0.16s var(--ease-out);
}

.tab {
  position: relative;
  z-index: 1;
  padding: 6px 14px;
  border-radius: var(--r-sm);
  font: var(--t-nav);
  color: var(--text-muted);
  border-bottom: none;
  transition:
    color 0.18s var(--ease-out),
    background-color 0.18s var(--ease-out),
    transform 0.14s var(--ease-out);
  white-space: nowrap;
}

.tab:hover {
  color: var(--text);
  background: var(--bg-sunken);
  border-bottom: none;
}

.tab:active {
  transform: scale(0.96);
}

.tab-active,
.tab-active:hover {
  background: transparent;
  color: var(--text);
  font-weight: 600;
}

@media (prefers-reduced-motion: reduce) {
  .tabs.is-ready .nav-pill,
  .tab {
    transition: none;
  }
}

.nav-right {
  display: flex;
  align-items: center;
  gap: var(--s-sm);
  flex: 0 0 auto;
}

.lang-select {
  width: 104px;
  flex: 0 0 auto;
}

.status-chip {
  padding: 3px 10px;
  border-radius: var(--r-pill);
  font: var(--t-caption);
  font-size: 12px;
  white-space: nowrap;
}

.status-warn {
  background: var(--sev-warning-bg);
  color: var(--sev-warning);
}

.status-running {
  background: var(--sev-info-bg);
  color: var(--sev-info);
}

.version {
  font-size: 12px;
  color: var(--text-soft);
}

.page {
  flex: 1 1 auto;
  width: 100%;
  max-width: 1440px;
  margin: 0 auto;
  padding: var(--s-lg) var(--s-lg) var(--s-xxl);
}

.page-stage {
  animation: page-fade-in 0.32s var(--ease-out);
}

@keyframes page-fade-in {
  from {
    opacity: 0;
  }
  to {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .page-stage {
    animation: none;
  }
}

.footer {
  border-top: 1px solid var(--border);
  background: var(--surface-soft);
}

.footer-inner {
  max-width: 1440px;
  margin: 0 auto;
  padding: var(--s-md) var(--s-lg);
  display: flex;
  justify-content: space-between;
  gap: var(--s-md);
  font: var(--t-body-sm);
  color: var(--text-muted);
}

@media (max-width: 900px) {
  .nav-inner {
    height: auto;
    padding: var(--s-sm) var(--s-md);
    flex-wrap: wrap;
    gap: var(--s-sm);
  }
  .tabs {
    order: 3;
    width: 100%;
    justify-content: flex-start;
    overflow-x: auto;
  }
  .brand-sub {
    display: none;
  }
  .page {
    padding: var(--s-md) var(--s-md) var(--s-xl);
  }
}

@media (max-width: 640px) {
  .version,
  .status-chip {
    display: none;
  }
}
</style>
