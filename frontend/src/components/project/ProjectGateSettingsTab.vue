<script setup lang="ts">
// 项目质量门禁设置标签页
import { reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import type { QualityGate } from '@/api/types'

const props = defineProps<{
  gate: QualityGate | null
  saving: boolean
}>()

const emit = defineEmits<{
  save: [payload: Partial<QualityGate>]
}>()

const { t } = useI18n()

const gateForm = reactive({
  minScore: 70,
  maxCritical: 0,
  maxHigh: 0,
  maxComplexity: 20,
  minCoverage: 0,
  failOnWarning: false,
  enabled: true,
})

watch(
  () => props.gate,
  (g) => {
    if (!g) return
    Object.assign(gateForm, {
      minScore: g.minScore,
      maxCritical: g.maxCritical,
      maxHigh: g.maxHigh,
      maxComplexity: g.maxComplexity,
      minCoverage: g.minCoverage,
      failOnWarning: g.failOnWarning,
      enabled: g.enabled,
    })
  },
  { immediate: true },
)

function submit() {
  emit('save', { ...gateForm })
}
</script>

<template>
  <div data-tab="settings" v-reveal>
    <section class="card panel settings stagger-item" :style="{ '--i': 0 }">
      <h3 class="section-title">{{ t('project.gateHeading') }}</h3>
      <p class="muted sub">{{ t('project.gateSub') }}</p>

      <el-form label-position="top" class="gate-form">
        <el-form-item :label="t('project.gateEnabled')">
          <el-switch v-model="gateForm.enabled" />
        </el-form-item>

        <el-form-item :label="t('project.gateMinScore')">
          <el-input-number v-model="gateForm.minScore" :min="0" :max="100" :step="5" />
          <div class="field-hint muted">{{ t('project.gateHintMinScore') }}</div>
        </el-form-item>

        <el-form-item :label="t('project.gateMaxCritical')">
          <el-input-number v-model="gateForm.maxCritical" :min="0" />
        </el-form-item>

        <el-form-item :label="t('project.gateMaxHigh')">
          <el-input-number v-model="gateForm.maxHigh" :min="0" />
        </el-form-item>

        <el-form-item :label="t('project.gateMaxComplexity')">
          <el-input-number v-model="gateForm.maxComplexity" :min="0" />
          <div class="field-hint muted">{{ t('project.gateHintZeroDisables') }}</div>
        </el-form-item>

        <el-form-item :label="t('project.gateMinCoverage')">
          <el-input-number v-model="gateForm.minCoverage" :min="0" :max="100" />
          <div class="field-hint muted">{{ t('project.gateHintCoverage') }}</div>
        </el-form-item>

        <el-form-item :label="t('project.gateFailOnWarnings')">
          <el-switch v-model="gateForm.failOnWarning" />
          <div class="field-hint muted">{{ t('project.gateHintFailOnWarnings') }}</div>
        </el-form-item>

        <el-button type="primary" :loading="saving" @click="submit">
          {{ t('project.gateSave') }}
        </el-button>
      </el-form>
    </section>
  </div>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.sub {
  font-size: 12px;
  margin: 0 0 12px;
}

.settings {
  max-width: 620px;
}

.gate-form {
  margin-top: 8px;
}

/* 用 column-gap 而非提示文字的 margin：提示换行后 margin 会残留为缩进 */
:deep(.el-form-item__content) {
  column-gap: 8px;
}

.field-hint {
  font-size: 11px;
  line-height: 1.4;
}
</style>
