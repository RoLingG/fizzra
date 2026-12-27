import { reactive } from 'vue'

export interface ConfirmFact {
  label: string
  value: string
  mono?: boolean
}

export interface ConfirmOptions {
  title: string
  body?: string
  warning?: string
  facts?: ConfirmFact[]
  note?: string
  confirmWord?: string
  confirmWordHint?: string
  confirmText?: string
}

export interface ConfirmDialogState {
  open: boolean
  title: string
  body: string
  warning: string
  facts: ConfirmFact[]
  note: string
  confirmWord: string
  confirmWordHint: string
  confirmText: string
  typed: string
}

/**
 * 基于 Promise 的危险操作确认框状态机，配合 ConfirmDialog.vue 使用
 *
 * 把开关、文案、可选结构化摘要（facts）、隐私说明（note）、确认词输入与 resolve 回调收敛在一处，
 * 消除各视图重复维护 confirmOpen / confirmResolve 的样板代码
 */
export function useConfirmDialog() {
  const state = reactive<ConfirmDialogState>({
    open: false,
    title: '',
    body: '',
    warning: '',
    facts: [],
    note: '',
    confirmWord: '',
    confirmWordHint: '',
    confirmText: '',
    typed: '',
  })

  let resolver: ((ok: boolean) => void) | null = null

  function ask(options: ConfirmOptions): Promise<boolean> {
    state.title = options.title
    state.body = options.body ?? ''
    state.warning = options.warning ?? ''
    state.facts = options.facts ?? []
    state.note = options.note ?? ''
    state.confirmWord = options.confirmWord ?? ''
    state.confirmWordHint = options.confirmWordHint ?? ''
    state.confirmText = options.confirmText ?? ''
    state.typed = ''
    state.open = true

    return new Promise<boolean>((resolve) => {
      resolver = resolve
    })
  }

  function settle(ok: boolean) {
    state.open = false
    resolver?.(ok)
    resolver = null
  }

  return {
    state,
    ask,
    settle,
  }
}
