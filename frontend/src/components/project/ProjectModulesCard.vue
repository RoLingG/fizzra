<script setup lang="ts">
// 项目设置卡片 1：配置项目框架类型与多语言扫描模块，拆离自原扫描范围卡片以降低单卡信息密度
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { projectApi, reportError } from '@/api/client'
import type { ProjectKind, ProjectModule } from '@/api/types'
import { isExplicitModules, projectFramework } from '@/api/format'
import HelpTip from '@/components/HelpTip.vue'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'
import ProjectModulesEditor from '@/components/project/ProjectModulesEditor.vue'

const props = defineProps<{
  language: string
  kind: ProjectKind
  modules: ProjectModule[] | null
  localPath?: string
  savingKind: boolean
  savingModules: boolean
}>()

const emit = defineEmits<{
  'change-kind': [kind: ProjectKind]
  'save-modules': [payload: { modules: ProjectModule[]; language?: string; kind?: ProjectKind }]
}>()

const { t } = useI18n()

const detectingModules = ref(false)
const draftModules = ref<ProjectModule[]>([])

const hasLocalPath = computed(() => Boolean(props.localPath?.trim()))
const hasExplicitSavedModules = computed(() => isExplicitModules(props.modules))
const frameworkOptions = computed(() => [
  { value: '' as ProjectKind, label: t('project.frameworkPlainGo') },
  { value: 'wails' as ProjectKind, label: t('project.frameworkWails') },
])

// cloneModules 深拷贝模块列表并补全默认路径、语言与框架字段，避免直接修改 props
function cloneModules(list?: ProjectModule[] | null): ProjectModule[] {
  return (list ?? []).map((m) => ({
    path: m.path || '.',
    language: m.language || props.language || 'go',
    kind: m.language === 'go' ? projectFramework(m.kind) : '',
  }))
}

// canonicalModules 归一化模块列表供脏检查与提交使用，单根目录模块收口为空数组
function canonicalModules(list: ProjectModule[]): ProjectModule[] {
  if (!isExplicitModules(list)) return []
  return list.map((m) => ({
    path: m.path || '.',
    language: m.language || 'go',
    kind: m.language === 'go' ? projectFramework(m.kind) : '',
  }))
}

watch(
  () => props.modules,
  (val) => {
    draftModules.value = cloneModules(val)
  },
  { immediate: true, deep: true },
)

// 比对草稿与已落库模块，判断是否需要显示保存/取消操作条
const modulesDirty = computed(() => {
  const persisted = canonicalModules(cloneModules(props.modules))
  const current = canonicalModules(draftModules.value)
  if (persisted.length !== current.length) return true
  return persisted.some(
    (m, i) =>
      m.path !== current[i].path ||
      m.language !== current[i].language ||
      projectFramework(m.kind) !== projectFramework(current[i].kind),
  )
})

// onDraftModulesChange 同步编辑器回传的模块草稿，仅剩根目录单模块时自动收口为空
function onDraftModulesChange(next: ProjectModule[]) {
  if (next.length === 1 && (next[0].path === '' || next[0].path === '.')) {
    draftModules.value = []
    return
  }
  draftModules.value = next
}

// detectModules 调用后端探测本地仓库目录布局并回填模块草稿
async function detectModules() {
  const path = props.localPath?.trim()
  if (!path || detectingModules.value) return
  detectingModules.value = true
  try {
    const detected = await projectApi.detect(path)
    if (isExplicitModules(detected.modules)) {
      draftModules.value = cloneModules(detected.modules)
      ElMessage.success(
        t('project.modulesDetectedDraft', { count: draftModules.value.length }),
      )
    } else {
      draftModules.value = []
      ElMessage.info(
        t('project.modulesDetectedSingle', {
          language: t(`projectsView.language_${detected.language || 'go'}`),
        }),
      )
    }
  } catch (error) {
    reportError(error, t('errors.detectProject'))
  } finally {
    detectingModules.value = false
  }
}

// resetModulesDraft 放弃未保存的模块草稿，恢复为当前已保存配置
function resetModulesDraft() {
  draftModules.value = cloneModules(props.modules)
}

// clearModulesDraft 清空模块草稿以切回单模块扫描模式
function clearModulesDraft() {
  draftModules.value = []
}

// submitModules 归一化模块草稿并同步推导项目主语言与框架，派发给父组件落库
function submitModules() {
  if (props.savingModules || !modulesDirty.value) return
  const normalized = canonicalModules(draftModules.value)
  const payload: { modules: ProjectModule[]; language?: string; kind?: ProjectKind } = {
    modules: normalized,
  }
  if (normalized.length > 0) {
    const primary = normalized.find((m) => m.path === '.') ?? normalized[0]
    payload.language = primary.language
    payload.kind = primary.language === 'go' ? projectFramework(primary.kind) : ''
  }
  emit('save-modules', payload)
}

// onChangeKind 在单模块 Go 项目下切换纯 Go 与 Wails 框架模式
function onChangeKind(value: string | number | boolean | undefined) {
  const next: ProjectKind = value === 'wails' ? 'wails' : ''
  if (next === props.kind) return
  emit('change-kind', next)
}
</script>

<template>
  <section class="card panel modules-card stagger-item" :style="{ '--i': 0 }">
    <div class="card-head head-row">
      <div class="head-copy">
        <div class="title-line">
          <h3 class="section-title">{{ t('project.modulesCardHeading') }}</h3>
          <el-tooltip
            placement="top"
            :content="t('project.modulesHint')"
            popper-class="settings-help-popper"
          >
            <button type="button" class="help-dot" :aria-label="t('project.modulesHint')">?</button>
          </el-tooltip>
        </div>
        <p class="muted sub">{{ t('project.modulesCardSub') }}</p>
      </div>

      <div class="head-actions">
        <el-button
          v-if="hasLocalPath"
          text
          size="small"
          :loading="detectingModules"
          :disabled="savingModules"
          @click="detectModules"
        >
          {{ t('project.modulesDetect') }}
        </el-button>
        <el-button
          v-if="draftModules.length > 0"
          text
          size="small"
          :disabled="savingModules"
          @click="clearModulesDraft"
        >
          {{ t('project.modulesUseSingle') }}
        </el-button>
      </div>
    </div>

    <div class="card-body">
      <div v-if="language === 'go' && !hasExplicitSavedModules" class="framework-row">
        <div class="label-with-help">
          <span class="setting-label">{{ t('project.frameworkLabel') }}</span>
          <HelpTip :content="t('project.frameworkHint')" />
        </div>
        <SegmentedSwitch
          :model-value="kind"
          :options="frameworkOptions"
          tone="accent"
          :disabled="savingKind"
          :aria-label="t('project.frameworkLabel')"
          @change="onChangeKind"
        />
      </div>

      <Transition name="fz-swap">
        <div v-if="draftModules.length === 0" class="single-mode-strip">
          <span class="single-mode-text">
            {{
              t('project.modulesSingleShort', {
                language: t(`projectsView.language_${language || 'go'}`),
              })
            }}
          </span>
        </div>
      </Transition>

      <div class="modules-editor-wrap">
        <ProjectModulesEditor
          :model-value="draftModules"
          :primary-language="language"
          :primary-kind="kind"
          :local-path="localPath"
          :disabled="savingModules || detectingModules"
          @update:model-value="onDraftModulesChange"
        />
      </div>

      <Transition name="fz-swap">
        <div v-if="modulesDirty" class="modules-save-bar">
          <el-button
            type="primary"
            size="small"
            :loading="savingModules"
            @click="submitModules"
          >
            {{ t('project.modulesSave') }}
          </el-button>
          <el-button size="small" :disabled="savingModules" @click="resetModulesDraft">
            {{ t('common.cancel') }}
          </el-button>
        </div>
      </Transition>
    </div>
  </section>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.modules-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.card-head {
  margin-bottom: var(--s-md);
}

.head-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-sm);
  flex-wrap: wrap;
}

.head-copy {
  min-width: 0;
}

.title-line {
  display: flex;
  align-items: center;
  gap: 6px;
}

.sub {
  font-size: 12px;
  line-height: 1.5;
  margin: 4px 0 0;
}

.head-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
}

.card-body {
  display: flex;
  flex-direction: column;
  gap: var(--s-sm);
  flex: 1 1 auto;
}

.framework-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-sm);
  padding: 10px 12px;
  border-radius: var(--r-sm);
  border: 1px solid var(--border);
  background: var(--bg-sunken);
  flex-wrap: wrap;
}

.label-with-help {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.setting-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
}

.help-dot {
  display: inline-grid;
  place-items: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border-radius: 50%;
  border: 1px solid var(--line-strong);
  background: transparent;
  color: var(--text-muted);
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
  flex: none;
  transition:
    border-color 0.15s var(--ease-out),
    color 0.15s var(--ease-out);
}

.help-dot:hover {
  border-color: var(--text);
  color: var(--text);
}

.row-control {
  flex: 0 0 auto;
}

.single-mode-strip {
  padding: 8px 12px;
  border-radius: var(--r-sm);
  border: 1px dashed var(--card-line);
  background: var(--bg-sunken);
}

.single-mode-text {
  font-size: 12px;
  color: var(--text-muted);
}

.modules-editor-wrap {
  display: flex;
  flex-direction: column;
}

.modules-save-bar {
  margin-top: auto;
  padding-top: var(--s-sm);
  border-top: 1px solid var(--border);
  display: flex;
  align-items: center;
  gap: var(--s-xs);
}
</style>
