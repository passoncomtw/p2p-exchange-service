import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, InputAdornment, OutlinedInput, Pagination, PaginationItem, Typography } from '@mui/material'
import { Search as SearchIcon } from '@mui/icons-material'
import { DataTable } from 'src/components/DataTable'
import { PageStack } from 'src/components/PageStack'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { walletApi } from 'src/apis/wallet'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { FilterTabs } from 'src/components/FilterTabs'
import { Row } from 'src/components/Row'
import { EMPTY, formatSignedUnits } from 'src/utils/money'
import { formatTime, toLedgerRow } from 'src/utils/records'
import { monoSx } from 'src/theme/sx'

const PAGE_SIZE = 20
const CATEGORIES = ['all', 'deposit', 'lock', 'release', 'withdraw']

const inCategory = (row, category) => category === 'all' || row.category === category

const LedgerScreen = () => {
  const { t } = useTranslation()
  const ledgers = useRequest(useCallback(async () => (await walletApi.ledgers()).map(toLedgerRow), []))
  const [category, setCategory] = useState('all')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)

  const all = ledgers.data ?? []
  const matched = all.filter((row) => inCategory(row, category) && row.ref.toLowerCase().includes(query.toLowerCase()))
  const pageCount = Math.max(1, Math.ceil(matched.length / PAGE_SIZE))
  const current = Math.min(page, pageCount)
  const start = (current - 1) * PAGE_SIZE

  const columns = [
    { key: 'time', label: t('ledger.column.time'), mono: true, render: (g) => <Box component="span" sx={{ color: tokens.textMuted }}>{formatTime(g.time)}</Box> },
    { key: 'type', label: t('ledger.column.type'), render: (g) => t(`ledger.type.${g.type}`, { defaultValue: g.type }) },
    { key: 'available', label: t('ledger.column.available'), align: 'right', mono: true, render: (g) => formatSignedUnits(g.available) },
    { key: 'locked', label: t('ledger.column.locked'), align: 'right', mono: true, render: (g) => formatSignedUnits(g.locked) },
    { key: 'ref', label: t('ledger.column.ref'), mono: true, render: (g) => g.ref || EMPTY },
  ]

  return (
    <PageStack>
      <Row>
        <CurrencySelect />
        <FilterTabs
          label={t('ledger.tabsLabel')}
          value={category}
          onChange={(next) => { setCategory(next); setPage(1) }}
          options={CATEGORIES.map((value) => ({ value, label: t(`ledger.category.${value}`), count: all.filter((row) => inCategory(row, value)).length }))}
        />
        <OutlinedInput
          placeholder={t('ledger.search')}
          inputProps={{ 'aria-label': t('ledger.search') }}
          value={query}
          onChange={(e) => { setQuery(e.target.value.trim()); setPage(1) }}
          startAdornment={<InputAdornment position="start"><SearchIcon fontSize="small" /></InputAdornment>}
          sx={{ height: 42, flex: '0 1 280px', minWidth: 0, bgcolor: tokens.bgCard, fontSize: 14, ...monoSx }}
        />
      </Row>
      <DataTable
        columns={columns}
        rows={matched.slice(start, start + PAGE_SIZE)}
        loading={ledgers.loading}
        error={ledgers.error}
        emptyText={t('ledger.empty')}
        minWidth={720}
      />
      {matched.length > 0 && (
        <Row>
          <Typography sx={{ fontSize: 13, color: tokens.textSecondary }}>
            {t('ledger.summary', { from: start + 1, to: Math.min(start + PAGE_SIZE, matched.length), total: matched.length, size: PAGE_SIZE })}
          </Typography>
          <Pagination
            aria-label={t('ledger.pagination')}
            shape="rounded"
            variant="outlined"
            count={pageCount}
            page={current}
            onChange={(_event, next) => setPage(next)}
            renderItem={(item) => (
              <PaginationItem
                {...item}
                slots={{ previous: () => t('common.prevPage'), next: () => t('common.nextPage') }}
                sx={{ minWidth: 40, height: 40, bgcolor: tokens.bgCard, '&.Mui-selected': { bgcolor: tokens.textPrimary, color: tokens.bgCard }, '&.Mui-selected:hover': { bgcolor: tokens.textPrimary } }}
              />
            )}
          />
        </Row>
      )}
    </PageStack>
  )
}

export default LedgerScreen
