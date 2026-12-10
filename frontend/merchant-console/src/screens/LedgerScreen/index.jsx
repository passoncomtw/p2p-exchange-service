import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, InputAdornment, OutlinedInput, Pagination, PaginationItem, Typography } from '@mui/material'
import { Search as SearchIcon } from '@mui/icons-material'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { useRequest } from 'console-web/hooks/useRequest'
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
const REF_MAX_LENGTH = 30

const LedgerScreen = () => {
  const { t } = useTranslation()
  const [category, setCategory] = useState('all')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)

  // 類型篩選、單號搜尋與分頁都由伺服端處理
  const ledgers = useRequest(useCallback(
    async () => {
      const { list, total } = await walletApi.ledgers({
        category: category === 'all' ? '' : category,
        ref: query,
        limit: PAGE_SIZE,
        offset: (page - 1) * PAGE_SIZE,
      })
      return { rows: list.map(toLedgerRow), total }
    },
    [category, query, page],
  ))

  const rows = ledgers.data?.rows ?? []
  const total = ledgers.data?.total ?? 0
  const pageCount = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const start = (page - 1) * PAGE_SIZE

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
          options={CATEGORIES.map((value) => ({ value, label: t(`ledger.category.${value}`)}))}
        />
        <OutlinedInput
          placeholder={t('ledger.search')}
          inputProps={{ 'aria-label': t('ledger.search'), maxLength: REF_MAX_LENGTH }}
          value={query}
          onChange={(e) => { setQuery(e.target.value.trim()); setPage(1) }}
          startAdornment={<InputAdornment position="start"><SearchIcon fontSize="small" /></InputAdornment>}
          sx={{ height: 42, flex: '0 1 280px', minWidth: 0, bgcolor: tokens.bgCard, fontSize: 14, ...monoSx }}
        />
      </Row>
      <DataTable
        columns={columns}
        rows={rows}
        loading={ledgers.loading}
        error={ledgers.error}
        emptyText={t('ledger.empty')}
        minWidth={720}
      />
      {total > 0 && (
        <Row>
          <Typography sx={{ fontSize: 13, color: tokens.textSecondary }}>
            {t('ledger.summary', { from: start + 1, to: Math.min(start + rows.length, total), total, size: PAGE_SIZE })}
          </Typography>
          <Pagination
            aria-label={t('ledger.pagination')}
            shape="rounded"
            variant="outlined"
            count={pageCount}
            page={page}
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
