<script setup lang="ts">
// 项目设置标签页：方案 A 独立卡片布局（顶行双栏：扫描模块 + 扫描过滤；中行通栏：质量门禁；底行通栏：启用的分析器）
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import type { ProjectKind, ProjectModule, QualityGate } from '@/api/types'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'
import ProjectAnalyzersCard from '@/components/project/ProjectAnalyzersCard.vue'
import ProjectModulesCard from '@/components/project/ProjectModulesCard.vue'
import ProjectScanScopeCard from '@/components/project/ProjectScanScopeCard.vue'

const props = defineProps<{
  scanning?: boolean
  gate: QualityGate | null
  saving: boolean
  language: string
  kind: ProjectKind
  modules: ProjectModule[] | null
  localPath?: string
  defaultAnalyzers: string[] | null
  ignoreTests: boolean
  ignorePaths: string[] | null
  savingIgnoreTests: boolean
  savingKind: boolean
  savingModules: boolean
  savingIgnorePaths: boolean
  savingAnalyzers: boolean
}>()

const emit = defineEmits<{
  save: [payload: Partial<QualityGate>]
  'toggle-ignore-tests': [enabled: boolean]
  'change-kind': [kind: ProjectKind]
  'save-modules': [payload: { modules: ProjectModule[]; language?: string; kind?: ProjectKind }]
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

const failOnWarningModel = computed<'off' | 'on'>({
  get: () => (gateForm.failOnWarning ? 'on' : 'off'),
  set: (v) => {
    gateForm.failOnWarning = v === 'on'
  },
})

const failOnWarningOptions = computed(() => [
  { value: 'off' as const, label: t('project.gateFailOnWarningsOff') },
  { value: 'on' as const, label: t('project.gateFailOnWarningsOn') },
])

// submit 派发当前质量门禁表单快照供父组件保存
function submit() {
  emit('save', { ...gateForm })
}
</script>

<template>
  <div data-tab="settings" class="settings-grid" v-reveal>
    <aside v-if="scanning" class="settings-wide scan-notice" role="status">
      <span class="scan-notice-dot" aria-hidden="true" />
      <span>{{ t('project.scanningSettingsNotice') }}</span>
    </aside>
    <ProjectModulesCard
      :language="language"
      :kind="kind"
      :modules="modules"
      :local-path="localPath"
      :saving-kind="savingKind"
      :saving-modules="savingModules"
      @change-kind="emit('change-kind', $event)"
      @save-modules="emit('save-modules', $event)"
    />

    <ProjectScanScopeCard
      :local-path="localPath"
      :ignore-tests="ignoreTests"
      :ignore-paths="ignorePaths"
      :saving-ignore-tests="savingIgnoreTests"
      :saving-ignore-paths="savingIgnorePaths"
      @toggle-ignore-tests="emit('toggle-ignore-tests', $event)"
      @save-ignore-paths="emit('save-ignore-paths', $event)"
    />

    <section class="card panel gate-card settings-wide stagger-item" :style="{ '--i': 2 }">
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
          <el-form-item class="gate-field">
            <template #label>
              <span class="field-label-line">
                {{ t('project.gateMinScore') }}
                <el-tooltip
                  placement="top"
                  :content="t('project.gateHintMinScore')"
                  popper-class="settings-help-popper"
                >
                  <button type="button" class="help-dot" :aria-label="t('project.gateHintMinScore')">?</button>
                </el-tooltip>
              </span>
            </template>
            <el-input-number v-model="gateForm.minScore" :min="0" :max="100" :step="5" />
          </el-form-item>

          <el-form-item class="gate-field">
            <template #label>
              <span class="field-label-line">
                {{ t('project.gateMaxComplexity') }}
                <el-tooltip
                  placement="top"
                  :content="t('project.gateHintZeroDisables')"
                  popper-class="settings-help-popper"
                >
                  <button type="button" class="help-dot" :aria-label="t('project.gateHintZeroDisables')">?</button>
                </el-tooltip>
              </span>
            </template>
            <el-input-number v-model="gateForm.maxComplexity" :min="0" />
          </el-form-item>

          <el-form-item class="gate-field">
            <template #label>
              <span class="field-label-line">
                {{ t('project.gateMaxCritical') }}
                <el-tooltip
                  placement="top"
                  :content="t('project.gateHintZeroDisables')"
                  popper-class="settings-help-popper"
                >
                  <button type="button" class="help-dot" :aria-label="t('project.gateHintZeroDisables')">?</button>
                </el-tooltip>
              </span>
            </template>
            <el-input-number v-model="gateForm.maxCritical" :min="0" />
          </el-form-item>

          <el-form-item class="gate-field">
            <template #label>
              <span class="field-label-line">
                {{ t('project.gateMaxHigh') }}
                <el-tooltip
                  placement="top"
                  :content="t('project.gateHintZeroDisables')"
                  popper-class="settings-help-popper"
                >
                  <button type="button" class="help-dot" :aria-label="t('project.gateHintZeroDisables')">?</button>
                </el-tooltip>
              </span>
            </template>
            <el-input-number v-model="gateForm.maxHigh" :min="0" />
          </el-form-item>

          <el-form-item class="gate-field">
            <template #label>
              <span class="field-label-line">
                {{ t('project.gateMinCoverage') }}
                <el-tooltip
                  placement="top"
                  :content="t('project.gateHintCoverage')"
                  popper-class="settings-help-popper"
                >
                  <button type="button" class="help-dot" :aria-label="t('project.gateHintCoverage')">?</button>
                </el-tooltip>
              </span>
            </template>
            <el-input-number v-model="gateForm.minCoverage" :min="0" :max="100" />
          </el-form-item>

          <el-form-item class="gate-field">
            <template #label>
              <span class="field-label-line">
                {{ t('project.gateFailOnWarnings') }}
                <el-tooltip
                  placement="top"
                  :content="t('project.gateHintFailOnWarnings')"
                  popper-class="settings-help-popper"
                >
                  <button type="button" class="help-dot" :aria-label="t('project.gateHintFailOnWarnings')">?</button>
                </el-tooltip>
              </span>
            </template>
            <div class="switch-field-wrap">
              <SegmentedSwitch
                v-model="failOnWarningModel"
                :options="failOnWarningOptions"
                :aria-label="t('project.gateFailOnWarnings')"
                block
              />
            </div>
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
      :style="{ '--i': 3 }"
      :language="language"
      :kind="kind"
      :modules="modules"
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

.scan-notice {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  padding: 10px 14px;
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  color: var(--text-body);
  font-size: 13px;
  line-height: 1.5;
}

.scan-notice-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--warn);
  flex: none;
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
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--s-sm) var(--s-md);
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

.field-label-line {
  display: inline-flex;
  align-items: center;
  gap: 6px;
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

.switch-field-wrap {
  width: 100%;
  display: flex;
  align-items: center;
  min-height: 32px;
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

  .gate-fields {
    grid-template-columns: repeat(2, minmax(0, 1fr));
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
