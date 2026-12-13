/** 後端經 WebSocket 推送、App 需要重新讀取資料的事件。 */
export type RealtimeEvent = 'order.status.changed' | 'wallet.balance.changed';

type Listener = (event: RealtimeEvent) => void;

const listeners = new Set<Listener>();

export function emitRealtimeEvent(event: RealtimeEvent): void {
  listeners.forEach((listener) => listener(event));
}

export function subscribeRealtimeEvents(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
