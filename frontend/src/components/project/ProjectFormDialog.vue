<script setup lang="ts">
// 新建 / 编辑项目两步向导弹窗：Step 1 填写基础信息与来源，Step 2 切换单语言或多模块并可选展开默认分析器
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'

import { projectApi, reportError } from '@/api/client'
import type { ProjectKind, ProjectLanguage, ProjectModule, ProjectSummary } from '@/api/types'
import {
  analyzerAppliesToModules,
  effectiveProjectModules,
  isExplicitModules,
  projectFramework,
} from '@/api/format'
import ProjectModulesEditor from '@/components/project/ProjectModulesEditor.vue'
import { useSystemStore } from '@/stores/system'

const props = defineProps<{
  open: boolean
  project: ProjectSummary | null
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  saved: []
}>()

const { t } = useI18n()
const systemStore = useSystemStore()
const { analyzers } = storeToRefs(systemStore)

const visible = computed({
  get: () => props.open,
  set: (value: boolean) => emit('update:open', value),
})

const editingId = computed(() => props.project?.id ?? null)

// 语言决定运行哪些分析器
const languageOptions: ProjectLanguage[] = ['go', 'rust', 'python', 'javascript', 'java', 'csharp', 'cpp', 'php']

const kindOptions = [
  { value: '' as ProjectKind, title: 'kindGo', note: 'kindGoNote' },
  { value: 'wails' as ProjectKind, title: 'kindWails', note: 'wailsNote' },
]

const saving = ref(false)
const detecting = ref(false)
const detectedNotice = ref('')
const lastDetectedPath = ref('')
const formRef = ref<FormInstance>()
const step = ref(1)
const step2Mode = ref<'single' | 'multi'>('single')
const analyzersOpen = ref(false)
const kindGroup = ref<HTMLElement>()
const modeStageRef = ref<HTMLElement>()
let stageStartHeight = 0

const form = reactive({
  name: '',
  description: '',
  // 两个来源二选一，sourceType 决定提交哪一个
  sourceType: 'local' as 'local' | 'repo',
  repoUrl: '',
  branch: '',
  localPath: '',
  language: 'go' as ProjectLanguage,
  kind: '' as ProjectKind,
  modules: [] as ProjectModule[],
  color: '#3b82f6',
  analyzers: [] as string[],
})

watch(
  () => props.open,
  (opened) => {
    if (!opened) return
    step.value = 1
    analyzersOpen.value = false
    detectedNotice.value = ''
    lastDetectedPath.value = ''
    const p = props.project
    if (p) {
      const normalizedModules = (p.modules ?? []).map((m) => ({
        path: m.path || '.',
        language: m.language || p.language || 'go',
        kind: projectFramework(m.kind),
      }))
      Object.assign(form, {
        name: p.name,
        description: p.description,
        sourceType: p.repoUrl ? 'repo' : 'local',
        repoUrl: p.repoUrl,
        branch: p.branch,
        localPath: p.localPath,
        language: (p.language || 'go') as ProjectLanguage,
        // 历史数据的 kind 字段里存的是语言，经 projectFramework 归一后视为无框架
        kind: projectFramework(p.kind),
        modules: normalizedModules,
        color: p.color || '#3b82f6',
        analyzers: p.defaultAnalyzers ?? [],
      })
      step2Mode.value = isExplicitModules(normalizedModules) ? 'multi' : 'single'
    } else {
      Object.assign(form, {
        name: '',
        description: '',
        sourceType: 'local',
        repoUrl: '',
        branch: '',
        localPath: '',
        language: 'go',
        kind: '',
        modules: [],
        color: '#3b82f6',
        analyzers: [],
      })
      step2Mode.value = 'single'
    }
    void nextTick(() => formRef.value?.clearValidate())
  },
)

// onSourceChange 切换来源时清空另一侧输入，避免提交残留路径或仓库地址
function onSourceChange(type: 'local' | 'repo') {
  detectedNotice.value = ''
  lastDetectedPath.value = ''
  if (type === 'local') {
    form.repoUrl = ''
    form.branch = ''
  } else {
    form.localPath = ''
  }
}

const canDetectLocal = computed(() => form.sourceType === 'local' && Boolean(form.localPath.trim()))
const effectiveModules = computed(() =>
  step2Mode.value === 'multi'
    ? effectiveProjectModules(form.language, form.kind, form.modules)
    : effectiveProjectModules(form.language, form.kind, []),
)

// 只保留适用于当前所有模块语言与框架的分析器，空 languages/kinds 表示不限定
const languageAnalyzers = computed(() =>
  analyzers.value.filter((a) => analyzerAppliesToModules(a, effectiveModules.value)),
)

const analyzersSummaryText = computed(() =>
  form.analyzers.length > 0
    ? t('projectsView.analyzersSelectedSummary', { count: form.analyzers.length })
    : t('projectsView.analyzersDefaultSummary'),
)

// pruneIncompatibleAnalyzers 剔除已勾选但不适用于当前模块集合的分析器
function pruneIncompatibleAnalyzers() {
  const mods = effectiveModules.value
  form.analyzers = form.analyzers.filter((name) => {
    const a = analyzers.value.find((x) => x.name === name)
    return !a || analyzerAppliesToModules(a, mods)
  })
}

// setStep2Mode 在单语言项目与多模块仓库视图间切换，并保留已有模块草稿以便误点切回
function setStep2Mode(mode: 'single' | 'multi') {
  if (step2Mode.value === mode) return
  step2Mode.value = mode
  pruneIncompatibleAnalyzers()
}

// onModeBeforeLeave 在模式面板离场前锁定外层容器高度，准备做平滑高度插值
function onModeBeforeLeave() {
  const stage = modeStageRef.value
  if (!stage) return
  stageStartHeight = stage.offsetHeight
  stage.style.height = `${stageStartHeight}px`
  stage.style.overflow = 'hidden'
}

// onModeEnter 在新面板入场时测量目标高度并平滑过渡容器高度，避免弹窗跳变
function onModeEnter(el: Element) {
  const stage = modeStageRef.value
  if (!stage) return
  const targetHeight = (el as HTMLElement).offsetHeight
  if (!targetHeight || targetHeight === stageStartHeight) return
  stage.style.transition = 'height 0.26s cubic-bezier(0.16, 1, 0.3, 1)'
  requestAnimationFrame(() => {
    stage.style.height = `${targetHeight}px`
  })
}

// onModeAfterEnter 在高度过渡结束后恢复容器自适应高度
function onModeAfterEnter() {
  const stage = modeStageRef.value
  if (!stage) return
  stage.style.height = ''
  stage.style.overflow = ''
  stage.style.transition = ''
}

// onLanguageChange 切换主语言时重置非 Go 框架并清理不适用分析器
function onLanguageChange(lang: string) {
  if (lang !== 'go') form.kind = ''
  pruneIncompatibleAnalyzers()
}

// onKindChange 切换 Go 框架类型并重新过滤已选分析器
function onKindChange(kind: ProjectKind) {
  form.kind = kind
  pruneIncompatibleAnalyzers()
}

// onModulesChange 同步多模块编辑结果并推导主语言，删至仅剩根目录单模块时自动切回单语言视图
function onModulesChange(next: ProjectModule[]) {
  detectedNotice.value = ''
  if (next.length === 1 && (next[0].path === '' || next[0].path === '.')) {
    form.language = (next[0].language || 'go') as ProjectLanguage
    form.kind = form.language === 'go' ? projectFramework(next[0].kind) : ''
    form.modules = []
    step2Mode.value = 'single'
  } else {
    form.modules = next.map((m) => ({
      path: m.path || '.',
      language: m.language || 'go',
      kind: m.language === 'go' ? projectFramework(m.kind) : '',
    }))
    if (form.modules.length > 0) {
      const rootMod = form.modules.find((m) => m.path === '.') ?? form.modules[0]
      form.language = (rootMod.language || 'go') as ProjectLanguage
      form.kind = form.language === 'go' ? projectFramework(rootMod.kind) : ''
    }
  }
  pruneIncompatibleAnalyzers()
}

// runDetect 调用后端探测本地仓库的语言与多模块结构，silent 为 true 时静默失败不弹窗
async function runDetect(silent: boolean) {
  const path = form.localPath.trim()
  if (!path || form.sourceType !== 'local' || detecting.value) return
  detecting.value = true
  try {
    const detected = await projectApi.detect(path)
    lastDetectedPath.value = path
    form.language = (detected.language || 'go') as ProjectLanguage
    form.kind = form.language === 'go' ? projectFramework(detected.kind) : ''
    if (isExplicitModules(detected.modules)) {
      form.modules = detected.modules.map((m) => ({
        path: m.path || '.',
        language: m.language || 'go',
        kind: m.language === 'go' ? projectFramework(m.kind) : '',
      }))
      step2Mode.value = 'multi'
      detectedNotice.value = t('projectsView.detectedModulesSummary', {
        count: form.modules.length,
      })
    } else {
      form.modules = []
      step2Mode.value = 'single'
      detectedNotice.value = t('projectsView.detectedSingleSummary', {
        language: t(`projectsView.language_${form.language}`),
      })
    }
    pruneIncompatibleAnalyzers()
    if (!silent) {
      ElMessage.success(detectedNotice.value)
    }
  } catch (error) {
    if (!silent) {
      reportError(error, t('errors.detectProject'))
    }
  } finally {
    detecting.value = false
  }
}

// 用 computed 才能在切换语言后重建
const rules = computed<FormRules>(() => ({
  name: [
    { required: true, message: t('projectsView.validateNameRequired'), trigger: 'blur' },
    { min: 2, message: t('projectsView.validateNameLength'), trigger: 'blur' },
  ],
  localPath: [
    {
      validator: (_rule, value, callback) => {
        if (form.sourceType === 'local' && !value) {
          callback(new Error(t('projectsView.validateSource')))
          return
        }
        callback()
      },
      trigger: 'blur',
    },
  ],
  repoUrl: [
    {
      validator: (_rule, value, callback) => {
        if (form.sourceType === 'repo' && !value) {
          callback(new Error(t('projectsView.validateSource')))
          return
        }
        callback()
      },
      trigger: 'blur',
    },
  ],
}))

// stepKind 支持在框架单选组中通过方向键循环切换 Go 与 Wails
function stepKind(delta: number) {
  const index = kindOptions.findIndex((option) => option.value === form.kind)
  const nextIndex = (index + delta + kindOptions.length) % kindOptions.length
  onKindChange(kindOptions[nextIndex].value)
  kindGroup.value?.querySelectorAll<HTMLElement>('.choice')[nextIndex]?.focus()
}

// goStep2 校验 Step 1 必填项后进入 Step 2，并在新建本地项目时自动执行静默识别
async function goStep2() {
  const field = form.sourceType === 'repo' ? 'repoUrl' : 'localPath'
  try {
    await formRef.value?.validateField(['name', field])
  } catch {
    return
  }
  step.value = 2
  // 新建本地项目首次进入第 2 步时自动识别语言与多模块布局，失败静默不阻断手工选择
  if (
    !editingId.value &&
    form.sourceType === 'local' &&
    form.localPath.trim() &&
    form.localPath.trim() !== lastDetectedPath.value
  ) {
    void runDetect(true)
  }
}

// save 校验并提交新建或编辑项目请求，按当前所选模式决定是否提交显式模块列表
async function save() {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return

  saving.value = true
  try {
    const isRepo = form.sourceType === 'repo'
    const normalizedModules =
      step2Mode.value === 'multi' && isExplicitModules(form.modules)
        ? form.modules.map((m) => ({
            path: m.path || '.',
            language: m.language || 'go',
            kind: m.language === 'go' ? projectFramework(m.kind) : '',
          }))
        : []

    const payload = {
      name: form.name.trim(),
      description: form.description.trim(),
      // 只提交选中那一侧的来源，另一侧发空串以清掉旧值
      repoUrl: isRepo ? form.repoUrl.trim() : '',
      branch: isRepo ? form.branch.trim() || 'main' : '',
      localPath: isRepo ? '' : form.localPath.trim(),
      language: form.language,
      kind: form.kind,
      modules: normalizedModules,
      color: form.color,
      analyzers: form.analyzers,
    }

    if (editingId.value) {
      await projectApi.update(editingId.value, payload)
      ElMessage.success(t('projectsView.updated'))
    } else {
      await projectApi.create(payload)
      ElMessage.success(t('projectsView.registered'))
    }
    visible.value = false
    emit('saved')
  } catch (error) {
    reportError(error, t('errors.saveProject'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <!-- 外层用 display: contents 承载 scoped 属性，既保证 :deep(.el-dialog*) 命中，又不在父容器 flex 布局中占位 -->
  <div class="project-form-host">
    <el-dialog
      v-model="visible"
      :title="editingId ? t('projectsView.editTitle') : t('projectsView.addTitle')"
      width="640px"
      :close-on-click-modal="false"
    >
      <template #header="{ titleId, titleClass }">
        <div class="dialog-head">
          <div class="dialog-head-main">
            <span :id="titleId" :class="titleClass" class="dialog-title">
              {{ editingId ? t('projectsView.editTitle') : t('projectsView.addTitle') }}
            </span>
            <el-color-picker
              v-model="form.color"
              class="accent-picker"
              :aria-label="t('projectsView.formAccentLabel')"
            />
          </div>
          <button
            type="button"
            class="dialog-close"
            :aria-label="t('common.close')"
            @click="visible = false"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
      </template>

      <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
        <div class="steps">
          <div class="step" :class="{ on: step === 1, done: step > 1 }">
            <span class="step-num">1</span>{{ t('projectsView.stepSource') }}
          </div>
          <div class="step" :class="{ on: step === 2 }">
            <span class="step-num">2</span>{{ t('projectsView.stepStack') }}
          </div>
        </div>

        <div v-show="step === 1" class="pane" :key="'a' + step">
          <div class="section-head">
            <span class="section-title">{{ t('projectsView.sectionBasic') }}</span>
            <span class="section-note">{{ t('projectsView.sectionBasicNote') }}</span>
          </div>

          <el-form-item :label="t('projectsView.formName')" prop="name">
            <el-input v-model="form.name" :placeholder="t('projectsView.phName')" />
          </el-form-item>

          <el-form-item :label="t('projectsView.formDescription')">
            <el-input
              v-model="form.description"
              type="textarea"
              :rows="2"
              :placeholder="t('projectsView.phOptional')"
            />
          </el-form-item>

          <div class="section-head section-divider">
            <span class="section-title">{{ t('projectsView.stepSource') }}</span>
            <span class="section-note">{{ t('projectsView.sectionSourceNote') }}</span>
          </div>

          <el-form-item>
            <el-radio-group v-model="form.sourceType" @change="onSourceChange">
              <el-radio-button value="local">{{ t('projectsView.sourceLocal') }}</el-radio-button>
              <el-radio-button value="repo">{{ t('projectsView.sourceRepo') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>

          <el-form-item
            v-if="form.sourceType === 'local'"
            :label="t('projectsView.formLocalPath')"
            prop="localPath"
          >
            <el-input v-model="form.localPath" :placeholder="t('projectsView.phLocalPath')" />
            <div class="field-hint muted">{{ t('projectsView.hintLocalPath') }}</div>
          </el-form-item>

          <template v-else>
            <el-form-item :label="t('projectsView.formRepoUrl')" prop="repoUrl">
              <el-input v-model="form.repoUrl" :placeholder="t('projectsView.phRepoUrl')" />
              <div class="field-hint muted">{{ t('projectsView.hintRepoUrl') }}</div>
            </el-form-item>

            <el-form-item :label="t('projectsView.formBranchOptional')">
              <el-input
                v-model="form.branch"
                :placeholder="t('projectsView.phBranchOptional')"
              />
            </el-form-item>
          </template>
        </div>

        <div v-show="step === 2" class="pane step2-pane" :key="'b' + step">
          <div class="mode-bar">
            <div class="mode-seg" role="tablist">
              <button
                type="button"
                role="tab"
                class="seg-btn"
                :class="{ active: step2Mode === 'single' }"
                :aria-selected="step2Mode === 'single'"
                @click="setStep2Mode('single')"
              >
                {{ t('projectsView.modeSingle') }}
              </button>
              <button
                type="button"
                role="tab"
                class="seg-btn"
                :class="{ active: step2Mode === 'multi' }"
                :aria-selected="step2Mode === 'multi'"
                @click="setStep2Mode('multi')"
              >
                {{ t('projectsView.modeMulti') }}
                <span v-if="form.modules.length > 0" class="seg-badge">{{ form.modules.length }}</span>
              </button>
            </div>

            <el-button
              v-if="canDetectLocal"
              size="small"
              :loading="detecting"
              @click="runDetect(false)"
            >
              {{ t('projectsView.detectModulesBtn') }}
            </el-button>
          </div>

          <Transition name="collapse">
            <p v-if="detectedNotice" class="detected-banner">{{ detectedNotice }}</p>
          </Transition>

          <div ref="modeStageRef" class="mode-stage">
            <Transition
              name="mode-swap"
              mode="out-in"
              @before-leave="onModeBeforeLeave"
              @enter="onModeEnter"
              @after-enter="onModeAfterEnter"
            >
              <div v-if="step2Mode === 'single'" key="single" class="panel-surface">
                <div class="panel-head">
                  <span class="panel-title">{{ t('projectsView.formLanguage') }}</span>
                  <el-tooltip
                    :content="t('projectsView.sectionLanguageNote')"
                    placement="top"
                    popper-class="settings-help-popper"
                  >
                    <button
                      type="button"
                      class="help-dot"
                      :aria-label="t('projectsView.sectionLanguageNote')"
                    >
                      ?
                    </button>
                  </el-tooltip>
                </div>

                <el-form-item class="panel-item">
                  <el-select v-model="form.language" class="full" @change="onLanguageChange">
                    <el-option
                      v-for="lang in languageOptions"
                      :key="lang"
                      :value="lang"
                      :label="t(`projectsView.language_${lang}`)"
                    />
                  </el-select>
                </el-form-item>

                <Transition name="collapse">
                  <el-form-item
                    v-if="form.language === 'go'"
                    :label="t('projectsView.formKind')"
                    class="panel-item panel-item-last"
                  >
                    <div
                      ref="kindGroup"
                      class="choice-grid"
                      role="radiogroup"
                      @keydown.left.prevent="stepKind(-1)"
                      @keydown.right.prevent="stepKind(1)"
                      @keydown.up.prevent="stepKind(-1)"
                      @keydown.down.prevent="stepKind(1)"
                    >
                      <div
                        v-for="option in kindOptions"
                        :key="option.value"
                        class="choice"
                        :class="{ on: form.kind === option.value }"
                        role="radio"
                        :aria-checked="form.kind === option.value"
                        :tabindex="form.kind === option.value ? 0 : -1"
                        @click="onKindChange(option.value)"
                        @keydown.enter="onKindChange(option.value)"
                        @keydown.space.prevent="onKindChange(option.value)"
                      >
                        <span class="choice-radio" />
                        <div class="choice-body">
                          <div class="choice-title">{{ t(`projectsView.${option.title}`) }}</div>
                          <div class="choice-sub">{{ t(`projectsView.${option.note}`) }}</div>
                        </div>
                      </div>
                    </div>
                  </el-form-item>
                </Transition>
              </div>

              <div v-else key="multi" class="panel-surface">
                <div class="panel-head">
                  <span class="panel-title">{{ t('project.modulesLabel') }}</span>
                  <el-tooltip
                    :content="t('projectsView.sectionModulesNote')"
                    placement="top"
                    popper-class="settings-help-popper"
                  >
                    <button
                      type="button"
                      class="help-dot"
                      :aria-label="t('projectsView.sectionModulesNote')"
                    >
                      ?
                    </button>
                  </el-tooltip>
                </div>

                <p v-if="form.modules.length === 0" class="multi-empty muted">
                  {{ t('projectsView.multiEmptyHint') }}
                </p>

                <ProjectModulesEditor
                  :model-value="form.modules"
                  :primary-language="form.language"
                  :primary-kind="form.kind"
                  :local-path="form.sourceType === 'local' ? form.localPath : ''"
                  :disabled="detecting || saving"
                  @update:model-value="onModulesChange"
                />
              </div>
            </Transition>
          </div>

          <div class="adv-box" :class="{ open: analyzersOpen }">
            <button
              type="button"
              class="adv-head"
              :aria-expanded="analyzersOpen"
              @click="analyzersOpen = !analyzersOpen"
            >
              <span class="adv-head-left">
                <span class="adv-title">{{ t('projectsView.formAnalyzers') }}</span>
                <span class="adv-pill" :class="{ pinned: form.analyzers.length > 0 }">
                  {{ analyzersSummaryText }}
                </span>
              </span>
              <svg
                class="adv-chevron"
                viewBox="0 0 20 20"
                fill="none"
                stroke="currentColor"
                stroke-width="1.8"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="m5 7.5 5 5 5-5" />
              </svg>
            </button>

            <div class="adv-collapse" :class="{ open: analyzersOpen }">
              <div class="adv-collapse-inner">
                <div class="adv-body">
                  <el-select
                    v-model="form.analyzers"
                    multiple
                    :placeholder="t('projectsView.phAnalyzers')"
                    class="full"
                  >
                    <el-option
                      v-for="analyzer in languageAnalyzers"
                      :key="analyzer.name"
                      :value="analyzer.name"
                      :label="analyzer.name"
                      :disabled="!analyzer.ready"
                    >
                      <span class="option">
                        <span>{{ analyzer.name }}</span>
                        <span v-if="!analyzer.ready" class="muted option-note">
                          {{ t('projectsView.needsTools', { tools: (analyzer.missingTools ?? []).join(', ') }) }}
                        </span>
                        <span v-else-if="analyzer.projectLocal" class="muted option-note">
                          {{ analyzer.category }} · {{ t('system.projectLocal') }}
                        </span>
                        <span v-else class="muted option-note">{{ analyzer.category }}</span>
                      </span>
                    </el-option>
                  </el-select>
                  <div class="field-hint muted">{{ t('projectsView.hintAnalyzers') }}</div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </el-form>

      <template #footer>
        <el-button v-if="step === 1" @click="visible = false">{{ t('common.cancel') }}</el-button>
        <el-button v-else @click="step = 1">{{ t('projectsView.prevStep') }}</el-button>
        <el-button v-if="step === 1" type="primary" @click="goStep2">
          {{ t('projectsView.nextStep') }}
        </el-button>
        <el-button v-else type="primary" :loading="saving" @click="save">
          {{ editingId ? t('common.save') : t('projectsView.addProject') }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.project-form-host {
  display: contents;
}

.full {
  width: 100%;
}

:deep(.el-form-item__content) {
  column-gap: 8px;
}

:deep(.el-color-picker__color-inner) {
  border-radius: 6px;
}

.field-hint {
  font-size: 12px;
  line-height: 1.5;
  margin-top: 7px;
}

.option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-sm);
}

.option-note {
  font-size: 11px;
}

.section-head {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-bottom: 16px;
}

.section-divider {
  margin-top: 6px;
  padding-top: 18px;
  border-top: 1px solid var(--border);
}

.section-title {
  flex: none;
  white-space: nowrap;
  font-size: 15px;
  font-weight: 640;
  color: var(--text);
}

.section-note {
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-muted);
}

.step2-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.mode-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.mode-seg {
  display: inline-flex;
  align-items: center;
  padding: 3px;
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
  gap: 2px;
}

.seg-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  font-size: 13px;
  font-weight: 500;
  padding: 6px 14px;
  border-radius: calc(var(--r-md) - 3px);
  cursor: pointer;
  transition:
    background 0.18s var(--ease-out),
    color 0.18s var(--ease-out),
    box-shadow 0.18s var(--ease-out);
}

.seg-btn:hover:not(.active) {
  color: var(--text);
}

.seg-btn.active {
  background: var(--bg);
  color: var(--text);
  font-weight: 600;
  box-shadow: var(--shadow-sm);
}

.seg-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: var(--r-pill);
  font-size: 11px;
  font-weight: 600;
  background: var(--surface-soft);
  color: var(--text-body);
}

.seg-btn.active .seg-badge {
  background: var(--bg-sunken);
  color: var(--text);
}

.detected-banner {
  margin: 0;
  padding: 8px 12px;
  border-radius: var(--r-sm);
  border: 1px solid var(--border);
  background: var(--surface-soft);
  font-size: 12px;
  line-height: 1.45;
  color: var(--text-body);
}

.mode-stage {
  position: relative;
}

.panel-surface {
  padding: 15px 16px;
  border-radius: var(--r-md);
  border: 1px solid var(--border);
  background: var(--bg-sunken);
}

.panel-surface :deep(.el-select__wrapper),
.panel-surface :deep(.el-input__wrapper) {
  background-color: var(--bg);
}

.panel-surface :deep(.module-row) {
  background: var(--bg);
}

.panel-head {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 12px;
}

.panel-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.help-dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border-radius: 50%;
  border: 1px solid var(--line-strong);
  background: var(--bg);
  color: var(--text-muted);
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
  transition:
    border-color 0.15s var(--ease-out),
    color 0.15s var(--ease-out);
}

.help-dot:hover {
  border-color: var(--text);
  color: var(--text);
}

.panel-item {
  --el-form-item-margin-bottom: 14px;
}

.panel-item:last-child,
.panel-item-last {
  --el-form-item-margin-bottom: 0;
  margin-bottom: 0;
}

.multi-empty {
  margin: 0 0 10px;
  font-size: 12px;
  line-height: 1.5;
}

/* 单语言 ↔ 多模块面板切换动效 */
.mode-swap-enter-active,
.mode-swap-leave-active {
  transition:
    opacity 0.18s cubic-bezier(0.16, 1, 0.3, 1),
    transform 0.2s cubic-bezier(0.16, 1, 0.3, 1);
}

.mode-swap-enter-from {
  opacity: 0;
  transform: translateY(6px);
}

.mode-swap-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

/* 可折叠的默认分析器区块 */
.adv-box {
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg);
  overflow: hidden;
  transition: border-color 0.18s var(--ease-out);
}

.adv-box.open {
  border-color: var(--line-strong);
}

.adv-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  padding: 11px 14px;
  border: 0;
  background: transparent;
  cursor: pointer;
  color: var(--text);
  text-align: left;
  transition: background 0.15s var(--ease-out);
}

.adv-head:hover {
  background: var(--surface-soft);
}

.adv-head-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.adv-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.adv-pill {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
  color: var(--text-muted);
}

.adv-pill.pinned {
  color: var(--text);
  font-weight: 500;
  border: 1px solid var(--line-strong);
}

.adv-chevron {
  width: 16px;
  height: 16px;
  flex: none;
  color: var(--text-muted);
  transition: transform 0.22s cubic-bezier(0.16, 1, 0.3, 1);
}

.adv-box.open .adv-chevron {
  transform: rotate(180deg);
}

.adv-collapse {
  display: grid;
  grid-template-rows: 0fr;
  transition: grid-template-rows 0.24s cubic-bezier(0.16, 1, 0.3, 1);
}

.adv-collapse.open {
  grid-template-rows: 1fr;
}

.adv-collapse-inner {
  overflow: hidden;
}

.adv-body {
  padding: 2px 14px 14px;
  border-top: 1px solid var(--border);
  padding-top: 12px;
}

.pane {
  animation: pane-in 0.2s cubic-bezier(0.4, 0, 0.2, 1);
}

@keyframes pane-in {
  from {
    opacity: 0;
    transform: translateY(6px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

.steps {
  display: flex;
  gap: 28px;
  margin-bottom: 20px;
  padding-bottom: 20px;
  border-bottom: 1px solid var(--border);
}

.collapse-enter-active,
.collapse-leave-active {
  overflow: hidden;
  transition:
    max-height 0.22s cubic-bezier(0.4, 0, 0.2, 1),
    margin 0.22s cubic-bezier(0.4, 0, 0.2, 1),
    opacity 0.16s var(--ease-out);
}

.collapse-enter-from,
.collapse-leave-to {
  max-height: 0 !important;
  margin-bottom: 0 !important;
  opacity: 0;
}

.collapse-enter-to,
.collapse-leave-from {
  max-height: 260px;
}

.step {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: var(--text-soft);
  transition: color 0.15s var(--ease-out);
}

.step.on {
  color: var(--text);
  font-weight: 600;
}

.step.done {
  color: var(--text-muted);
}

.step-num {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  border: 1px solid var(--line-strong);
  display: grid;
  place-items: center;
  font-size: 12px;
  font-weight: 600;
  transition:
    background 0.15s var(--ease-out),
    border-color 0.15s var(--ease-out),
    color 0.15s var(--ease-out);
}

.step.on .step-num,
.step.done .step-num {
  background: var(--text);
  color: var(--bg);
  border-color: var(--text);
}

.dialog-head {
  display: flex;
  align-items: center;
  gap: 12px;
}

.dialog-head-main {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: 1;
  min-width: 0;
}

.dialog-title {
  line-height: 1.2;
}

.dialog-close {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border: 0;
  border-radius: 50%;
  background: none;
  cursor: pointer;
  color: var(--text-muted);
  padding: 0;
  margin-left: auto;
  transition:
    background 0.15s var(--ease-out),
    color 0.15s var(--ease-out);
}

.dialog-close:hover {
  background: var(--bg-sunken);
  color: var(--text);
}

.dialog-close svg {
  width: 18px;
  height: 18px;
}

:deep(.el-dialog__headerbtn) {
  display: none;
}

:deep(.el-dialog__header) {
  padding: 26px 28px 0;
  margin-right: 0;
}

:deep(.el-dialog__body) {
  padding: 24px 28px;
}

:deep(.el-dialog__footer) {
  padding: 18px 28px 22px;
}

:deep(.el-overlay-dialog) {
  display: flex;
  align-items: center;
  justify-content: center;
}

:deep(.el-dialog) {
  margin-top: 0;
  max-width: calc(100vw - 32px);
}

:deep(.el-dialog .el-form-item) {
  --el-form-item-margin-bottom: 16px;
}

:deep(.el-dialog .el-form-item__label) {
  margin-bottom: 8px;
  line-height: 1.4;
  height: auto;
}

:deep(.el-dialog .el-input:not(.el-input--small) .el-input__wrapper),
:deep(.el-dialog .el-select:not(.el-select--small) .el-select__wrapper) {
  min-height: 40px;
  padding: 0 13px;
  border-radius: var(--r-sm);
}

:deep(.el-dialog .el-input:not(.el-input--small) .el-input__inner) {
  font-size: 14px;
}

:deep(.el-dialog .el-textarea__inner) {
  min-height: 70px;
  padding: 10px 13px;
  border-radius: var(--r-sm);
  font-size: 14px;
}

:deep(.el-dialog .el-button:not(.el-button--small)) {
  height: 40px;
  padding: 0 24px;
  border-radius: var(--r-pill);
}

:deep(.accent-picker.el-color-picker) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  padding: 0;
  line-height: 1;
  flex: none;
  align-self: center;
}

:deep(.accent-picker .el-color-picker__trigger) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border-radius: 50%;
  border-color: var(--card-line);
}

:deep(.accent-picker .el-color-picker__color) {
  border-radius: 50%;
  border: 0;
}

:deep(.accent-picker .el-color-picker__color-inner) {
  border-radius: 50%;
}

.choice-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  width: 100%;
}

.choice {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 12px 14px;
  border: 1px solid var(--card-line);
  border-radius: var(--r-md);
  background: var(--bg);
  cursor: pointer;
  transition:
    border-color 0.15s var(--ease-out),
    background 0.15s var(--ease-out);
}

.choice:hover {
  border-color: var(--text);
}

.choice.on {
  border-color: var(--text);
  box-shadow: inset 0 0 0 1px var(--text);
}

.choice-radio {
  width: 15px;
  height: 15px;
  margin-top: 2px;
  border-radius: 50%;
  border: 1.5px solid var(--line-strong);
  flex: none;
  transition: border-color 0.15s var(--ease-out);
}

.choice.on .choice-radio {
  border-color: var(--text);
  border-width: 4px;
}

.choice-body {
  flex: 1;
  min-width: 0;
}

.choice-title {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.3;
  color: var(--text);
}

.choice-sub {
  font-size: 12px;
  line-height: 1.45;
  color: var(--text-muted);
  margin-top: 3px;
}

@media (max-width: 560px) {
  .choice-grid {
    grid-template-columns: 1fr;
  }
}

@media (prefers-reduced-motion: reduce) {
  .mode-swap-enter-active,
  .mode-swap-leave-active,
  .adv-collapse,
  .adv-chevron,
  .pane {
    transition: none;
    animation: none;
  }
}
</style>
