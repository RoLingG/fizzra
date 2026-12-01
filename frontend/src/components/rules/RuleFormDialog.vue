<script setup lang="ts">
// 新建 / 编辑自定义规则弹窗：基础信息、正则匹配前端预校验、路径范围与修复建议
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
      width="640px"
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

      <el-form ref="formRef" :model="form" :rules="formRules" label-position="top">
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

        <div class="section-head">
          <span class="section-title">{{ t('rulesView.sectionMatch') }}</span>
          <span class="section-note">{{ t('rulesView.sectionMatchNote') }}</span>
        </div>

        <el-form-item :label="t('rulesView.formPatterns')" required>
          <el-input
            v-model="form.patterns"
            type="textarea"
            :rows="3"
            :placeholder="t('rulesView.phPatterns')"
            @blur="validatePatterns"
          />
          <div v-if="patternError" class="error">{{ patternError }}</div>
          <div v-else class="field-hint muted">{{ t('rulesView.hintPatterns') }}</div>
        </el-form-item>

        <div class="grid-2">
          <el-form-item :label="t('rulesView.formPaths')">
            <el-input v-model="form.paths" type="textarea" :rows="2" placeholder="**/*.go" />
            <div class="field-hint muted">{{ t('rulesView.hintPaths') }}</div>
          </el-form-item>
          <el-form-item :label="t('rulesView.formExclude')">
            <el-input v-model="form.exclude" type="textarea" :rows="2" placeholder="**/*_test.go" />
            <div class="field-hint muted">{{ t('rulesView.hintExclude') }}</div>
          </el-form-item>
        </div>

        <div class="section-head">
          <span class="section-title">{{ t('rulesView.formAdvice') }}</span>
          <span class="section-note">{{ t('rulesView.sectionAdviceNote') }}</span>
        </div>

        <el-form-item>
          <el-input
            v-model="form.advice"
            type="textarea"
            :rows="2"
            :placeholder="t('rulesView.phAdvice')"
          />
        </el-form-item>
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

.grid-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0 14px;
}

.full {
  width: 100%;
}

:deep(.el-form-item__content) {
  column-gap: 8px;
}

.field-hint {
  font-size: 12px;
  line-height: 1.5;
  margin-top: 7px;
}

.error {
  font-size: 12px;
  color: var(--sev-error);
  margin-top: 7px;
  line-height: 1.5;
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
  white-space: nowrap;
}

.dialog-enabled {
  display: inline-flex;
  align-items: center;
  gap: 8px;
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
  align-items: baseline;
  gap: 10px;
  margin-bottom: 12px;
}

.section-head:not(:first-child) {
  margin-top: 12px;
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

:deep(.el-dialog__headerbtn) {
  display: none;
}

:deep(.el-dialog__header) {
  padding: 22px 28px 0;
  margin-right: 0;
}

:deep(.el-dialog__body) {
  padding: 20px 28px;
}

:deep(.el-dialog__footer) {
  padding: 16px 28px 22px;
}

:deep(.el-overlay-dialog) {
  display: flex;
  align-items: center;
  justify-content: center;
}

:deep(.el-dialog) {
  margin-top: 0;
}

:deep(.el-dialog .el-form-item) {
  --el-form-item-margin-bottom: 12px;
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
  padding: 11px 13px;
  border-radius: var(--r-sm);
  font-size: 14px;
}

:deep(.el-dialog .el-button) {
  height: 40px;
  padding: 0 24px;
  border-radius: var(--r-pill);
}

@media (max-width: 760px) {
  .grid-2 {
    grid-template-columns: 1fr;
  }
}
</style>
