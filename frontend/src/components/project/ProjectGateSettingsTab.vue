<script setup lang="ts">
// 项目设置标签页：顶行双栏（左扫描范围、右质量门禁），底行通栏（启用的分析器）
import { reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import type { ProjectKind, QualityGate } from '@/api/types'
import ProjectAnalyzersCard from '@/components/project/ProjectAnalyzersCard.vue'
import ProjectScanScopeCard from '@/components/project/ProjectScanScopeCard.vue'

const props = defineProps<{
  gate: QualityGate | null
  saving: boolean
  language: string
  kind: ProjectKind
  localPath?: string
  defaultAnalyzers: string[] | null
  ignoreTests: boolean
  ignorePaths: string[] | null
  savingIgnoreTests: boolean
  savingKind: boolean
  savingIgnorePaths: boolean
  savingAnalyzers: boolean
}>()

const emit = defineEmits<{
  save: [payload: Partial<QualityGate>]
  'toggle-ignore-tests': [enabled: boolean]
  'change-kind': [kind: ProjectKind]
  'save-ignore-paths': [paths: string[]]
  'save-analyzers': [analyzers: string[]]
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
  <div data-tab="settings" class="settings-grid" v-reveal>
    <ProjectScanScopeCard
      :language="language"
      :kind="kind"
      :local-path="localPath"
      :ignore-tests="ignoreTests"
      :ignore-paths="ignorePaths"
      :saving-ignore-tests="savingIgnoreTests"
      :saving-kind="savingKind"
      :saving-ignore-paths="savingIgnorePaths"
      @toggle-ignore-tests="emit('toggle-ignore-tests', $event)"
      @change-kind="emit('change-kind', $event)"
      @save-ignore-paths="emit('save-ignore-paths', $event)"
    />

    <section class="card panel gate-card stagger-item" :style="{ '--i': 1 }">
      <div class="card-head gate-head">
        <div class="gate-head-copy">
          <h3 class="section-title">{{ t('project.gateHeading') }}</h3>
          <p class="muted sub">{{ t('project.gateSub') }}</p>
        </div>
        <div class="gate-master">
          <span class="gate-master-label">{{ t('project.gateEnabled') }}</span>
          <el-switch v-model="gateForm.enabled" :aria-label="t('project.gateEnabled')" />
        </div>
      </div>

      <el-form
        label-position="top"
        class="gate-form"
        :class="{ 'is-disabled': !gateForm.enabled }"
      >
        <div class="gate-fields">
          <el-form-item :label="t('project.gateMinScore')" class="gate-field">
            <el-input-number v-model="gateForm.minScore" :min="0" :max="100" :step="5" />
            <div class="field-hint muted">{{ t('project.gateHintMinScore') }}</div>
          </el-form-item>

          <el-form-item :label="t('project.gateMaxComplexity')" class="gate-field">
            <el-input-number v-model="gateForm.maxComplexity" :min="0" />
            <div class="field-hint muted">{{ t('project.gateHintZeroDisables') }}</div>
          </el-form-item>

          <el-form-item :label="t('project.gateMaxCritical')" class="gate-field">
            <el-input-number v-model="gateForm.maxCritical" :min="0" />
          </el-form-item>

          <el-form-item :label="t('project.gateMaxHigh')" class="gate-field">
            <el-input-number v-model="gateForm.maxHigh" :min="0" />
          </el-form-item>

          <el-form-item :label="t('project.gateMinCoverage')" class="gate-field">
            <el-input-number v-model="gateForm.minCoverage" :min="0" :max="100" />
            <div class="field-hint muted">{{ t('project.gateHintCoverage') }}</div>
          </el-form-item>

          <el-form-item :label="t('project.gateFailOnWarnings')" class="gate-field">
            <el-switch v-model="gateForm.failOnWarning" />
            <div class="field-hint muted">{{ t('project.gateHintFailOnWarnings') }}</div>
          </el-form-item>
        </div>
      </el-form>

      <div class="card-foot">
        <el-button type="primary" :loading="saving" @click="submit">
          {{ t('project.gateSave') }}
        </el-button>
      </div>
    </section>

    <ProjectAnalyzersCard
      class="settings-wide"
      :language="language"
      :kind="kind"
      :default-analyzers="defaultAnalyzers"
      :saving="savingAnalyzers"
      @save="emit('save-analyzers', $event)"
    />
  </div>
</template>

<style scoped>
.settings-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-md);
  align-items: stretch;
}

.settings-wide {
  grid-column: 1 / -1;
}

.panel {
  padding: var(--s-lg);
}

.gate-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.card-head {
  margin-bottom: var(--s-md);
}

.gate-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-sm) var(--s-md);
}

.gate-head-copy {
  min-width: 0;
}

.sub {
  font-size: 12px;
  line-height: 1.5;
  margin: 4px 0 0;
}

.gate-master {
  display: inline-flex;
  align-items: center;
  gap: var(--s-xs);
  flex: 0 0 auto;
  padding: 4px 10px 4px 12px;
  border: 1px solid var(--border);
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
}

.gate-master-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--text);
  white-space: nowrap;
}

.gate-form {
  flex: 1 1 auto;
  transition: opacity 0.18s ease;
}

.gate-form.is-disabled {
  opacity: 0.58;
}

.gate-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-md);
}

.gate-field {
  margin-bottom: 0;
}

.gate-field :deep(.el-form-item__label) {
  line-height: 1.4;
  margin-bottom: 6px;
}

.gate-field :deep(.el-form-item__content) {
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
}

.gate-field :deep(.el-input-number) {
  width: 100%;
}

.field-hint {
  font-size: 11px;
  line-height: 1.45;
}

.card-foot {
  margin-top: var(--s-md);
  padding-top: var(--s-md);
  border-top: 1px solid var(--border);
  display: flex;
  align-items: center;
  gap: var(--s-xs);
}

@media (max-width: 960px) {
  .settings-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 540px) {
  .gate-head {
    flex-wrap: wrap;
  }

  .gate-fields {
    grid-template-columns: 1fr;
  }
}
</style>
