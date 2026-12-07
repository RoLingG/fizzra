<script setup lang="ts">
// 总览页顶部主区：左侧综合评分卡（评分环、结论与历史计数、门禁比例、最低分前五与全历史刻度尺），右侧安全风险强调卡
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import type { ProjectSummary } from '@/api/types'
import { scoreClass } from '@/api/format'
import ScoreRing from '@/components/ScoreRing.vue'

export interface DashboardHistory {
  best: number | null
  worst: number | null
  runs: number
  passed: number
}

export interface SecurityRiskInfo {
  label: string
  headline: string
  detail: string
}

export interface CriticalProjectItem {
  id: string
  name: string
  count: number
}

const props = defineProps<{
  analysed: ProjectSummary[]
  averageScore: number | null
  minScore: number
  gatesPassing: number
  history: DashboardHistory
  securityRisk: SecurityRiskInfo
  criticalProjects: CriticalProjectItem[]
}>()

const emit = defineEmits<{
  'open-project': [id: string]
  'open-projects': []
  'score-settled': []
}>()

const { t } = useI18n()

/* 评分卡右栏「得分最低」的五个项目，只看一眼，不做成第二张表 */
const lowestProjects = computed(() =>
  props.analysed
    .map((p) => ({ id: p.id, name: p.name, score: p.latest?.score ?? 0 }))
    .sort((a, b) => a.score - b.score)
    .slice(0, 5),
)

/* 同一栏里那条双色条的比例，没配置门禁线时无意义 */
const gateSplit = computed(() => {
  const total = props.analysed.length
  if (!total) return null
  return { passed: props.gatesPassing, failed: total - props.gatesPassing, total }
})

/* 摘要上方的一句话结论，阈值与 scoreGrade() 一致，措辞和评级字母不会打架 */
const headline = computed(() => {
  const score = props.averageScore
  if (score === null) return t('dashboard.headlineNone')
  if (score >= 85) return t('dashboard.headlineGood')
  if (score >= 70) return t('dashboard.headlineFair')
  return t('dashboard.headlinePoor')
})
</script>

<template>
  <!-- 不加 v-reveal：评分区是页面的主角，应该一直在位、自己从 0 滚到目标值，
       而不是随区块一起淡入。demo 里这块也从不参与滚动渐现。 -->
  <section class="hero">
    <div class="hero-main card">
      <div class="hero-panel">
        <!-- 右半边的同心圆底纹，纯装饰，其余子元素压在它上面 -->
        <svg class="wave-rings" viewBox="0 0 600 400" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
          <g fill="none" stroke="currentColor" stroke-width="1">
            <circle cx="600" cy="200" r="60" />
            <circle cx="600" cy="200" r="120" />
            <circle cx="600" cy="200" r="180" />
            <circle cx="600" cy="200" r="240" />
            <circle cx="600" cy="200" r="300" />
          </g>
        </svg>

        <!-- 环 + 评级字母 + A–F 刻度：数字滚动、环推进、字母按档位入场 -->
        <ScoreRing :score="averageScore" :gate="minScore" @settled="emit('score-settled')" />
        <div class="hero-detail">
          <h2 class="hero-heading">{{ headline }}</h2>
          <p class="hero-sub">
            <template v-if="averageScore === null">{{ t('dashboard.noAnalyses') }}</template>
            <template v-else>
              {{
                t('dashboard.heroSummary', {
                  count: analysed.length,
                  passing: gatesPassing,
                })
              }}
            </template>
          </p>

          <div class="stat-row">
            <div class="stat-cell">
              <span class="stat-key">{{ t('dashboard.bandRuns') }}</span>
              <span class="stat-val">{{ history.runs }}</span>
            </div>
            <div class="stat-cell">
              <span class="stat-key">{{ t('dashboard.bandPassed') }}</span>
              <span class="stat-val">{{ history.passed }}</span>
            </div>
            <div class="stat-cell">
              <span class="stat-key">{{ t('dashboard.bandFailed') }}</span>
              <span class="stat-val" :class="history.runs - history.passed > 0 ? 'score-warn' : ''">
                {{ history.runs - history.passed }}
              </span>
            </div>
          </div>
        </div>

        <!-- 第三栏：门禁通过比例和得分最低的项目，和 .hero-detail 并列，
             让面板右半边有内容而不是一片留白 -->
        <aside class="hero-side">
          <div v-if="gateSplit && minScore > 0" class="side-block">
            <div class="side-head">
              <span class="side-key">{{ t('dashboard.sideGateTitle') }}</span>
              <span class="side-val">
                {{ gateSplit.passed }}<span class="side-of">/{{ gateSplit.total }}</span>
              </span>
            </div>
            <div class="side-bar" role="img" :aria-label="t('dashboard.sideGateTitle')">
              <span
                class="side-bar-pass"
                :style="{ width: `${(gateSplit.passed / gateSplit.total) * 100}%` }"
              />
            </div>
          </div>

          <div v-if="lowestProjects.length" class="side-block">
            <div class="side-head">
              <span class="side-key">{{ t('dashboard.sideLowest') }}</span>
              <el-button
                text
                size="small"
                class="side-more"
                @click="emit('open-projects')"
              >
                {{ t('dashboard.sideAll') }}
              </el-button>
            </div>
            <ul class="side-list">
              <li
                v-for="p in lowestProjects"
                :key="p.id"
                @click="emit('open-project', p.id)"
              >
                <span class="side-name truncate">{{ p.name }}</span>
                <span class="side-score" :class="scoreClass(p.score)">{{ p.score.toFixed(1) }}</span>
              </li>
            </ul>
          </div>
        </aside>
      </div>

      <!-- 全历史刻度尺是辅助信息，放在面板下面 -->
      <div v-if="averageScore !== null" class="gauge">
        <div class="gauge-track">
          <div class="gauge-fill" :style="{ width: `${averageScore}%` }" />
          <div v-if="minScore > 0" class="gauge-gate" :style="{ left: `${minScore}%` }" />
          <span
            v-if="history.worst !== null"
            class="gauge-mark gauge-mark-worst"
            :style="{ left: `${history.worst}%` }"
          />
          <span class="gauge-mark gauge-mark-now" :style="{ left: `${averageScore}%` }" />
          <span
            v-if="history.best !== null"
            class="gauge-mark gauge-mark-best"
            :style="{ left: `${history.best}%` }"
          />
        </div>
        <div class="gauge-foot">
          <span class="gauge-foot-items">
            <span v-if="history.worst !== null">
              <b>{{ t('dashboard.gaugeWorst') }}</b> {{ history.worst.toFixed(1) }}
            </span>
            <span><b>{{ t('dashboard.gaugeNow') }}</b> {{ averageScore.toFixed(1) }}</span>
            <span v-if="minScore > 0">
              <b>{{ t('dashboard.gaugeLine') }}</b> {{ minScore }}
            </span>
            <span v-if="history.best !== null">
              <b>{{ t('dashboard.gaugeBest') }}</b> {{ history.best.toFixed(1) }}
            </span>
          </span>
          <span class="gauge-foot-scale">0 → 100</span>
        </div>
      </div>
    </div>

    <div class="hero-card card card-invert">
      <span class="label hero-card-label">{{ securityRisk.label }}</span>
      <div class="display-sm">{{ securityRisk.headline }}</div>
      <p class="hero-card-detail">{{ securityRisk.detail }}</p>

      <div v-if="criticalProjects.length" class="risk-projects">
        <div class="risk-projects-head">
          <span>{{ t('dashboard.affectedProjects') }}</span>
          <span class="risk-projects-count">{{ criticalProjects.length }}</span>
        </div>
        <ul class="risk-list">
          <!-- 这里不加 stagger-item：hero 刻意不做整体入场，而错峰样式依赖
               .reveal 祖先，挂上也永远不会触发 -->
          <li
            v-for="project in criticalProjects"
            :key="project.id"
            @click="emit('open-project', project.id)"
          >
            <span class="truncate">{{ project.name }}</span>
            <b>{{ project.count }}</b>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>

<style scoped>
.hero {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: var(--s-xl);
  align-items: stretch;
  padding: var(--s-lg) 0 var(--s-sm);
}

/* 评分卡：和右侧强调卡同一套外壳（白底、细描边、柔和投影）。
   里面再嵌一块浅一档的面板托住评分、评级和摘要——demo 的做法：
   分数是主角，所以它坐在一块被围起来的面上，而不是和页面融成一片。 */
.hero-main {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
  padding: var(--s-md);
  border-radius: var(--r-lg);
}

.hero-panel {
  position: relative;
  overflow: hidden;
  display: grid;
  /* 评分环 | 结论与统计 | 右栏 */
  grid-template-columns: auto minmax(0, 1.1fr) minmax(0, 1fr);
  align-items: center;
  gap: var(--s-xl);
  padding: var(--s-lg);
  min-width: 0;
  /* 撑满卡片里除刻度尺之外的剩余高度：右侧强调卡更高，网格会把这张卡拉到
     同样高，面板不跟着长高就会在底部留一大块空白 */
  flex: 1 1 auto;
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
}

/* 面板右半边的底纹，只是质感，不承载信息。
   用 slice 保证任何高度下圆都是正圆，不会被拉成椭圆。
   左边淡出：右栏的分隔线在那里，圆环全强度穿过会像把线截断了。 */
.wave-rings {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  width: 56%;
  height: 100%;
  color: var(--border);
  opacity: 0.85;
  pointer-events: none;
  z-index: 0;
  -webkit-mask-image: linear-gradient(to right, transparent, #000 22%);
  mask-image: linear-gradient(to right, transparent, #000 22%);
}

/* 除底纹外的内容都压在它上面 */
.hero-panel > :not(.wave-rings) {
  position: relative;
  z-index: 1;
}

/* 右栏：两块小信息，用一条竖线和中间栏分开 */
.hero-side {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
  min-width: 0;
  padding-left: var(--s-lg);
  border-left: 1px solid var(--border);
}

.side-block {
  min-width: 0;
}

.side-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--s-xs);
  margin-bottom: 6px;
}

.side-key {
  font-size: 11px;
  letter-spacing: 0.04em;
  color: var(--text-soft);
  white-space: nowrap;
}

.side-val {
  font-size: 15px;
  font-weight: 640;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}

.side-of {
  margin-left: 1px;
  font-size: 11px;
  font-weight: 500;
  color: var(--text-soft);
}

/* 双色条：通过的部分是绿色，其余留轨道色 */
.side-bar {
  position: relative;
  height: 6px;
  border-radius: var(--r-pill);
  overflow: hidden;
  background: var(--surface-strong);
}

.side-bar-pass {
  display: block;
  height: 100%;
  background: var(--sev-ok);
  border-radius: inherit;
  transition: width 0.4s var(--ease-out);
}

.side-more {
  font-size: 11px;
  padding: 0;
  height: auto;
  color: var(--text-muted);
}

.side-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
}

.side-list li {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--s-xs);
  padding: 3px 0;
  font-size: 12.5px;
  cursor: pointer;
  color: var(--text-body);
}

.side-list li:hover {
  color: var(--text);
}

.side-name {
  min-width: 0;
}

.side-score {
  font-weight: 620;
  font-variant-numeric: tabular-nums;
}

.hero-panel > .hero-detail {
  min-width: 0;
  display: flex;
  flex-direction: column;
  justify-content: center;
}

/* 一句话结论，压过旁边的说明。demo 的 h2 放在这一格的最上方。 */
.hero-heading {
  margin: 0 0 4px;
  font: var(--t-title-md);
  font-size: 19px;
  font-weight: 620;
  letter-spacing: -0.02em;
  color: var(--text);
}

.hero-sub {
  margin: 0 0 var(--s-md);
  font: var(--t-body-sm);
  font-size: 13px;
  color: var(--text-muted);
  max-width: 44ch;
  line-height: 1.45;
}

/* 三个数字排在同一基线上，间距拉开，评分环变大后这一行有空间 */
.stat-row {
  display: flex;
  gap: var(--s-xl);
}

.stat-cell {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.stat-key {
  font-size: 11.5px;
  letter-spacing: 0.04em;
  color: var(--text-soft);
  white-space: nowrap;
}

.stat-val {
  font-size: 23px;
  font-weight: 640;
  letter-spacing: -0.03em;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}

/* 全历史刻度尺是辅助信息，间距交给卡片自己的 gap，不再额外加外边距 */
.gauge {
  margin: 0 var(--s-sm) var(--s-xxs);
}

.gauge-track {
  position: relative;
  height: 8px;
  border-radius: var(--r-pill);
  background: var(--surface-card);
}

.gauge-fill {
  position: absolute;
  inset: 0 auto 0 0;
  border-radius: var(--r-pill);
  background: var(--sev-warning);
}

.gauge-gate {
  position: absolute;
  top: -5px;
  bottom: -5px;
  width: 2px;
  background: var(--text);
  opacity: 0.5;
}

.gauge-mark {
  position: absolute;
  top: 50%;
  width: 13px;
  height: 13px;
  border-radius: 50%;
  transform: translate(-50%, -50%);
  border: 2px solid var(--bg);
}

.gauge-mark-now {
  background: var(--sev-warning);
}
.gauge-mark-best {
  background: var(--sev-ok);
}
.gauge-mark-worst {
  background: var(--sev-critical);
}

.gauge-foot {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: var(--s-md);
  margin-top: 8px;
  font: var(--t-caption);
  font-size: 11px;
  color: var(--text-soft);
}

.gauge-foot-items {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-sm);
}

.gauge-foot b {
  font-weight: 600;
  color: var(--text-muted);
}

.gauge-foot-scale {
  flex: none;
}

/* 涉及项目放在一块凹槽里：比卡底低一档，顶部一道内阴影表示压进去 */
.risk-projects {
  margin-top: var(--s-sm);
  padding: 0 var(--s-sm);
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
  box-shadow: inset 0 1px 2px rgba(0, 0, 0, 0.04);
}

.risk-projects-head {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: var(--s-xs);
  margin-bottom: 2px;
  padding-top: var(--s-sm);
  font: var(--t-caption-up);
  font-size: 11px;
  letter-spacing: var(--ls-caption-up);
  text-transform: uppercase;
  color: var(--text-muted);
}

.risk-projects-count {
  font-variant-numeric: tabular-nums;
}

.risk-list {
  height: 110px;
  overflow-y: auto;
  overscroll-behavior: contain;
  margin: 0;
  padding: 0 10px 0 0;
  list-style: none;
}

.risk-list li {
  display: flex;
  justify-content: space-between;
  gap: var(--s-xs);
  height: 22px;
  line-height: 22px;
  font: var(--t-body-sm);
  font-size: 13px;
  cursor: pointer;
  opacity: 0.92;
}

.risk-list li:hover {
  opacity: 1;
  background: var(--surface);
}

.risk-list li b {
  flex: none;
  font-variant-numeric: tabular-nums;
}

.risk-list::-webkit-scrollbar {
  width: 6px;
}

.risk-list::-webkit-scrollbar-track {
  background: transparent;
}

.risk-list::-webkit-scrollbar-thumb {
  background: var(--line-strong);
  border-radius: var(--r-pill);
}

.risk-list::-webkit-scrollbar-thumb:hover {
  background: var(--text-soft);
}

/* 强调卡：白底和其它卡一样，靠更重的投影和描边抬起来，不靠上色。
   单色方案里没有彩色状态卡，含义由标签和数字承担 */
.hero-card {
  width: 300px;
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
  padding: var(--s-lg);
  background: var(--surface);
  border-color: var(--card-line);
  box-shadow: var(--shadow-raised);
}

.hero-card::after {
  box-shadow: var(--shadow-raised-hover);
}

.hero-card-label {
  color: var(--text-muted);
}

.hero-card-detail {
  margin: 0;
  font: var(--t-body-sm);
  color: var(--text-muted);
  line-height: 1.5;
}

.truncate {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  /* flex 子项默认 min-width: auto，长项目名会把整行撑宽而不是收成省略号 */
  min-width: 0;
}

@media (max-width: 1000px) {
  .hero {
    grid-template-columns: 1fr;
    gap: var(--s-lg);
    align-items: start;
  }
  .hero-card {
    width: 100%;
  }
}

/* 三栏在窄屏会挤到 200px 以下，项目名截成空白，改为两行：环和结论并排，右栏落到下面 */
@media (max-width: 1180px) {
  .hero-panel {
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--s-lg);
  }
  .hero-side {
    grid-column: 1 / -1;
    flex-direction: row;
    align-items: center;
    gap: var(--s-xl);
    padding-left: 0;
    padding-top: var(--s-md);
    border-left: none;
    border-top: 1px solid var(--border);
  }
  .hero-side > .side-block {
    flex: 1 1 0;
  }
}

/* 更窄时整体单列堆叠 */
@media (max-width: 720px) {
  .hero-panel {
    grid-template-columns: 1fr;
    justify-items: start;
  }
  .hero-side {
    flex-direction: column;
    align-items: stretch;
    gap: var(--s-md);
  }
}
</style>
