<script setup lang="ts">
// 缺失工具安装指南面板：聚合去重未就绪分析器的工具依赖，或展示「全部可用」结果
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import type { AnalyzerReadiness } from '@/api/types'
import { resolveToolInstallGuide } from '@/data/toolGuides'
import { renderInlineCode } from '@/utils/inlineCode'
import HelpTip from '@/components/HelpTip.vue'

const props = defineProps<{
  unavailable: AnalyzerReadiness[]
}>()

const { t, te } = useI18n()

const missingTools = computed(() => {
  const seen = new Map<string, { usedBy: string[]; hint: string }>()
  for (const analyzer of props.unavailable) {
    for (const tool of analyzer.missingTools ?? []) {
      const entry = seen.get(tool) ?? { usedBy: [], hint: '' }
      entry.usedBy.push(analyzer.name)
      // 优先用分析器自己声明的安装提示，按工具名猜测会出错（如 pmd、spotbugs 是解压式发行版）
      if (!entry.hint && analyzer.installHint) {
        entry.hint = analyzer.installHint
      }
      seen.set(tool, entry)
    }
  }
  return [...seen.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([tool, { usedBy, hint }]) => {
      const guide = resolveToolInstallGuide(
        [tool, ...usedBy],
        hint || `go install ${tool}@latest`,
        t,
        te,
      )
      return {
        tool,
        // 分析器和工具同名时不重复一遍，「oxlint 供 oxlint 使用」不携带信息
        usedBy: usedBy.filter((name) => name !== tool),
        methods: guide.methods,
        mode: guide.mode,
        note: guide.note,
      }
    })
})

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    // 剪贴板 API 仅在安全上下文可用，失败时静默，值本身仍可见
  }
}
</script>

<template>
  <section v-if="missingTools.length" class="card panel" v-reveal>
    <div class="panel-head-bar">
      <div class="panel-head-copy">
        <div class="panel-head-title">
          <h2 class="section-title">{{ t('system.unlockMore') }}</h2>
          <HelpTip :content="t('system.missingToolsHelp')" />
        </div>
        <p class="panel-head-sub">{{ t('system.missingToolsShort') }}</p>
      </div>
    </div>

    <div v-for="item in missingTools" :key="item.tool" class="install">
      <div class="install-head">
        <strong class="mono">{{ item.tool }}</strong>
        <span v-if="item.usedBy.length" class="muted">{{ t('system.usedBy', { analyzers: item.usedBy.join(', ') }) }}</span>
        <span v-if="item.methods.length > 1" class="install-mode-badge">
          {{
            item.mode === 'additive'
              ? t('system.installAdditive')
              : t('system.installPickOne', { count: item.methods.length })
          }}
        </span>
      </div>
      <div class="install-methods">
        <template v-for="(method, idx) in item.methods" :key="idx">
          <div v-if="idx > 0" class="install-divider" role="separator">
            <span>{{ item.mode === 'additive' ? t('system.installOptionalAddOn') : t('system.installOr') }}</span>
          </div>
          <div class="install-method">
            <div class="install-cmd">
              <code class="mono">{{ method.command }}</code>
              <el-button size="small" text :icon="'CopyDocument'" @click="copy(method.command)">
                {{ t('common.copy') }}
              </el-button>
            </div>
            <!-- hint 已由 renderInlineCode 转义，只能经 v-html 渲染，不要改插值 -->
            <p v-if="method.hint" class="install-steps" v-html="renderInlineCode(method.hint)" />
          </div>
        </template>
      </div>
      <!-- note 已由 renderInlineCode 转义，只能经 v-html 渲染，不要改插值 -->
      <p v-if="item.note" class="install-note" v-html="renderInlineCode(item.note)" />
    </div>
  </section>

  <section v-else class="card panel" v-reveal>
    <el-result
      icon="success"
      :title="t('system.allAvailable')"
      :sub-title="t('system.allAvailableSub')"
    />
  </section>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.panel > .section-title {
  margin-bottom: var(--s-sm);
}

.panel > .section-title:has(+ .sub) {
  margin-bottom: var(--s-xs);
}

.sub {
  font-size: 12.5px;
  margin: 0 0 14px;
  line-height: 1.6;
}

.scope-note {
  margin: 0 0 var(--s-md);
  padding: 10px 12px;
  border-radius: var(--r-md);
  background: var(--surface-soft);
  border: 1px solid var(--border);
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--text-muted);
}

.channel-locations :deep(code) {
  font-family: var(--font-mono);
  font-size: 11.5px;
  padding: 1px 5px;
  border-radius: var(--r-xs);
  background: var(--surface-card);
  color: var(--text-body);
}

.install {
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  padding: var(--s-sm) var(--s-md);
  margin-bottom: 9px;
}

.install-head {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  font-size: 12px;
  margin-bottom: 8px;
  flex-wrap: wrap;
}

.install-mode-badge {
  margin-left: auto;
  font-size: 11px;
  font-weight: 500;
  padding: 1px 8px;
  border-radius: var(--r-pill);
  background: var(--surface-card);
  color: var(--text-muted);
}

.install-methods {
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.install-divider {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  margin: 2px 0;
  font-size: 11px;
  color: var(--text-soft);
}

.install-divider::before,
.install-divider::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--border);
}

.install-method {
  display: flex;
  flex-direction: column;
}

.install-cmd {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  background: var(--bg);
  border-radius: var(--r-sm);
  padding: 7px 9px;
}

.install-cmd code {
  font-size: 12px;
  word-break: break-all;
  line-height: 1.6;
  flex: 1;
  min-width: 0;
  color: var(--text);
  background: var(--surface-card);
  border-radius: var(--r-xs);
  padding: 2px 6px;
}

/* 保留换行，分步说明才有先后顺序 */
.install-steps {
  margin: 5px 0 0;
  font: var(--t-body-sm);
  font-size: 12.5px;
  line-height: 1.7;
  color: var(--text-muted);
  white-space: pre-line;
}

.install-note {
  margin: var(--s-sm) 0 0;
  padding-top: var(--s-xs);
  border-top: 1px dashed var(--border);
  font: var(--t-body-sm);
  font-size: 12px;
  line-height: 1.65;
  color: var(--text-muted);
  white-space: pre-line;
}

.install-steps :deep(code),
.install-note :deep(code) {
  font-family: var(--font-mono);
  font-size: 12px;
  padding: 1px 5px;
  border-radius: var(--r-xs);
  background: var(--surface-card);
  color: var(--text-body);
}
</style>
