import type { RealtimeEvent } from '@/hooks/realtimeEvents';

export const ORDER_EVENTS: readonly RealtimeEvent[] = ['order.status.changed'];
export const WALLET_EVENTS: readonly RealtimeEvent[] = ['wallet.balance.changed'];
/** 訂單成立、放行與取消也會變動錢包餘額 */
export const BALANCE_EVENTS: readonly RealtimeEvent[] = [...ORDER_EVENTS, ...WALLET_EVENTS];
