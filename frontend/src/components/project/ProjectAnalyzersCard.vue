<script setup lang="ts">
// 项目设置卡片 3：按分类勾选当前项目启用的分析器，并实时展示本机就绪状态
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'

import type { AnalyzerReadiness, ProjectKind, ProjectModule } from '@/api/types'
import { analyzerAppliesToModules, effectiveProjectModules } from '@/api/format'
import { localizeAnalyzerDescription, localizeAnalyzerSummary } from '@/locales/analyzerText'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'
import { useSystemStore } from '@/stores/system'

const props = defineProps<{
  language: string
  kind: ProjectKind
  modules?: ProjectModule[] | null
  defaultAnalyzers: string[] | null
  saving: boolean
}>()

const emit = defineEmits<{
  save: [analyzers: string[]]
}>()

const { t } = useI18n()
const router = useRouter()
const systemStore = useSystemStore()
const { analyzers: allAnalyzers, loading: loadingSystem } = storeToRefs(systemStore)

type Mode = 'default' | 'custom'
type GroupKey =
  | 'lint'
  | 'correctness'
  | 'security'
  | 'architecture'
  | 'maintainability'
  | 'metrics'
  | 'wails'
  | 'custom'
  | 'other'

const GROUP_ORDER: GroupKey[] = [
  'lint',
  'correctness',
  'security',
  'architecture',
  'maintainability',
  'metrics',
  'wails',
  'custom',
  'other',
]

function categoryToGroup(category: string): GroupKey {
  switch (category) {
    case 'lint':
      return 'lint'
    case 'correctness':
    case 'bugrisk':
      return 'correctness'
    case 'security':
    case 'vulnerability':
      return 'security'
    case 'architecture':
      return 'architecture'
    case 'maintainability':
      return 'maintainability'
    case 'metrics':
      return 'metrics'
    case 'wails':
      return 'wails'
    case 'custom':
      return 'custom'
    default:
      return 'other'
  }
}

const mode = ref<Mode>('default')
const selected = ref<string[]>([])
const stageRef = ref<HTMLElement | null>(null)
const stageTransitioning = ref(false)

function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

function resetStageHeight() {
  const stage = stageRef.value
  if (stage) stage.style.height = ''
  stageTransitioning.value = false
}

// 切换默认/自定义视图时锁定当前高度，再平滑过渡到目标视图高度，避免底部按钮瞬间跳动
function onModeBeforeLeave() {
  if (prefersReducedMotion()) return
  const stage = stageRef.value
  if (!stage) return
  stage.style.height = `${stage.getBoundingClientRect().height}px`
  stageTransitioning.value = true
}

function onModeEnter(el: Element) {
  if (prefersReducedMotion()) return
  const stage = stageRef.value
  if (!stage) return
  const nextHeight = (el as HTMLElement).offsetHeight
  void stage.offsetHeight
  stage.style.height = `${nextHeight}px`
}

const effectiveModules = computed(() =>
  effectiveProjectModules(props.language, props.kind, props.modules),
)

const applicableAnalyzers = computed<AnalyzerReadiness[]>(() =>
  allAnalyzers.value
    .filter((a) => analyzerAppliesToModules(a, effectiveModules.value))
    .map((a) => localizeAnalyzerDescription(a)),
)

const applicableNameSet = computed(() => new Set(applicableAnalyzers.value.map((a) => a.name)))

const readyApplicable = computed(() => applicableAnalyzers.value.filter((a) => a.ready))

const groupedAnalyzers = computed(() => {
  const buckets = new Map<GroupKey, AnalyzerReadiness[]>()
  for (const key of GROUP_ORDER) buckets.set(key, [])
  for (const item of applicableAnalyzers.value) {
    const key = categoryToGroup(item.category)
    buckets.get(key)!.push(item)
  }
  return GROUP_ORDER.map((key) => ({
    key,
    label: t(`project.analyzerGroup.${key}`),
    items: buckets.get(key) ?? [],
  })).filter((group) => group.items.length > 0)
})

function syncFromProps() {
  const saved = (props.defaultAnalyzers ?? []).filter((name) =>
    applicableNameSet.value.size === 0 ? true : applicableNameSet.value.has(name),
  )
  if (saved.length > 0) {
    mode.value = 'custom'
    selected.value = [...saved]
  } else {
    mode.value = 'default'
    selected.value = []
  }
}

watch(
  () => [props.defaultAnalyzers, props.language, props.kind, props.modules] as const,
  () => syncFromProps(),
  { immediate: true, deep: true },
)

// 切换框架或模块后若处于自定义模式，移除不再适用于新模块集合的勾选
watch(applicableNameSet, (valid) => {
  if (valid.size === 0 || mode.value !== 'custom') return
  selected.value = selected.value.filter((name) => valid.has(name))
})

function onModeChange(next: string | number | boolean | undefined) {
  const nextMode: Mode = next === 'custom' ? 'custom' : 'default'
  mode.value = nextMode
  if (nextMode === 'custom' && selected.value.length === 0) {
    // 首次切入自定义模式时预选全部已就绪分析器，方便用户按需减项
    selected.value = readyApplicable.value.map((a) => a.name)
  }
}

function isChecked(name: string): boolean {
  return selected.value.includes(name)
}

function toggleAnalyzer(name: string, checked: string | number | boolean) {
  const want = Boolean(checked)
  if (want) {
    if (!selected.value.includes(name)) selected.value = [...selected.value, name]
  } else {
    selected.value = selected.value.filter((item) => item !== name)
  }
}

function selectAllReady() {
  mode.value = 'custom'
  selected.value = readyApplicable.value.map((a) => a.name)
}

function restoreDefault() {
  mode.value = 'default'
  selected.value = []
}

function summaryText(analyzer: AnalyzerReadiness): string {
  return localizeAnalyzerSummary(analyzer.name) ?? analyzer.description
}

// 与后端已保存值比对，判断是否有未保存改动
const dirty = computed(() => {
  const persisted = [...(props.defaultAnalyzers ?? [])].sort()
  const current = mode.value === 'default' ? [] : [...selected.value].sort()
  if (persisted.length !== current.length) return true
  return persisted.some((name, idx) => name !== current[idx])
})

const canSave = computed(() => {
  if (!dirty.value || props.saving) return false
  if (mode.value === 'custom' && selected.value.length === 0) return false
  return true
})

function submit() {
  if (!canSave.value) return
  emit('save', mode.value === 'default' ? [] : [...selected.value])
}

function goSystemSettings() {
  void router.push({ name: 'system' })
}

const modeOptions = computed(() => [
  { value: 'default' as Mode, label: t('project.analyzersModeDefault') },
  { value: 'custom' as Mode, label: t('project.analyzersModeCustom') },
])

onMounted(() => {
  if (allAnalyzers.value.length === 0) {
    void systemStore.fetch()
  }
})
</script>

<template>
  <section class="card panel analyzers-card stagger-item" :style="{ '--i': 2 }">
    <div class="card-head">
      <div class="head-copy">
        <h3 class="section-title">{{ t('project.analyzersHeading') }}</h3>
        <p class="muted sub">{{ t('project.analyzersSub') }}</p>
      </div>

      <SegmentedSwitch
        :model-value="mode"
        :options="modeOptions"
        tone="accent"
        :aria-label="t('project.analyzersHeading')"
        @change="onModeChange"
      />
    </div>

    <div
      ref="stageRef"
      class="mode-stage"
      :class="{ 'is-transitioning': stageTransitioning }"
    >
      <Transition
        name="mode-fade"
        mode="out-in"
        @before-leave="onModeBeforeLeave"
        @enter="onModeEnter"
        @after-enter="resetStageHeight"
        @leave-cancelled="resetStageHeight"
      >
        <div
          v-if="loadingSystem && applicableAnalyzers.length === 0"
          key="loading"
          class="mode-pane muted loading-hint"
        >
          {{ t('common.loading') }}
        </div>

        <div v-else-if="mode === 'default'" key="default" class="mode-pane default-preview">
          <p class="muted preview-summary">
            {{
              t('project.analyzersDefaultSummary', {
                ready: readyApplicable.length,
                total: applicableAnalyzers.length,
              })
            }}
          </p>
          <div class="chip-list">
            <span
              v-for="item in applicableAnalyzers"
              :key="item.name"
              class="chip"
              :class="{ unavailable: !item.ready }"
              :title="item.ready && item.projectLocal ? t('system.projectLocalHint') : undefined"
            >
              <span class="mono chip-name">{{ item.name }}</span>
              <span v-if="item.kinds?.length" class="chip-kind">
                {{ t('project.analyzersFrameworkBadge') }}
              </span>
              <span
                class="chip-dot"
                :class="item.ready ? (item.projectLocal ? 'project-local' : 'ready') : 'missing'"
              />
            </span>
          </div>
        </div>

        <div v-else key="custom" class="mode-pane custom-pane">
          <div class="custom-toolbar">
            <span class="muted count-text">
              {{
                t('project.analyzersCustomCount', {
                  selected: selected.length,
                  total: applicableAnalyzers.length,
                })
              }}
            </span>
            <div class="custom-actions">
              <el-button size="small" text @click="selectAllReady">
                {{ t('project.analyzersSelectReady') }}
              </el-button>
              <el-button size="small" text @click="restoreDefault">
                {{ t('project.analyzersResetDefault') }}
              </el-button>
            </div>
          </div>

          <div class="groups">
            <div v-for="group in groupedAnalyzers" :key="group.key" class="group">
              <div class="group-title">{{ group.label }}</div>
              <div class="analyzer-grid">
                <label
                  v-for="item in group.items"
                  :key="item.name"
                  class="analyzer-item"
                  :class="{
                    checked: isChecked(item.name),
                    unavailable: !item.ready && !isChecked(item.name),
                  }"
                >
                  <el-checkbox
                    :model-value="isChecked(item.name)"
                    :disabled="!item.ready && !isChecked(item.name)"
                    @change="toggleAnalyzer(item.name, $event)"
                  />
                  <div class="item-body">
                    <div class="item-top">
                      <span class="mono item-name">{{ item.name }}</span>
                      <el-tag
                        v-if="item.kinds?.length"
                        size="small"
                        type="info"
                        effect="plain"
                        class="item-tag"
                      >
                        {{ t('project.analyzersFrameworkBadge') }}
                      </el-tag>
                      <el-tooltip
                        v-if="item.ready && item.projectLocal"
                        placement="top"
                        :content="t('system.projectLocalHint')"
                      >
                        <el-tag type="info" size="small" effect="plain" class="item-tag">
                          {{ t('system.projectLocal') }}
                        </el-tag>
                      </el-tooltip>
                      <el-tag
                        v-else
                        :type="item.ready ? 'success' : 'warning'"
                        size="small"
                        effect="plain"
                        class="item-tag"
                      >
                        {{ item.ready ? t('system.ready') : t('system.unavailable') }}
                      </el-tag>
                    </div>
                    <p class="muted item-desc">{{ summaryText(item) }}</p>
                    <p
                      v-if="!item.ready && item.missingTools?.length"
                      class="muted mono item-missing"
                    >
                      {{ t('project.analyzersMissingTools', { tools: item.missingTools.join(', ') }) }}
                    </p>
                  </div>
                </label>
              </div>
            </div>
          </div>

          <p v-if="selected.length === 0" class="warn-hint">
            {{ t('project.analyzersNeedAtLeastOne') }}
          </p>
        </div>
      </Transition>
    </div>

    <div class="card-foot">
      <el-button type="primary" :disabled="!canSave" :loading="saving" @click="submit">
        {{ t('project.analyzersSave') }}
      </el-button>
      <span class="muted system-note">
        {{ t('project.analyzersSystemHint') }}
        <button type="button" class="link-btn" @click="goSystemSettings">
          {{ t('project.analyzersSystemLink') }}
        </button>
      </span>
    </div>
  </section>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.analyzers-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s-sm) var(--s-md);
  margin-bottom: var(--s-md);
}

.head-copy {
  min-width: 0;
}

.sub {
  font-size: 12px;
  line-height: 1.5;
  margin: 4px 0 0;
}

.mode-switch {
  flex: 0 0 auto;
}

/* 模式切换舞台：配合 JS 钩子做高度平滑过渡，与系统 --ease-out 动效语言保持一致 */
.mode-stage {
  position: relative;
  transition: height 0.28s var(--ease-out);
}

.mode-stage.is-transitioning {
  overflow: hidden;
}

.mode-pane {
  display: flow-root;
}

.mode-fade-enter-active {
  transition:
    opacity 0.24s var(--ease-out),
    transform 0.28s var(--ease-out);
}

.mode-fade-leave-active {
  transition:
    opacity 0.15s var(--ease-out),
    transform 0.16s var(--ease-out);
}

.mode-fade-enter-from {
  opacity: 0;
  transform: translateY(8px);
}

.mode-fade-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

@media (prefers-reduced-motion: reduce) {
  .mode-stage,
  .mode-fade-enter-active,
  .mode-fade-leave-active {
    transition: none;
  }

  .mode-fade-enter-from,
  .mode-fade-leave-to {
    transform: none;
  }
}

.custom-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s-xs) var(--s-md);
  margin-bottom: var(--s-md);
  padding: var(--s-xs) var(--s-sm);
  border: 1px solid var(--border);
  border-radius: var(--r-sm);
  background: var(--bg-sunken);
}

.custom-actions {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.count-text {
  font-size: 12px;
}

.loading-hint {
  font-size: 12px;
  padding: var(--s-sm) 0;
}

.default-preview {
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  padding: var(--s-sm) var(--s-md);
}

.preview-summary {
  font-size: 12px;
  margin: 0 0 10px;
}

.chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: var(--r-pill);
  border: 1px solid var(--card-line);
  background: var(--surface);
  font-size: 12px;
  color: var(--text);
}

.chip.unavailable {
  opacity: 0.58;
}

.chip-name {
  font-size: 12px;
}

.chip-kind {
  font-size: 10px;
  color: var(--text-muted);
}

.chip-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  flex: 0 0 auto;
}

.chip-dot.ready {
  background: var(--ok);
}

.chip-dot.project-local {
  background: var(--info);
}

.chip-dot.missing {
  background: var(--warn);
}

.groups {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
}

.group-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-muted);
  margin-bottom: var(--s-xs);
}

.analyzer-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
  gap: var(--s-xs);
}

.analyzer-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--r-sm);
  background: var(--surface);
  cursor: pointer;
  transition:
    border-color 0.15s var(--ease-out),
    background-color 0.15s var(--ease-out);
}

.analyzer-item :deep(.el-checkbox) {
  height: 20px;
}

.analyzer-item:hover:not(.unavailable) {
  border-color: var(--line-strong);
}

.analyzer-item.checked {
  border-color: var(--card-line);
  background: var(--bg-sunken);
}

.analyzer-item.unavailable {
  opacity: 0.6;
  cursor: not-allowed;
}

.item-body {
  min-width: 0;
  flex: 1;
}

.item-top {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin-bottom: 3px;
}

.item-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.item-tag {
  font-size: 10px;
}

.item-desc {
  margin: 0;
  font-size: 12px;
  line-height: 1.45;
}

.item-missing {
  margin: 4px 0 0;
  font-size: 11px;
}

.warn-hint {
  margin: var(--s-sm) 0 0;
  font-size: 12px;
  color: var(--warn);
}

.card-foot {
  margin-top: var(--s-md);
  padding-top: var(--s-md);
  border-top: 1px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s-sm);
}

.system-note {
  font-size: 12px;
}

.link-btn {
  border: 0;
  padding: 0;
  margin-left: 2px;
  background: transparent;
  color: var(--text);
  font: inherit;
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
}

.link-btn:hover {
  opacity: 0.78;
}
</style>
