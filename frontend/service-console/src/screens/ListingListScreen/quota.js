// 下架後剩餘可購已解除鎖定
export const listingQuota = ({ status, filledAmount, reservedAmount, remainingAmount }) => ({
  sold: filledAmount,
  reserved: reservedAmount,
  remaining: status === 'cancelled' ? '0' : remainingAmount,
})
