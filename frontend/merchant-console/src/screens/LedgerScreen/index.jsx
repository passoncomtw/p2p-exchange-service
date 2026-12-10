import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { PageStack } from 'console-web/components/PageStack'
import { useRequest } from 'console-web/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { walletApi } from 'src/apis/wallet'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { DataTable } from 'src/components/DataTable'
import { inputSx } from 'src/components/Field'
import { FilterTabs } from 'src/components/FilterTabs'
import { SearchIcon } from 'src/components/Icons'
import { Pager } from 'src/components/Pager'
import { Row } from 'src/components/Row'
import { EMPTY, formatSignedUnits } from 'src/utils/money'
import { formatTime, ledgerTypeKey, toLedgerRow } from 'src/utils/records'

const PAGE_SIZE = 20
const CATEGORIES = ['all', 'deposit', 'lock', 'release', 'receive', 'withdraw']
// 後端沒有買幣掛單，沒有「放行入帳」這個分類
const UNSUPPORTED = 'receive'
const REF_MAX_LENGTH = 30

const fetchLedgers = (category, params) => (category === UNSUPPORTED
  ? Promise.resolve({ list: [], total: 0 })
  : walletApi.ledgers({ category: category === 'all' ? '' : category, ...params }))

const fetchCounts = async () => Object.fromEntries(await Promise.all(
  CATEGORIES.map(async (category) => [category, (await fetchLedgers(category, { limit: 1, offset: 0 })).total]),
))

const searchSx = {
  display: 'flex',
  alignItems: 'center',
  gap: '8px',
  height: 44,
  px: '12px',
  border: `1px solid ${tokens.borderStrong}`,
  borderRadius: '10px',
  bgcolor: tokens.bgCard,
  flex: '0 1 306px',
  minWidth: 0,
}

const mutedMono = { fontSize: 13, color: tokens.textMuted }

const LedgerScreen = () => {
  const { t } = useTranslation()
  const [category, setCategory] = useState('all')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const counts = useRequest(useCallback(fetchCounts, []))

  // 類型篩選、單號搜尋與分頁都由伺服端處理
  const ledgers = useRequest(useCallback(
    async () => {
      const { list, total } = await fetchLedgers(category, { ref: query, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE })
      return { rows: list.map(toLedgerRow), total }
    },
    [category, query, page],
  ))

  const rows = ledgers.data?.rows ?? []
  const total = ledgers.data?.total ?? 0

  const columns = [
    { key: 'time', label: t('ledger.column.time'), mono: true, sx: mutedMono, render: (g) => formatTime(g.time) },
    { key: 'type', label: t('ledger.column.type'), render: (g) => t(`ledger.type.${ledgerTypeKey(g)}`, { defaultValue: g.type }) },
    { key: 'available', label: t('ledger.column.available'), align: 'right', mono: true, render: (g) => formatSignedUnits(g.available) },
    { key: 'locked', label: t('ledger.column.locked'), align: 'right', mono: true, render: (g) => formatSignedUnits(g.locked) },
    { key: 'ref', label: t('ledger.column.ref'), mono: true, sx: mutedMono, render: (g) => g.ref || EMPTY },
  ]

  return (
    <PageStack>
      <Row>
        <CurrencySelect />
        <FilterTabs
          label={t('ledger.tabsLabel')}
          value={category}
          onChange={(next) => { setCategory(next); setPage(1) }}
          options={CATEGORIES.map((value) => ({ value, label: t(`ledger.category.${value}`), count: counts.data?.[value] ?? 0 }))}
        />
        <Box component="label" sx={searchSx}>
          <SearchIcon color={tokens.textMuted} />
          <Box
            component="input"
            aria-label={t('ledger.search')}
            placeholder={t('ledger.search')}
            maxLength={REF_MAX_LENGTH}
            value={query}
            onChange={(e) => { setQuery(e.target.value.trim()); setPage(1) }}
            sx={{ ...inputSx, height: 'auto', p: '1px 2px', border: 0, outline: 'none', borderRadius: 0, bgcolor: 'transparent', fontSize: 14, flex: 1 }}
          />
        </Box>
      </Row>
      <DataTable
        columns={columns}
        rows={rows}
        loading={ledgers.loading}
        error={ledgers.error}
        emptyText={t('ledger.empty')}
        minWidth={720}
        cellPadding="13px 16px"
        emptyOutside
      />
      {total > 0 && <Pager label={t('ledger.pagination')} page={page} pageSize={PAGE_SIZE} total={total} onChange={setPage} />}
    </PageStack>
  )
}

export default LedgerScreen
