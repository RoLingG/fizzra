<script setup lang="ts">
// 分析器设置抽屉：展示单个分析器的声明选项与开关切换
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import type { AnalyzerOption, AnalyzerReadiness } from '@/api/types'
import { localizeAnalyzerDescription, localizeAnalyzerOptions } from '@/locales/analyzerText'

const props = defineProps<{
  open: boolean
  analyzer: AnalyzerReadiness | null
  analyzerOptions?: Record<string, Record<string, string>> | null
  savingOption: string
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  toggle: [analyzerName: string, option: AnalyzerOption, enabled: boolean]
}>()

const { t } = useI18n()

const visible = computed({
  get: () => props.open,
  set: (value: boolean) => emit('update:open', value),
})

// 打开抽屉展示时再做选项文案本地化
const localizedAnalyzer = computed(() =>
  props.analyzer ? localizeAnalyzerOptions(localizeAnalyzerDescription(props.analyzer)) : null,
)

// 未设置时取分析器声明的默认值
function optionValue(analyzerName: string, option: AnalyzerOption): boolean {
  const raw = props.analyzerOptions?.[analyzerName]?.[option.key]
  if (raw === undefined) return option.default
  return raw === 'true' || raw === 'yes' || raw === 'on' || raw === '1'
}
</script>

<template>
  <el-drawer
    v-model="visible"
    size="560px"
    :with-header="false"
    direction="rtl"
  >
    <div v-if="localizedAnalyzer" class="settings">
      <div class="settings-head">
        <span class="mono analyzer-name">{{ localizedAnalyzer.name }}</span>
        <el-button text :icon="'Close'" :aria-label="t('common.close')" @click="visible = false" />
      </div>
      <p class="muted settings-desc">{{ localizedAnalyzer.description }}</p>

      <aside v-if="localizedAnalyzer.requires?.length" class="notice notice-info settings-note">
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.6" />
            <path d="M8 4.4v4.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.6" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">
            {{ t('system.needs', { tools: localizedAnalyzer.requires.join(', ') }) }}
          </p>
        </div>
      </aside>

      <div class="label settings-heading">{{ t('system.optionsHeading') }}</div>
      <p class="muted settings-intro">{{ t('system.optionsIntro') }}</p>

      <div class="option-list">
        <div
          v-for="option in localizedAnalyzer.options ?? []"
          :key="option.key"
          class="option-item"
          :class="{ 'option-on': optionValue(localizedAnalyzer.name, option) }"
        >
          <div class="option-row">
            <el-switch
              :model-value="optionValue(localizedAnalyzer.name, option)"
              :loading="savingOption === `${localizedAnalyzer.name}.${option.key}`"
              @change="emit('toggle', localizedAnalyzer.name, option, $event as boolean)"
            />
            <span class="mono option-key">{{ option.key }}</span>
            <el-tag v-if="option.default" size="small" effect="plain" type="info">
              {{ t('system.optionDefaultOn') }}
            </el-tag>
          </div>
          <p class="muted option-desc">{{ option.description }}</p>
        </div>
      </div>

      <p class="muted settings-footnote">{{ t('system.optionsFootnote') }}</p>
    </div>
  </el-drawer>
</template>

<style scoped>
.analyzer-name {
  font-weight: 600;
  font-size: 13px;
}

.settings {
  display: flex;
  flex-direction: column;
  gap: var(--s-sm);
}

.settings-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-sm);
}

.settings-desc {
  font-size: 13px;
  line-height: 1.55;
  margin: 0;
}

.settings-note {
  /* 提示条自带外边距，这里由所在栏的间距控制 */
  margin: 0;
}

.settings-heading {
  margin-top: var(--s-xs);
}

.settings-intro {
  font-size: 12px;
  line-height: 1.55;
  margin: 0;
}

.option-list {
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.option-item {
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  padding: var(--s-sm) var(--s-md);
  display: flex;
  flex-direction: column;
  gap: 4px;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.option-on {
  border-color: color-mix(in srgb, var(--text) 35%, transparent);
  background: var(--surface-soft);
}

.option-row {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
}

.option-key {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.option-desc {
  font-size: 12px;
  line-height: 1.5;
  margin: 0;
}

.settings-footnote {
  font-size: 11px;
  line-height: 1.5;
  margin: var(--s-xs) 0 0;
}
</style>
