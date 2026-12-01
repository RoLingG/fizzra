import { onBeforeUnmount, onMounted } from 'vue'
import { storeToRefs } from 'pinia'

import { useScanStore, type ScanEvent } from '@/stores/scan'

export type { ScanEvent }

/**
 * 绑定组件生命周期的扫描事件订阅封装，底层复用全局 Pinia scanStore 的单一 SSE 连接
 *
 * 切页时不再反复断开并重建 EventSource，仅在组件卸载时移除当前页面的回调
 */
export function useScanEvents(onEvent: (ev: ScanEvent) => void, onReady?: () => void) {
  const scanStore = useScanStore()
  const { connected } = storeToRefs(scanStore)
  let unsubscribe: (() => void) | null = null

  onMounted(() => {
    unsubscribe = scanStore.subscribe(onEvent, onReady)
  })
  onBeforeUnmount(() => {
    unsubscribe?.()
    unsubscribe = null
  })

  return { connected }
}
