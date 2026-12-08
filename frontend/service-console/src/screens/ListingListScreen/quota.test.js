import { describe, expect, it } from 'vitest'
import { listingQuota } from './quota'

const listing = { filledAmount: '20', reservedAmount: '10.1', remainingAmount: '69.9' }

describe('listingQuota', () => {
  it('已成交取 filledAmount', () => {
    expect(listingQuota({ ...listing, status: 'active' })).toEqual({ sold: '20', reserved: '10.1', remaining: '69.9' })
  })

  it('已下架仍顯示成交量，剩餘為 0', () => {
    expect(listingQuota({ ...listing, status: 'cancelled' })).toEqual({ sold: '20', reserved: '10.1', remaining: '0' })
  })
})
