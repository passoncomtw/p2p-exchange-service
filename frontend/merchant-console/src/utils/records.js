import { EMPTY, sumUnits, toUnits } from './money'

const OPEN_ORDER_STATUSES = ['matched', 'paid', 'releasing']

export const formatTime = (iso) => {
  if (!iso) return EMPTY
  return new Date(iso).toLocaleString('en-US', {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).replace(',', '')
}

// 放行逾時由後端判定，不是訂單狀態，僅供顯示與分頁
export const orderStatus = (order) => (order.releaseOverdue ? 'overdue' : order.status)

export const maskUid = (id) => `U****${String(id).padStart(4, '0').slice(-4)}`

// 掛單額度：成交與保留由該掛單的訂單加總，剩餘取後端值（下架後已解除鎖定）
export const listingUsage = (listing, orders) => {
  const own = orders.filter((order) => order.listingId === listing.id)
  const amountsOf = (statuses, amountOf) => sumUnits(own.filter((o) => statuses.includes(o.status)).map(amountOf))
  return {
    sold: amountsOf(['completed'], (o) => o.releasedAmount ?? o.cryptoAmount),
    reserved: amountsOf(OPEN_ORDER_STATUSES, (o) => o.cryptoAmount),
    remaining: listing.status === 'cancelled' ? 0n : toUnits(listing.remainingAmount),
    total: toUnits(listing.totalAmount),
  }
}

// 帳本 amount 的正負號依異動的那個餘額而定，換算成可用與鎖定兩欄
const LEDGER_TYPES = {
  freeze: { category: 'lock', move: (a) => [a, -a] },
  unfreeze: { category: 'lock', move: (a) => [a, -a] },
  transfer_out: { category: 'release', move: (a) => [0n, a] },
  transfer_in: { category: 'other', move: (a) => [a, 0n] },
  deposit: { category: 'deposit', move: (a) => [a, 0n] },
  crypto_deposit: { category: 'deposit', move: (a) => [a, 0n] },
  fiat_deposit: { category: 'deposit', move: (a) => [a, 0n] },
  withdraw: { category: 'withdraw', move: (a) => [0n, a] },
  crypto_withdraw: { category: 'withdraw', move: (a) => [0n, a] },
  fiat_withdraw: { category: 'withdraw', move: (a) => [0n, a] },
  fee_deduct: { category: 'other', move: (a) => [a, 0n] },
}

export const toLedgerRow = (entry, index) => {
  const type = LEDGER_TYPES[entry.type] ?? { category: 'other', move: (a) => [a, 0n] }
  const [available, locked] = type.move(toUnits(entry.amount))
  return {
    id: index,
    time: entry.createdAt,
    type: entry.type,
    category: type.category,
    available,
    locked,
    ref: entry.refOrderNo || '',
  }
}
