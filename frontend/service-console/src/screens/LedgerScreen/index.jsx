import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { FilterTabs } from 'src/components/FilterTabs'
import { NumberedPager } from 'src/components/NumberedPager'
import { MutedText, SecondaryText } from 'src/components/CellText'
import { bodyPaddingSx } from 'src/theme/tableSx'
import { EMPTY, formatDateTime, formatUsdt } from 'src/utils/format'
import { balanceChanges, LEDGER_CATEGORIES, listingSideOf, typeLabelKey } from './categories'
import { useLedgers } from './useLedgers'

const PAGE_SIZE = 20

// 帶正負號的金額（字串，避免浮點誤差）
const formatSigned = (amount) => {
  if (amount == null) return EMPTY
  return amount.startsWith('-') ? `−${formatUsdt(amount.slice(1))}` : `+${formatUsdt(amount)}`
}

const LedgerScreen = () => {
  const { t } = useTranslation()
  const [categoryId, setCategoryId] = useState('all')
  const [page, setPage] = useState(1)
  const category = LEDGER_CATEGORIES.find((c) => c.id === categoryId)
  const { rows, total, loading, error, countOf } = useLedgers(category, page, PAGE_SIZE)

  const selectCategory = (nextId) => {
    setCategoryId(nextId)
    setPage(1)
  }

  const columns = [
    { key: 'createdAt', label: t('ledger.column.time'), mono: true, render: (g) => <MutedText>{formatDateTime(g.createdAt)}</MutedText> },
    { key: 'ownerName', label: t('ledger.column.wallet') },
    { key: 'type', label: t('ledger.column.type'), render: (g) => t(`ledger.type.${typeLabelKey(g)}`, { defaultValue: g.type }) },
    {
      key: 'side',
      label: t('ledger.column.side'),
      render: (g) => <SecondaryText>{listingSideOf(g) ? t(`listing.side.${listingSideOf(g)}`) : EMPTY}</SecondaryText>,
    },
    { key: 'available', label: t('ledger.column.available'), align: 'right', mono: true, render: (g) => formatSigned(balanceChanges(g).available) },
    { key: 'locked', label: t('ledger.column.locked'), align: 'right', mono: true, render: (g) => formatSigned(balanceChanges(g).locked) },
    { key: 'ref', label: t('ledger.column.ref'), mono: true, render: (g) => <MutedText>{g.ref || EMPTY}</MutedText> },
  ]

  return (
    <PageStack>
      <CurrencySelect />
      <FilterTabs
        label={t('ledger.categoryLabel')}
        value={categoryId}
        onChange={selectCategory}
        options={LEDGER_CATEGORIES.map((c) => ({ value: c.id, label: t(`ledger.category.${c.id}`), count: countOf(c) }))}
      />
      <Box sx={bodyPaddingSx('13px')}>
        <DataTable columns={columns} rows={rows} loading={loading} error={error} emptyText={t('ledger.empty')} minWidth={820} />
      </Box>
      <NumberedPager
        label={t('ledger.pagerLabel')}
        page={page}
        pageCount={Math.ceil(total / PAGE_SIZE)}
        onChange={setPage}
        summary={t('ledger.summary', {
          from: total ? (page - 1) * PAGE_SIZE + 1 : 0,
          to: Math.min(page * PAGE_SIZE, total),
          total,
          size: PAGE_SIZE,
        })}
      />
    </PageStack>
  )
}

export default LedgerScreen
