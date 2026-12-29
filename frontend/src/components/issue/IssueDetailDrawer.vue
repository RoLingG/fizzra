<script setup lang="ts">
// 问题详情右侧抽屉
// 展示严重级别、依赖链路、修复建议、位置源码、元信息、关联筛选与忽略误报操作
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Issue } from '@/api/types'
import { severityClass } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import FixSuggestion from '@/components/FixSuggestion.vue'
import IssueAiExplainBlock from '@/components/issue/IssueAiExplainBlock.vue'

const props = defineProps<{
  open: boolean
  issue: Issue | null
  sameRuleCount: number
  hideRelated?: boolean
  readOnly?: boolean
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'filter-rule': []
  'filter-file': []
  'copy-location': [issue: Issue]
  'copy-fix-prompt': [issue: Issue]
  triage: [issue: Issue, status: 'ignored' | 'false_positive']
  'set-status': [issue: Issue, status: 'ignored' | 'false_positive' | 'open']
}>()

const { t } = useI18n()
const { severityLabel, statusLabel, formatDate } = useFormat()

const visible = computed({
  get: () => props.open,
  set: (value: boolean) => emit('update:open', value),
})

// 允许用户一键把右侧问题抽屉拓宽至 960px，方便阅读较长的源码与 AI 问题解读
const widened = ref(false)
const drawerSize = computed(() => (widened.value ? 'min(960px, 92vw)' : 'min(680px, 92vw)'))
</script>

<template>
  <el-drawer
    v-model="visible"
    :size="drawerSize"
    :with-header="false"
    direction="rtl"
    append-to-body
    :lock-scroll="true"
    class="issue-drawer"
  >
    <div v-if="issue" class="detail">
      <div class="detail-head">
        <el-button
          class="back-btn"
          text
          :icon="'ArrowLeft'"
          :aria-label="t('common.back')"
          @click="visible = false"
        />
        <span :class="severityClass(issue.severity)">
          {{ severityLabel(issue.severity) }}
        </span>
        <span class="rule">{{ issue.rule }}</span>
        <el-tag size="small" effect="plain">{{ issue.analyzer }}</el-tag>
        <!-- 抽屉是读者做修复决策的入口，没有来源标签会被读成「现在就修」 -->
        <el-tag
          v-if="issue.origin"
          size="small"
          effect="plain"
          :type="issue.origin === 'direct' ? 'warning' : 'info'"
        >
          {{ t(`issue.origin_${issue.origin}`) }}
        </el-tag>
        <el-tag v-if="issue.status !== 'open'" size="small" type="info" effect="plain">
          {{ statusLabel(issue.status) }}
        </el-tag>

        <button
          type="button"
          class="drawer-widen-btn"
          :aria-pressed="widened"
          @click="widened = !widened"
        >
          {{ widened ? t('issue.drawerNarrow') : t('issue.drawerWiden') }}
        </button>
      </div>

      <h2 class="detail-message">{{ issue.message }}</h2>

      <!-- 完整依赖链路，键盘用户也有 -->
      <div v-if="issue.origin === 'transitive' && issue.dependencyPath?.length" class="detail-block">
        <h3 class="block-title">{{ t('issue.dependencyChain') }}</h3>
        <div class="chain">
          <template v-for="(link, index) in issue.dependencyPath" :key="index">
            <span v-if="index > 0" class="chain-arrow">›</span>
            <code class="mono chain-link">{{ link }}</code>
          </template>
        </div>
      </div>

      <div v-if="issue.advice" class="detail-block">
        <h3 class="block-title">{{ t('issue.whyThisMatters') }}</h3>
        <p class="advice-text detail-box">{{ issue.advice }}</p>
      </div>

      <FixSuggestion v-if="issue.fix" :fix="issue.fix" :is-example="issue.analyzer === 'custom'" />

      <div class="detail-block">
        <h3 class="block-title">{{ t('issue.location') }}</h3>
        <div class="location-row">
          <code class="mono">
            {{ issue.file || t('common.projectWide') }}<template v-if="issue.line">:{{ issue.line }}</template>
          </code>
          <el-button
            v-if="issue.file"
            size="small"
            text
            :icon="'CopyDocument'"
            @click="emit('copy-location', issue)"
          >
            {{ t('common.copy') }}
          </el-button>
        </div>
      </div>

      <div v-if="issue.code" class="detail-block">
        <h3 class="block-title">{{ t('issue.source') }}</h3>
        <pre class="code mono">{{ issue.code }}</pre>
      </div>

      <IssueAiExplainBlock :issue-id="issue.id" />

      <div class="detail-block">
        <h3 class="block-title">{{ t('issue.details') }}</h3>
        <div class="detail-box">
          <dl class="meta">
            <dt>{{ t('issue.detected') }}</dt>
            <dd>{{ formatDate(issue.createdAt) }}</dd>
            <dt>{{ t('issue.statusLabel') }}</dt>
            <dd>{{ statusLabel(issue.status) }}</dd>
            <template v-if="issue.triageNote">
              <dt>{{ t('issue.triageNoteTitle') }}</dt>
              <dd class="triage-note-text">{{ issue.triageNote }}</dd>
            </template>
            <template v-if="issue.triagedAt">
              <dt>{{ t('issue.triagedAtLabel') }}</dt>
              <dd>{{ formatDate(issue.triagedAt) }}</dd>
            </template>
            <dt>{{ t('issue.fingerprint') }}</dt>
            <dd class="mono">{{ issue.fingerprint }}</dd>
          </dl>
        </div>
        <p class="muted footnote">{{ t('issue.fingerprintNote') }}</p>
      </div>

      <div v-if="!hideRelated && (sameRuleCount > 0 || issue.file)" class="detail-block">
        <h3 class="block-title">{{ t('issue.related') }}</h3>
        <div class="related detail-box">
          <button v-if="sameRuleCount > 0" type="button" class="related-link" @click="emit('filter-rule')">
            {{ t('issue.sameRule', { count: sameRuleCount, rule: issue.rule }) }}
          </button>
          <button v-if="issue.file" type="button" class="related-link" @click="emit('filter-file')">
            {{ t('issue.sameFile', { file: issue.file }) }}
          </button>
        </div>
      </div>

      <div class="detail-foot">
        <a
          v-if="issue.docUrl"
          :href="issue.docUrl"
          target="_blank"
          rel="noopener noreferrer"
        >
          {{ t('issue.ruleDocs') }}
        </a>
        <div class="detail-actions">
          <el-button v-if="!readOnly" :icon="'CopyDocument'" @click="emit('copy-fix-prompt', issue)">
            {{ t('issue.copyFixPrompt') }}
          </el-button>
          <el-button v-if="!readOnly && issue.status === 'open'" @click="emit('triage', issue, 'ignored')">
            {{ t('issue.ignore') }}
          </el-button>
          <el-button
            v-if="!readOnly && issue.status === 'open'"
            @click="emit('triage', issue, 'false_positive')"
          >
            {{ t('issue.falsePositive') }}
          </el-button>
          <el-button
            v-if="!readOnly && issue.status !== 'open'"
            type="primary"
            @click="emit('set-status', issue, 'open')"
          >
            {{ t('issue.reopen') }}
          </el-button>
        </div>
      </div>
    </div>
  </el-drawer>
</template>

<style scoped>
.chain {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.chain-link {
  font-size: 12px;
  padding: 2px 7px;
  border-radius: var(--r-sm);
  background: var(--surface-card);
}

.chain-arrow {
  color: var(--text-soft);
  font-size: 13px;
}

.detail {
  display: flex;
  flex-direction: column;
  gap: var(--s-lg);
  /* 撑满抽屉高度，操作栏才能被 margin-top: auto 推到底部 */
  min-height: 100%;
  box-sizing: border-box;
  padding: var(--s-xl) var(--s-lg) var(--s-lg);
}

.detail-head {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

/* 贴住内容左缘，抵消 el-button 自带的内边距，标签才和下方各区块对齐 */
.back-btn {
  margin-left: calc(-1 * var(--s-xs));
  padding: 4px;
}

.drawer-widen-btn {
  margin-left: auto;
  border: 1px solid var(--border);
  background: var(--bg-sunken);
  color: var(--text-muted);
  border-radius: var(--r-pill);
  padding: 3px 10px;
  font-size: 12px;
  line-height: 1.4;
  cursor: pointer;
  transition:
    color 0.16s var(--ease-out),
    border-color 0.16s var(--ease-out),
    background-color 0.16s var(--ease-out);
}

.drawer-widen-btn:hover {
  color: var(--text);
  border-color: var(--line-strong);
  background: var(--surface-card);
}

:global(.issue-drawer) {
  transition:
    transform 0.28s cubic-bezier(0.16, 1, 0.3, 1),
    width 0.26s cubic-bezier(0.16, 1, 0.3, 1) !important;
}

@media (prefers-reduced-motion: reduce) {
  :global(.issue-drawer) {
    transition: none !important;
  }
}

.rule {
  font-weight: 600;
}

.detail-message {
  font-size: 17px;
  line-height: 1.45;
  margin: 0;
}

.detail-block {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
}

/* 小标题是给扫读用的路标，比正文略小但要有分量，否则在宽抽屉里读起来像脚注 */
.block-title {
  font-size: 12.5px;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--text-muted);
  margin: 0;
}

.advice-text {
  margin: 0;
  font-size: 14px;
  line-height: 1.65;
  color: var(--text);
}

.detail-box {
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: var(--r-sm);
  padding: var(--s-sm);
}

.location-row {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  justify-content: space-between;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: var(--r-sm);
  padding: 8px 10px;
}

.location-row code {
  word-break: break-all;
}

.code {
  margin: 0;
  padding: var(--s-sm);
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: var(--r-sm);
  overflow-x: auto;
  white-space: pre;
  line-height: 1.5;
}

.meta {
  display: grid;
  grid-template-columns: 110px 1fr;
  gap: 4px 12px;
  margin: 0;
  font-size: 13px;
}

.meta dt {
  color: var(--text-muted);
}

.meta dd {
  margin: 0;
  word-break: break-all;
}

.triage-note-text {
  white-space: pre-wrap;
  word-break: break-word;
  color: var(--text);
}

.footnote {
  font-size: 12px;
  margin: 4px 0 0;
}

.related {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
  align-items: flex-start;
}

/* 用 button 而非 a：它触发的是列表筛选，不导航，键盘也应当直接可聚焦 */
.related-link {
  font: var(--t-body-sm);
  color: var(--accent);
  background: none;
  border: 0;
  padding: 2px 0;
  cursor: pointer;
  text-align: left;
  transition: color 0.2s var(--ease-out);
}

.related-link:hover {
  text-decoration: underline;
}

/* 贴底：内容区撑满后，操作栏被推到抽屉下沿，不受内容多少影响 */
.detail-foot {
  display: flex;
  align-items: center;
  gap: var(--s-sm);
  flex-wrap: wrap;
  margin-top: auto;
  padding-top: var(--s-md);
  border-top: 1px solid var(--border);
}

.detail-actions {
  display: flex;
  gap: var(--s-xs);
  flex-wrap: wrap;
  margin-left: auto;
}
</style>
