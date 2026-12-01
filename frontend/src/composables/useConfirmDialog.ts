import { reactive } from 'vue'

export interface ConfirmOptions {
  title: string
  body: string
  warning?: string
  confirmWord?: string
  confirmWordHint?: string
  confirmText?: string
}

export interface ConfirmDialogState {
  open: boolean
  title: string
  body: string
  warning: string
  confirmWord: string
  confirmWordHint: string
  confirmText: string
  typed: string
}

/**
 * 基于 Promise 的危险操作确认框状态机，配合 ConfirmDialog.vue 使用
 *
 * 把开关、文案、可选确认词输入与 resolve 回调收敛在一处，消除各视图重复维护
 * confirmOpen / confirmResolve 的样板代码
 */
export function useConfirmDialog() {
  const state = reactive<ConfirmDialogState>({
    open: false,
    title: '',
    body: '',
    warning: '',
    confirmWord: '',
    confirmWordHint: '',
    confirmText: '',
    typed: '',
  })

  let resolver: ((ok: boolean) => void) | null = null

  function ask(options: ConfirmOptions): Promise<boolean> {
    state.title = options.title
    state.body = options.body
    state.warning = options.warning ?? ''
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
