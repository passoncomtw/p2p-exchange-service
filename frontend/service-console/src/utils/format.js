export const EMPTY = '—'

const isBlank = (value) => value === null || value === undefined || value === ''

const groupThousands = (digits) => digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',')

const parseDecimal = (value) => {
  if (isBlank(value)) return null
  const text = typeof value === 'number' ? value.toFixed(8) : String(value)
  const match = text.match(/^(-?)(\d+)(?:\.(\d*))?$/)
  if (!match) return null
  const [, sign, integer, fraction = ''] = match
  return { sign, integer: groupThousands(integer), fraction }
}

// USDT 一律無條件捨去至 2 位；以字串截斷避免浮點進位
export const formatUsdt = (value) => {
  const decimal = parseDecimal(value)
  if (!decimal) return EMPTY
  return `${decimal.sign}${decimal.integer}.${decimal.fraction.padEnd(2, '0').slice(0, 2)}`
}

// 掛單單價：至少 2 位小數，超過 2 位的有效數字完整保留
export const formatPrice = (value) => {
  const decimal = parseDecimal(value)
  if (!decimal) return EMPTY
  return `${decimal.sign}${decimal.integer}.${decimal.fraction.replace(/0+$/, '').padEnd(2, '0')}`
}

export const formatSignedUsdt = (value) => {
  if (!value) return EMPTY
  return `${value > 0 ? '+' : '−'}${formatUsdt(Math.abs(value))}`
}

// 新台幣金額與匯率：最多 2 位小數，以字串截斷避免浮點誤差
export const formatTwd = (value) => {
  const usdtStyle = formatUsdt(value)
  return usdtStyle === EMPTY ? EMPTY : usdtStyle.replace(/\.?0+$/, '')
}

const TAIPEI = new Intl.DateTimeFormat('en-US', {
  timeZone: 'Asia/Taipei', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
})

const taipeiParts = (iso) => Object.fromEntries(TAIPEI.formatToParts(new Date(iso)).map(({ type, value }) => [type, value]))

const formatTaipei = (iso, format) => (iso ? format(taipeiParts(iso)) : EMPTY)

// 以下皆為台北時間
export const formatDate = (iso) => formatTaipei(iso, ({ month, day }) => `${month}/${day}`)
export const formatTime = (iso) => formatTaipei(iso, ({ hour, minute }) => `${hour}:${minute}`)
export const formatDateTime = (iso) => (iso ? `${formatDate(iso)} ${formatTime(iso)}` : EMPTY)
// 「YYYY-MM-DD」，用於判斷是否同一天
export const taipeiDay = (iso) => formatTaipei(iso, ({ year, month, day }) => `${year}-${month}-${day}`)
