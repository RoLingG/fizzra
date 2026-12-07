<script setup lang="ts">
// 新建 / 编辑自定义规则弹窗：宽屏双栏布局（左栏基本信息与修复建议，右栏等宽匹配表达式与路径范围）
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { reportError, ruleApi } from '@/api/client'
import type { Rule, Severity } from '@/api/types'
import { SEVERITY_ORDER } from '@/api/format'
import { useFormat } from '@/composables/useFormat'

const props = defineProps<{
  open: boolean
  rule: Rule | null
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  saved: []
}>()

const { t } = useI18n()
const { severityLabel } = useFormat()

const visible = computed({
  get: () => props.open,
  set: (value: boolean) => emit('update:open', value),
})

const editingId = computed(() => props.rule?.id ?? null)

const saving = ref(false)
const formRef = ref<FormInstance>()
const patternError = ref('')

const form = reactive({
  name: '',
  severity: 'warning' as Severity,
  message: '',
  advice: '',
  patterns: '',
  paths: '',
  exclude: '',
  enabled: true,
})

// 用 computed 才能在切换语言后重建
const formRules = computed<FormRules>(() => ({
  name: [{ required: true, message: t('rulesView.validateName'), trigger: 'blur' }],
  severity: [{ required: true, message: t('rulesView.validateSeverity'), trigger: 'change' }],
}))

watch(
  () => props.open,
  (opened) => {
    if (!opened) return
    const r = props.rule
    if (r) {
      Object.assign(form, {
        name: r.name,
        severity: r.severity,
        message: r.message,
        advice: r.advice,
        patterns: (r.patterns ?? []).join('\n'),
        paths: (r.paths ?? []).join('\n'),
        exclude: (r.exclude ?? []).join('\n'),
        enabled: r.enabled,
      })
    } else {
      Object.assign(form, {
        name: '',
        severity: 'warning',
        message: '',
        advice: '',
        patterns: '',
        paths: '**/*.go',
        exclude: '',
        enabled: true,
      })
    }
    patternError.value = ''
    void nextTick(() => formRef.value?.clearValidate())
  },
)

function lines(value: string): string[] {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
}

// 前端预校验只为给出精确错误，服务端仍是权威
function validatePatterns(): boolean {
  const patterns = lines(form.patterns)
  if (!patterns.length) {
    patternError.value = t('rulesView.validatePatterns')
    return false
  }
  for (const pattern of patterns) {
    try {
      new RegExp(pattern)
    } catch (error) {
      patternError.value = t('rulesView.validatePatternInvalid', {
        pattern,
        message: (error as Error).message,
      })
      return false
    }
  }
  patternError.value = ''
  return true
}

async function save() {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return
  if (!validatePatterns()) return

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      severity: form.severity,
      message: form.message.trim(),
      advice: form.advice.trim(),
      patterns: lines(form.patterns),
      paths: lines(form.paths),
      exclude: lines(form.exclude),
      enabled: form.enabled,
    }

    if (editingId.value) {
      await ruleApi.update(editingId.value, payload)
      ElMessage.success(t('rulesView.updated'))
    } else {
      await ruleApi.create(payload)
      ElMessage.success(t('rulesView.created'))
    }
    visible.value = false
    emit('saved')
  } catch (error) {
    reportError(error, t('errors.saveRule'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <!-- 外层用 display: contents 承载 scoped 属性，既保证 :deep(.el-dialog*) 命中，又不在父容器 flex 布局中占位 -->
  <div class="rule-form-host">
    <el-dialog
      v-model="visible"
      :title="editingId ? t('rulesView.editTitle') : t('rulesView.newTitle')"
      width="880px"
      :close-on-click-modal="false"
    >
      <template #header="{ titleId, titleClass }">
        <div class="dialog-head">
          <div class="dialog-head-main">
            <span :id="titleId" :class="titleClass" class="dialog-title">
              {{ editingId ? t('rulesView.editTitle') : t('rulesView.newTitle') }}
            </span>
            <label class="dialog-enabled">
              <el-switch v-model="form.enabled" size="small" />
              <span class="dialog-enabled-text">
                {{ form.enabled ? t('rulesView.enabled') : t('rulesView.disabled') }}
              </span>
            </label>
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

      <el-form ref="formRef" :model="form" :rules="formRules" label-position="top" class="rule-form">
        <div class="rule-columns">
          <!-- 左栏：规则标识与修复建议 -->
          <div class="rule-col rule-col-meta">
            <div class="section-head">
              <span class="section-title">{{ t('rulesView.sectionBasic') }}</span>
              <span class="section-note">{{ t('rulesView.sectionBasicNote') }}</span>
            </div>

            <div class="grid-2">
              <el-form-item :label="t('rulesView.formName')" prop="name">
                <el-input
                  v-model="form.name"
                  :disabled="editingId !== null"
                  :placeholder="t('rulesView.phName')"
                />
              </el-form-item>
              <el-form-item :label="t('rulesView.formSeverity')" prop="severity">
                <el-select v-model="form.severity" class="full">
                  <el-option v-for="sev in SEVERITY_ORDER" :key="sev" :label="severityLabel(sev)" :value="sev" />
                </el-select>
              </el-form-item>
            </div>

            <el-form-item :label="t('rulesView.formMessage')">
              <el-input v-model="form.message" :placeholder="t('rulesView.phMessage')" />
            </el-form-item>

            <div class="section-head section-gap">
              <span class="section-title">{{ t('rulesView.formAdvice') }}</span>
              <span class="section-note">{{ t('rulesView.sectionAdviceNote') }}</span>
            </div>

            <el-form-item class="advice-item">
              <el-input
                v-model="form.advice"
                type="textarea"
                :rows="4"
                resize="none"
                :placeholder="t('rulesView.phAdvice')"
              />
            </el-form-item>
          </div>

          <!-- 右栏：独立浅凹槽代码区，集中编辑正则与路径过滤 -->
          <div class="rule-col rule-col-match">
            <div class="section-head">
              <span class="section-title">{{ t('rulesView.sectionMatch') }}</span>
              <span class="section-note">{{ t('rulesView.sectionMatchNote') }}</span>
            </div>

            <el-form-item :label="t('rulesView.formPatterns')" required>
              <el-input
                v-model="form.patterns"
                type="textarea"
                class="mono-input"
                :rows="4"
                resize="none"
                :placeholder="t('rulesView.phPatterns')"
                @blur="validatePatterns"
              />
              <div v-if="patternError" class="error">{{ patternError }}</div>
              <div v-else class="field-hint muted">{{ t('rulesView.hintPatterns') }}</div>
            </el-form-item>

            <div class="grid-2 scope-grid">
              <el-form-item :label="t('rulesView.formPaths')" class="last-item">
                <el-input
                  v-model="form.paths"
                  type="textarea"
                  class="mono-input"
                  :rows="3"
                  resize="none"
                  placeholder="**/*.go"
                />
                <div class="field-hint muted">{{ t('rulesView.hintPaths') }}</div>
              </el-form-item>
              <el-form-item :label="t('rulesView.formExclude')" class="last-item">
                <el-input
                  v-model="form.exclude"
                  type="textarea"
                  class="mono-input"
                  :rows="3"
                  resize="none"
                  placeholder="**/*_test.go"
                />
                <div class="field-hint muted">{{ t('rulesView.hintExclude') }}</div>
              </el-form-item>
            </div>
          </div>
        </div>
      </el-form>

      <template #footer>
        <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">
          {{ editingId ? t('common.save') : t('rulesView.newRule') }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.rule-form-host {
  display: contents;
}

.rule-columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr);
  gap: 20px;
  align-items: stretch;
}

.rule-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.rule-col-meta {
  padding: 2px 0;
}

.rule-col-match {
  padding: 16px 18px;
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
}

.grid-2 {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 0 12px;
}

.scope-grid {
  margin-top: 2px;
}

.full {
  width: 100%;
}

:deep(.el-form-item__content) {
  column-gap: 8px;
}

.advice-item,
.last-item {
  margin-bottom: 0 !important;
}

.field-hint {
  font-size: 12px;
  line-height: 1.45;
  margin-top: 6px;
}

.error {
  font-size: 12px;
  color: var(--sev-error);
  margin-top: 6px;
  line-height: 1.45;
}

.dialog-head {
  display: flex;
  align-items: center;
  gap: 12px;
}

.dialog-head-main {
  display: flex;
  align-items: center;
  gap: 12px;
  flex: 1;
  min-width: 0;
}

.dialog-title {
  font-size: 17px;
  font-weight: 640;
  line-height: 1.2;
  white-space: nowrap;
  color: var(--text);
}

.dialog-enabled {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 4px 10px 4px 6px;
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
  cursor: pointer;
}

.dialog-enabled :deep(.el-switch) {
  margin-right: 0;
}

.dialog-enabled-text {
  font-size: 12px;
  color: var(--text-muted);
  white-space: nowrap;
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

.section-head {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-bottom: 12px;
}

.section-gap {
  margin-top: 8px;
  padding-top: 12px;
  border-top: 1px solid var(--border);
}

.section-title {
  font-size: 14px;
  font-weight: 640;
  line-height: 1.3;
  color: var(--text);
}

.section-note {
  font-size: 12px;
  line-height: 1.45;
  color: var(--text-muted);
}

:deep(.el-dialog__headerbtn) {
  display: none;
}

:deep(.el-dialog__header) {
  padding: 18px 24px 14px;
  margin-right: 0;
  border-bottom: 1px solid var(--border);
}

:deep(.el-dialog__body) {
  padding: 20px 24px;
}

:deep(.el-dialog__footer) {
  padding: 14px 24px 18px;
  border-top: 1px solid var(--border);
}

:deep(.el-overlay-dialog) {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

:deep(.el-dialog) {
  margin: 0;
  max-width: calc(100vw - 48px);
  max-height: calc(100vh - 48px);
  box-shadow: var(--shadow-lg);
}

:deep(.el-dialog .el-form-item) {
  --el-form-item-margin-bottom: 12px;
}

:deep(.el-dialog .el-form-item__label) {
  margin-bottom: 6px;
  line-height: 1.35;
  height: auto;
  font-size: 13px;
}

:deep(.el-dialog .el-input__wrapper),
:deep(.el-dialog .el-select__wrapper) {
  min-height: 38px;
  padding: 0 12px;
  border-radius: var(--r-sm);
}

:deep(.el-dialog .el-input__inner) {
  font-size: 13.5px;
}

:deep(.el-dialog .el-textarea__inner) {
  padding: 9px 12px;
  border-radius: var(--r-sm);
  font-size: 13.5px;
  line-height: 1.5;
}

.mono-input :deep(.el-textarea__inner) {
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.55;
  background: var(--surface);
}

:deep(.el-dialog .el-button) {
  height: 38px;
  padding: 0 22px;
  border-radius: var(--r-pill);
}

@media (max-width: 860px) {
  .rule-columns {
    grid-template-columns: 1fr;
    gap: 16px;
  }
}

@media (max-width: 560px) {
  .grid-2 {
    grid-template-columns: 1fr;
  }
}
</style>
