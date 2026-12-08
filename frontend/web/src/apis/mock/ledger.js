import { db } from './db'
import { respond } from './client'

const CATEGORY_TYPES = {
  release: ['release'],
  buy: ['buy'],
  withdraw: ['withdraw', 'withdrawRejected'],
  listing: ['listingLock'],
}

const inCategory = (category) => (row) => category === 'all' || CATEGORY_TYPES[category].includes(row.type)

export const LEDGER_CATEGORIES = ['all', ...Object.keys(CATEGORY_TYPES)]

export const ledgerApi = {
  list: ({ category, limit, offset }) => {
    const matched = db.ledger.filter(inCategory(category))
    const counts = Object.fromEntries(LEDGER_CATEGORIES.map((c) => [c, db.ledger.filter(inCategory(c)).length]))
    return respond({ list: matched.slice(offset, offset + limit), total: matched.length, counts })
  },
}
