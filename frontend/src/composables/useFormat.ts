import { useI18n } from 'vue-i18n'

import {
  formatAxisDate,
  formatDate,
  formatPercent,
  formatRelative,
  isExplicitModules,
  projectLanguages,
  renderRelative,
  severityKey,
} from '@/api/format'
import type { Issue, ProjectModule } from '@/api/types'

// 在 setup 中调用，读 locale.value 建立响应式依赖
export function useFormat() {
  const { t, te, locale } = useI18n()

  // JS/TS 用缩写以适配内联渲染，表单下拉框空间充足，仍用全称
  const languageLabel = (language: string) => {
    if (language === 'javascript') return t('projectsView.languageShort_javascript')
    const key = `projectsView.language_${language}`
    return te(key) ? t(key) : String(language)
  }

  return {
    t,

    severityLabel: (severity: string) => t(`severity.${severityKey(severity)}`),

    // 无法识别的状态回退原始值
    statusLabel: (status: string) => {
      const raw = String(status).toLowerCase()
      const name = raw === 'false_positive' ? 'falsePositive' : raw
      const key = `status.${name}`
      return te(key) ? t(key) : String(status)
    },

    triggerLabel: (trigger: string) => {
      const map: Record<string, string> = {
        manual: 'project.triggerManual',
        cli: 'project.triggerCli',
        ci: 'project.triggerCi',
        schedule: 'project.triggerSchedule',
      }
      const key = map[String(trigger).toLowerCase()]
      return key ? t(key) : String(trigger)
    },

    analyzerLabel: (name: string) => {
      const key = `analyzer.${String(name).toLowerCase()}.name`
      return te(key) ? t(key) : String(name)
    },

    languageLabel,

    // 多语言项目拼接所有模块语言（如 Go · JS/TS），单语言项目与原 languageLabel 保持一致
    projectLanguageLabel: (project: { language: string; modules?: ProjectModule[] | null }) =>
      projectLanguages(project.language, project.modules).map(languageLabel).join(' · '),

    // 多模块项目生成路径摘要供 tooltip 展示，单根目录项目返回空串
    projectModulesTooltip: (modules?: ProjectModule[] | null) => {
      if (!isExplicitModules(modules) || !modules) return ''
      return modules.map((m) => `${m.path || '.'} (${languageLabel(m.language)})`).join(', ')
    },

    // 传入 locale.value 以便随语言更新
    formatDate: (value: string | null | undefined) => formatDate(value, locale.value),

    // 轴标签不走 locale，保持数字等宽
    formatAxisDate,

    formatRelative: (value: string | null | undefined) =>
      renderRelative(formatRelative(value), locale.value, {
        never: t('common.never'),
        justNow: t('common.justNow'),
      }),

    formatPercent,

    // 传递依赖附完整链路，表格与独立详情页共用同一套提示口径
    originHint: (issue: Pick<Issue, 'origin' | 'dependencyPath'>) => {
      const path = issue.dependencyPath ?? []
      if (issue.origin === 'transitive' && path.length > 1) {
        return t('issue.originTransitiveHint', { path: path.join(' > ') })
      }
      return t(`issue.originHint_${issue.origin}`)
    },
  }
}
