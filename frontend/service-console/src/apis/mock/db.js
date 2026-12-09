// 尚無後端 API 的模擬資料，僅存在瀏覽器記憶體，重新整理即還原
const WALLET_OWNERS = ['金穗兌換（商家）', '海港數位（商家）', '晨光資產（商家）', '青松交易（商家）']
const HISTORY_AMOUNTS = [500, 1200, 300, 2000, 800, 650, 1500, 400]

const ledgerHistory = () => Array.from({ length: 40 }, (_, i) => {
  const date = `10/${String(16 - Math.floor(i / 4)).padStart(2, '0')}`
  const time = `${date} ${String(21 - (i % 4) * 3).padStart(2, '0')}:${String((i * 23) % 60).padStart(2, '0')}`
  const amount = HISTORY_AMOUNTS[i % HISTORY_AMOUNTS.length]
  const dateCode = date.replace('/', '')
  const orderRef = `P2026${dateCode}-${1000 + i * 13}`
  const base = { id: `H${i}`, time }

  if (i % 5 === 4) {
    return { ...base, wallet: `U****${1000 + i * 37}（使用者）`, type: 'withdraw', available: 0, locked: -amount, ref: `W2026${dateCode}-${10 + i}` }
  }
  if (i % 2 === 0) {
    return { ...base, wallet: WALLET_OWNERS[i % 4], type: 'release', available: 0, locked: -amount, ref: orderRef }
  }
  return { ...base, wallet: `U****${2000 + i * 41}（使用者）`, type: 'buy', available: amount, locked: 0, ref: orderRef }
})

export const db = {
  ledger: [
    { id: 'L1', time: '10/17 11:07', wallet: '金穗兌換（商家）', type: 'release', available: 0, locked: -1000, ref: 'P20261017-3350' },
    { id: 'L2', time: '10/17 11:07', wallet: 'U****0912（使用者）', type: 'buy', available: 1000, locked: 0, ref: 'P20261017-3350' },
    { id: 'L3', time: '10/17 10:36', wallet: '晨光資產（商家）', type: 'release', available: 0, locked: -2000, ref: 'P20261017-3296' },
    { id: 'L4', time: '10/17 10:36', wallet: 'U****2245（使用者）', type: 'buy', available: 2000, locked: 0, ref: 'P20261017-3296' },
    { id: 'L5', time: '10/16 18:40', wallet: '金穗兌換（商家）', type: 'listingLock', available: -10000, locked: 10000, ref: 'AD-10255' },
    ...ledgerHistory(),
  ],
  orderStats: { turnoverTwd: 97550, completedCount: 2, inProgressCount: 4 },
}
