<script setup lang="ts">
// 新建 / 编辑项目两步向导弹窗：Step 1 填写基础信息与来源，Step 2 选择语言、框架与默认分析器
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'

import { projectApi, reportError } from '@/api/client'
import type { ProjectKind, ProjectLanguage, ProjectSummary } from '@/api/types'
import { analyzerAppliesToProject, projectFramework } from '@/api/format'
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
const formRef = ref<FormInstance>()
const step = ref(1)
const kindGroup = ref<HTMLElement>()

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
  color: '#3b82f6',
  analyzers: [] as string[],
})

watch(
  () => props.open,
  (opened) => {
    if (!opened) return
    step.value = 1
    const p = props.project
    if (p) {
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
        color: p.color || '#3b82f6',
        analyzers: p.defaultAnalyzers ?? [],
      })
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
        color: '#3b82f6',
        analyzers: [],
      })
    }
    void nextTick(() => formRef.value?.clearValidate())
  },
)

// 切换来源时清空另一侧，避免提交残留的路径或地址
function onSourceChange(type: 'local' | 'repo') {
  if (type === 'local') {
    form.repoUrl = ''
    form.branch = ''
  } else {
    form.localPath = ''
  }
}

// 只保留适用于当前语言与框架的分析器，空 languages/kinds 表示不限定
const languageAnalyzers = computed(() =>
  analyzers.value.filter((a) => analyzerAppliesToProject(a, form.language, form.kind)),
)

function pruneIncompatibleAnalyzers(lang: string, kind: string) {
  form.analyzers = form.analyzers.filter((name) => {
    const a = analyzers.value.find((x) => x.name === name)
    return !a || analyzerAppliesToProject(a, lang, kind)
  })
}

// 换语言后清掉不再适用分析器，否则会静默跑出一份零问题报告
function onLanguageChange(lang: string) {
  if (lang !== 'go') form.kind = ''
  pruneIncompatibleAnalyzers(lang, form.kind)
}

function onKindChange(kind: ProjectKind) {
  form.kind = kind
  pruneIncompatibleAnalyzers(form.language, kind)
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

function stepKind(delta: number) {
  const index = kindOptions.findIndex((option) => option.value === form.kind)
  const nextIndex = (index + delta + kindOptions.length) % kindOptions.length
  onKindChange(kindOptions[nextIndex].value)
  kindGroup.value?.querySelectorAll<HTMLElement>('.choice')[nextIndex]?.focus()
}

async function goStep2() {
  const field = form.sourceType === 'repo' ? 'repoUrl' : 'localPath'
  try {
    await formRef.value?.validateField(['name', field])
  } catch {
    return
  }
  step.value = 2
}

async function save() {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return

  saving.value = true
  try {
    const isRepo = form.sourceType === 'repo'
    const payload = {
      name: form.name.trim(),
      description: form.description.trim(),
      // 只提交选中那一侧的来源，另一侧发空串以清掉旧值
      repoUrl: isRepo ? form.repoUrl.trim() : '',
      branch: isRepo ? form.branch.trim() || 'main' : '',
      localPath: isRepo ? '' : form.localPath.trim(),
      language: form.language,
      kind: form.kind,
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
      width="560px"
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

          <div class="section-head">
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

        <div v-show="step === 2" class="pane" :key="'b' + step">
          <div class="section-head">
            <span class="section-title">{{ t('projectsView.formLanguage') }}</span>
            <span class="section-note">{{ t('projectsView.sectionLanguageNote') }}</span>
          </div>

          <el-form-item>
            <el-select v-model="form.language" class="full" @change="onLanguageChange">
              <el-option
                v-for="lang in languageOptions"
                :key="lang"
                :value="lang"
                :label="t(`projectsView.language_${lang}`)"
              />
            </el-select>
          </el-form-item>

          <transition name="collapse">
            <el-form-item v-if="form.language === 'go'" :label="t('projectsView.formKind')">
              <div
                ref="kindGroup"
                class="choice-group"
                role="radiogroup"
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
          </transition>

          <div class="section-head">
            <span class="section-title">{{ t('projectsView.formAnalyzers') }}</span>
            <span class="section-note">{{ t('projectsView.hintAnalyzers') }}</span>
          </div>

          <el-form-item>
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
          </el-form-item>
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
  margin-bottom: 18px;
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
  padding-bottom: 22px;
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
  padding: 26px 28px;
}

:deep(.el-dialog__footer) {
  padding: 20px 28px;
}

:deep(.el-overlay-dialog) {
  display: flex;
  align-items: center;
  justify-content: center;
}

:deep(.el-dialog) {
  margin-top: 0;
  transition:
    height 0.22s cubic-bezier(0.4, 0, 0.2, 1),
    margin 0.22s cubic-bezier(0.4, 0, 0.2, 1);
}

:deep(.el-dialog .el-form-item) {
  --el-form-item-margin-bottom: 16px;
}

:deep(.el-dialog .el-form-item__label) {
  margin-bottom: 8px;
  line-height: 1.4;
  height: auto;
}

:deep(.el-dialog .el-input__wrapper),
:deep(.el-dialog .el-select__wrapper) {
  min-height: 42px;
  padding: 0 13px;
  border-radius: var(--r-sm);
}

:deep(.el-dialog .el-input__inner) {
  font-size: 14px;
}

:deep(.el-dialog .el-textarea__inner) {
  min-height: 72px;
  padding: 11px 13px;
  border-radius: var(--r-sm);
  font-size: 14px;
}

:deep(.el-dialog .el-button) {
  height: 40px;
  padding: 0 24px;
  border-radius: var(--r-pill);
}

.accent-picker {
  width: 20px;
  height: 20px;
  padding: 0;
  align-self: center;
}

:deep(.accent-picker .el-color-picker__trigger) {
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

.choice-group {
  display: flex;
  flex-direction: column;
  width: 100%;
}

.choice {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 14px 16px;
  border: 1px solid var(--card-line);
  border-radius: var(--r-md);
  cursor: pointer;
  margin-bottom: 10px;
  transition:
    border-color 0.15s var(--ease-out),
    background 0.15s var(--ease-out);
}

.choice-group .choice:last-child {
  margin-bottom: 0;
}

.choice:hover {
  border-color: var(--text);
}

.choice.on {
  border-color: var(--text);
  background: var(--bg-sunken);
}

.choice-radio {
  width: 16px;
  height: 16px;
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
}

.choice-sub {
  font-size: 12px;
  color: var(--text-muted);
  margin-top: 2px;
}
</style>
