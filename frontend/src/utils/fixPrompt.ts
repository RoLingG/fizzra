import type { Issue } from '@/api/types'

/**
 * 将单条扫描问题拼装成高密度、零依赖的修复指令，可直接粘贴给
 * GoLand AI、Claude Code、Codex、Cursor 等编码代理使用
 */
export function buildFixPrompt(issue: Issue, locale = 'en'): string {
  const isZh = locale.toLowerCase().startsWith('zh')
  const location = issue.file
    ? issue.line
      ? `${issue.file}:${issue.line}${issue.column ? `:${issue.column}` : ''}`
      : issue.file
    : isZh
      ? '项目级（无单一文件位置）'
      : 'Project-wide (no single file location)'

  const lang = issue.fix?.language || inferCodeLang(issue.file)
  const lines: string[] = []

  if (isZh) {
    lines.push('请基于以下 Fizzra 确定性扫描结果定位并修复该问题（先核对上下文与调用方，保持最小、符合项目规范的改动）：')
    lines.push('')
    lines.push(`- **问题 ID**：\`${issue.id}\``)
    lines.push(`- **等级 / 分析器 / 规则**：\`${issue.severity}\` / \`${issue.analyzer}\` / \`${issue.rule}\``)
    lines.push(`- **位置**：\`${location}\``)
    if (issue.origin) {
      lines.push(`- **依赖来源**：\`${issue.origin}\``)
    }
    if (issue.dependencyPath?.length) {
      lines.push(`- **依赖链路**：\`${issue.dependencyPath.join(' -> ')}\``)
    }
    lines.push(`- **问题描述**：${issue.message}`)
    if (issue.advice) {
      lines.push(`- **修复建议**：${issue.advice}`)
    }
    if (issue.docUrl) {
      lines.push(`- **规则文档**：${issue.docUrl}`)
    }
    if (issue.code) {
      lines.push('')
      lines.push('### 命中源码片段')
      lines.push(`\`\`\`${lang}`)
      lines.push(issue.code.trimEnd())
      lines.push('```')
    }
    if (issue.fix?.before || issue.fix?.after) {
      lines.push('')
      lines.push('### 参考修复示例')
      if (issue.fix.before) {
        lines.push('修改前：')
        lines.push(`\`\`\`${lang}`)
        lines.push(issue.fix.before.trimEnd())
        lines.push('```')
      }
      if (issue.fix.after) {
        lines.push('修改后：')
        lines.push(`\`\`\`${lang}`)
        lines.push(issue.fix.after.trimEnd())
        lines.push('```')
      }
      if (issue.fix.note) {
        lines.push(`说明：${issue.fix.note}`)
      }
    }
    lines.push('')
    lines.push('### 验收要求')
    lines.push(`1. 如已接入 Fizzra MCP，修改完成后请调用 \`fizzra_verify(issueIds: ["${issue.id}"])\` 验证该指纹已消除且未引入新问题。`)
    lines.push(`2. 若未接入 MCP，请在仓库根目录运行 \`fizzra scan . --analyzers ${issue.analyzer}\` 与项目原有测试确认回归通过。`)
    return lines.join('\n')
  }

  lines.push(
    'Fix the following deterministic code quality issue reported by Fizzra. Inspect surrounding context and callers first, then apply a minimal, idiomatic fix:',
  )
  lines.push('')
  lines.push(`- **Issue ID**: \`${issue.id}\``)
  lines.push(`- **Severity / Analyzer / Rule**: \`${issue.severity}\` / \`${issue.analyzer}\` / \`${issue.rule}\``)
  lines.push(`- **Location**: \`${location}\``)
  if (issue.origin) {
    lines.push(`- **Dependency Origin**: \`${issue.origin}\``)
  }
  if (issue.dependencyPath?.length) {
    lines.push(`- **Dependency Chain**: \`${issue.dependencyPath.join(' -> ')}\``)
  }
  lines.push(`- **Message**: ${issue.message}`)
  if (issue.advice) {
    lines.push(`- **Why This Matters / Advice**: ${issue.advice}`)
  }
  if (issue.docUrl) {
    lines.push(`- **Rule Docs**: ${issue.docUrl}`)
  }
  if (issue.code) {
    lines.push('')
    lines.push('### Flagged Source Snippet')
    lines.push(`\`\`\`${lang}`)
    lines.push(issue.code.trimEnd())
    lines.push('```')
  }
  if (issue.fix?.before || issue.fix?.after) {
    lines.push('')
    lines.push('### Reference Fix Example')
    if (issue.fix.before) {
      lines.push('Before:')
      lines.push(`\`\`\`${lang}`)
      lines.push(issue.fix.before.trimEnd())
      lines.push('```')
    }
    if (issue.fix.after) {
      lines.push('After:')
      lines.push(`\`\`\`${lang}`)
      lines.push(issue.fix.after.trimEnd())
      lines.push('```')
    }
    if (issue.fix.note) {
      lines.push(`Note: ${issue.fix.note}`)
    }
  }
  lines.push('')
  lines.push('### Verification')
  lines.push(
    `1. If Fizzra MCP is connected, run \`fizzra_verify(issueIds: ["${issue.id}"])\` after editing to verify the issue is resolved with zero newly introduced findings.`,
  )
  lines.push(
    `2. Otherwise run \`fizzra scan . --analyzers ${issue.analyzer}\` from the repository root along with the project's test suite.`,
  )
  return lines.join('\n')
}

function inferCodeLang(file?: string): string {
  if (!file) return ''
  const lower = file.toLowerCase()
  const idx = lower.lastIndexOf('.')
  if (idx < 0) return ''
  switch (lower.slice(idx + 1)) {
    case 'go':
      return 'go'
    case 'ts':
    case 'tsx':
      return 'ts'
    case 'js':
    case 'jsx':
    case 'mjs':
    case 'cjs':
      return 'js'
    case 'vue':
      return 'vue'
    case 'py':
      return 'python'
    case 'rs':
      return 'rust'
    case 'java':
      return 'java'
    case 'cs':
      return 'csharp'
    case 'c':
    case 'h':
      return 'c'
    case 'cc':
    case 'cpp':
    case 'cxx':
    case 'hpp':
      return 'cpp'
    case 'php':
      return 'php'
    case 'sh':
    case 'bash':
      return 'bash'
    case 'yml':
    case 'yaml':
      return 'yaml'
    case 'json':
      return 'json'
    default:
      return ''
  }
}
