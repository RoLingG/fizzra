<script setup lang="ts">
// 系统页分析器卡片网格：各分析器作为独立卡片按行渐现，展示就绪状态、分类、依赖工具与配置计数
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import type { AnalyzerOption, AnalyzerReadiness } from '@/api/types'
import { localizeAnalyzerDescription } from '@/locales/analyzerText'

const props = defineProps<{
  analyzers: AnalyzerReadiness[]
  analyzerOptions?: Record<string, Record<string, string>> | null
}>()

const emit = defineEmits<{
  configure: [analyzer: AnalyzerReadiness]
}>()

const { t } = useI18n()

const globalReadyCount = computed(
  () => props.analyzers.filter((a) => a.ready && !a.projectLocal).length,
)
const projectLocalCount = computed(
  () => props.analyzers.filter((a) => a.ready && a.projectLocal).length,
)

const localizedAnalyzers = computed(() =>
  props.analyzers.map((a) => localizeAnalyzerDescription(a)),
)

// 未设置时取分析器声明的默认值
function optionValue(analyzerName: string, option: AnalyzerOption): boolean {
  const raw = props.analyzerOptions?.[analyzerName]?.[option.key]
  if (raw === undefined) return option.default
  return raw === 'true' || raw === 'yes' || raw === 'on' || raw === '1'
}

function configuredCount(analyzer: AnalyzerReadiness): number {
  return (analyzer.options ?? []).filter((o) => optionValue(analyzer.name, o)).length
}
</script>

<template>
  <section class="analyzer-section">
    <div class="analyzer-section-head" v-reveal>
      <h2 class="section-title">
        {{ t('system.analyzersHeading') }}
        <span class="muted count">
          {{
            projectLocalCount > 0
              ? t('system.readyOfWithProjectLocal', {
                  ready: globalReadyCount,
                  projectLocal: projectLocalCount,
                  total: analyzers.length,
                })
              : t('system.readyOf', { ready: globalReadyCount, total: analyzers.length })
          }}
        </span>
      </h2>
    </div>

    <div class="analyzer-grid">
      <article
        v-for="(analyzer, idx) in localizedAnalyzers"
        :key="analyzer.name"
        v-reveal
        class="card analyzer"
        :class="{ disabled: !analyzer.ready }"
        :style="{ '--reveal-delay': `${(idx % 3) * 35}ms` }"
      >
        <div class="analyzer-head">
          <span class="analyzer-title">
            <span class="mono analyzer-name">{{ analyzer.name }}</span>
            <el-tooltip
              v-if="analyzer.options?.length"
              placement="top"
              :content="t('system.configure')"
            >
              <el-button
                text
                size="small"
                :icon="'Setting'"
                :aria-label="t('system.configure')"
                @click="emit('configure', analyzer)"
              />
            </el-tooltip>
          </span>
          <el-tooltip
            v-if="analyzer.ready && analyzer.projectLocal"
            placement="top"
            :content="t('system.projectLocalHint')"
          >
            <el-tag type="info" size="small" effect="plain">
              {{ t('system.projectLocal') }}
            </el-tag>
          </el-tooltip>
          <el-tag
            v-else
            :type="analyzer.ready ? 'success' : 'warning'"
            size="small"
            effect="plain"
          >
            {{ analyzer.ready ? t('system.ready') : t('system.unavailable') }}
          </el-tag>
        </div>
        <p class="muted analyzer-desc">{{ analyzer.description }}</p>

        <div class="analyzer-foot">
          <el-tag size="small" effect="plain" class="category">{{ analyzer.category }}</el-tag>
          <span v-if="analyzer.requires?.length" class="muted mono requires">
            {{ t('system.needs', { tools: analyzer.requires.join(', ') }) }}
          </span>
          <span v-if="analyzer.options?.length" class="muted options-hint">
            {{ t('system.optionCount', { count: configuredCount(analyzer) }, analyzer.options.length) }}
          </span>
        </div>
      </article>
    </div>
  </section>
</template>

<style scoped>
.analyzer-section {
  display: flex;
  flex-direction: column;
  gap: var(--s-sm);
  padding: var(--s-xs) 0;
}

.analyzer-section-head {
  padding: 0 2px;
}

.count {
  font: var(--t-body-sm);
  color: var(--text-muted);
  margin-left: var(--s-xs);
}

.analyzer-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(258px, 1fr));
  gap: var(--s-sm);
}

.analyzer {
  padding: var(--s-sm) var(--s-md);
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.analyzer.disabled {
  --reveal-opacity: 0.62;
}

.analyzer-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
}

.analyzer-title {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
}

.analyzer-name {
  font-weight: 600;
  font-size: 13px;
}

.analyzer-desc {
  font-size: 12px;
  line-height: 1.5;
  margin: 0;
  flex: 1;
}

.analyzer-foot {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.options-hint {
  font-size: 11px;
}

.category {
  font-size: 10px;
}

.requires {
  font-size: 11px;
}
</style>
