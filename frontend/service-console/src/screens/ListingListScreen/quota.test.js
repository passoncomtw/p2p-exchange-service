import { describe, expect, it } from 'vitest'
import { listingQuota } from './quota'

const listing = { totalAmount: '100', remainingAmount: '69.9', reservedAmount: '10.1' }

describe('listingQuota', () => {
  it('上架中以總量扣除剩餘與保留得成交量', () => {
    expect(listingQuota({ ...listing, status: 'active' }).sold).toBe('20.000000000000000000')
  })

  it('已下架不推算成交量，剩餘為 0', () => {
    expect(listingQuota({ ...listing, status: 'cancelled' })).toEqual({ sold: null, reserved: '10.1', remaining: '0' })
  })
})
