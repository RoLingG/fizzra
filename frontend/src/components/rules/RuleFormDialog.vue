<script setup lang="ts">
// 新建 / 编辑自定义规则弹窗：宽屏双栏布局（左栏基本信息与修复建议，右栏等宽匹配表达式与路径范围）
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { reportError, ruleApi } from '@/api/client'
import type { Rule, Severity } from '@/api/types'
import { SEVERITY_ORDER } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import HelpTip from '@/components/HelpTip.vue'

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
      width="860px"
      class="fz-dialog"
      align-center
      append-to-body
      :show-close="false"
      :close-on-click-modal="false"
    >
      <template #header="{ titleId, titleClass }">
        <div class="fz-dialog-head">
          <div class="fz-dialog-head-main">
            <span :id="titleId" :class="titleClass" class="fz-dialog-title">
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
            class="fz-dialog-close"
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
          <!-- 左栏：两个柔和分组卡片，分别承载规则标识与修复建议 -->
          <div class="rule-col fz-group-stack">
            <div class="fz-group">
              <div class="fz-group-head">
                <div class="fz-group-title-wrap">
                  <span class="fz-group-title">{{ t('rulesView.sectionBasic') }}</span>
                  <HelpTip :content="t('rulesView.sectionBasicNote')" />
                </div>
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
            </div>

            <div class="fz-group rule-advice-card">
              <div class="fz-group-head">
                <div class="fz-group-title-wrap">
                  <span class="fz-group-title">{{ t('rulesView.formAdvice') }}</span>
                  <HelpTip :content="t('rulesView.sectionAdviceNote')" />
                </div>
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
          </div>

          <!-- 右栏：匹配规则与路径范围卡片，次要说明收纳进圆圈问号悬停提示 -->
          <div class="rule-col fz-group">
            <div class="fz-group-head">
              <div class="fz-group-title-wrap">
                <span class="fz-group-title">{{ t('rulesView.sectionMatch') }}</span>
                <HelpTip :content="t('rulesView.sectionMatchNote')" />
              </div>
            </div>

            <el-form-item required>
              <template #label>
                <span class="fz-label-inline">
                  <span>{{ t('rulesView.formPatterns') }}</span>
                  <HelpTip :content="t('rulesView.hintPatterns')" />
                </span>
              </template>
              <el-input
                v-model="form.patterns"
                type="textarea"
                class="mono-input"
                :rows="5"
                resize="none"
                :placeholder="t('rulesView.phPatterns')"
                @blur="validatePatterns"
              />
              <div v-if="patternError" class="error">{{ patternError }}</div>
            </el-form-item>

            <div class="grid-2 scope-grid">
              <el-form-item class="last-item">
                <template #label>
                  <span class="fz-label-inline">
                    <span>{{ t('rulesView.formPaths') }}</span>
                    <HelpTip :content="t('rulesView.hintPaths')" />
                  </span>
                </template>
                <el-input
                  v-model="form.paths"
                  type="textarea"
                  class="mono-input"
                  :rows="4"
                  resize="none"
                  placeholder="**/*.go"
                />
              </el-form-item>
              <el-form-item class="last-item">
                <template #label>
                  <span class="fz-label-inline">
                    <span>{{ t('rulesView.formExclude') }}</span>
                    <HelpTip :content="t('rulesView.hintExclude')" />
                  </span>
                </template>
                <el-input
                  v-model="form.exclude"
                  type="textarea"
                  class="mono-input"
                  :rows="4"
                  resize="none"
                  placeholder="**/*_test.go"
                />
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
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.12fr);
  gap: 16px;
  align-items: stretch;
}

.rule-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.rule-advice-card {
  flex: 1;
  display: flex;
  flex-direction: column;
}

.rule-advice-card .advice-item {
  flex: 1;
  display: flex;
  flex-direction: column;
}

.rule-advice-card .advice-item :deep(.el-form-item__content) {
  flex: 1;
  display: flex;
}

.rule-advice-card .advice-item :deep(.el-textarea),
.rule-advice-card .advice-item :deep(.el-textarea__inner) {
  height: 100%;
}

.grid-2 {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 0 12px;
}

.scope-grid {
  flex: 1;
  margin-top: 2px;
  align-items: stretch;
}

.scope-grid .last-item {
  display: flex;
  flex-direction: column;
}

.scope-grid .last-item :deep(.el-form-item__content) {
  flex: 1;
  display: flex;
}

.scope-grid .last-item :deep(.el-textarea),
.scope-grid .last-item :deep(.el-textarea__inner) {
  height: 100%;
  min-height: 92px;
}

.full {
  width: 100%;
}

.advice-item,
.last-item {
  margin-bottom: 0 !important;
}

.error {
  font-size: 12px;
  color: var(--sev-error);
  margin-top: 6px;
  line-height: 1.45;
}

.dialog-enabled {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 3px 10px 3px 6px;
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

.mono-input :deep(.el-textarea__inner) {
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.55;
}

@media (max-width: 860px) {
  .rule-columns {
    grid-template-columns: 1fr;
    gap: 14px;
  }
}

@media (max-width: 560px) {
  .grid-2 {
    grid-template-columns: 1fr;
  }
}
</style>
