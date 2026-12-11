import { formatUsdt } from 'src/utils/format'

// 掛單擁有者為商家：賣幣掛單的賣方是商家，買幣掛單的買方是商家
const partyOf = (order, operatorType) => {
  const merchantRole = order.side === 'sell' ? 'seller' : 'buyer'
  return operatorType === merchantRole ? 'merchant' : 'user'
}

const logText = (order, log, t) => {
  const { operatorType, toStatus, remark } = log
  const actor = ['buyer', 'seller'].includes(operatorType)
    ? t(`order.actor.${partyOf(order, operatorType)}`)
    : t(`order.actor.${operatorType}`, operatorType)
  const key = toStatus === 'cancelled' && operatorType === 'admin' ? 'adminCancelled' : toStatus
  const text = t(`order.log.${order.side}.${key}`, {
    actor,
    amount: formatUsdt(order.cryptoAmount),
    defaultValue: `${actor}：${toStatus}`,
  })
  return remark ? `${text}（${remark}）` : text
}

// 狀態紀錄與催辦紀錄合併為一條依時間排序的處理紀錄
export const timelineOf = (order, t) => [
  ...order.logs.map((log) => ({ at: log.createdAt, text: logText(order, log, t) })),
  ...(order.reminders ?? []).map((r) => ({ at: r.createdAt, text: t('order.detail.reminded') })),
].sort((a, b) => new Date(a.at) - new Date(b.at))
