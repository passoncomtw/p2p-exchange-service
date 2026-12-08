const SCALE_DIGITS = 18

// 以整數運算相減，避免浮點誤差
const toUnits = (text) => {
  const [integer, fraction = ''] = String(text).split('.')
  return BigInt(integer + fraction.padEnd(SCALE_DIGITS, '0'))
}

const fromUnits = (units) => {
  const digits = units.toString().padStart(SCALE_DIGITS + 1, '0')
  return `${digits.slice(0, -SCALE_DIGITS)}.${digits.slice(-SCALE_DIGITS)}`
}

// 下架後剩餘可購已解除鎖定；之後取消的訂單不回補掛單剩餘量，成交數量無法由列表欄位推得（回傳 null）
export const listingQuota = ({ status, totalAmount, remainingAmount, reservedAmount }) => {
  if (status === 'cancelled') return { sold: null, reserved: reservedAmount, remaining: '0' }
  const sold = toUnits(totalAmount) - toUnits(remainingAmount) - toUnits(reservedAmount)
  return { sold: fromUnits(sold), reserved: reservedAmount, remaining: remainingAmount }
}
