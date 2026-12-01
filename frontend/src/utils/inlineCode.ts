// 先做 HTML 转义再把反引号片段替换为 <code>，顺序不能反，结果仅用于受控文案的 v-html
export function renderInlineCode(text: string): string {
  const escaped = text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
  return escaped.replace(/`([^`]+)`/g, '<code>$1</code>')
}
