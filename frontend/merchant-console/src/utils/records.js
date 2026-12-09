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

// 帳本 amount 的正負號依異動的那個餘額而定，換算成可用與鎖定兩欄；分類由伺服端篩選，前端只負責顯示
const AVAILABLE = (a) => [a, 0n]
const LOCKED = (a) => [0n, a]
const LEDGER_MOVES = {
  freeze: (a) => [a, -a],
  unfreeze: (a) => [a, -a],
  transfer_out: LOCKED,
  transfer_in: AVAILABLE,
  deposit: AVAILABLE,
  crypto_deposit: AVAILABLE,
  fiat_deposit: AVAILABLE,
  fiat_dep_lock: LOCKED,
  fiat_dep_credit: AVAILABLE,
  fiat_dep_release: LOCKED,
  withdraw: LOCKED,
  crypto_withdraw: LOCKED,
  fiat_withdraw: LOCKED,
  fee_deduct: LOCKED,
}

// 後端流水沒有 id，列的 key 以本頁序號代替
export const toLedgerRow = (entry, index) => {
  const [available, locked] = (LEDGER_MOVES[entry.type] ?? AVAILABLE)(toUnits(entry.amount))
  return {
    id: index,
    time: entry.createdAt,
    type: entry.type,
    available,
    locked,
    ref: entry.refOrderNo || '',
  }
}
