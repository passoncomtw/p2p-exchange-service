import { useCallback, useState } from 'react'
import { Box, InputAdornment, OutlinedInput, Pagination, PaginationItem, Typography } from '@mui/material'
import { Search as SearchIcon } from '@mui/icons-material'
import { DataTable } from 'src/components/DataTable'
import { PageStack } from 'src/components/PageStack'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { merchantApi } from 'src/merchant/apis/merchant'
import { CurrencyPicker, Row, Tabs } from 'src/merchant/components/ui'
import { EMPTY, formatSignedUnits } from 'src/merchant/utils/money'
import { formatTime, toLedgerRow } from 'src/merchant/utils/records'
import { monoSx } from 'src/merchant/theme'

const PAGE_SIZE = 20
const CATEGORIES = [['all', '全部'], ['deposit', '充值'], ['lock', '鎖定／解除'], ['release', '放行轉出'], ['withdraw', '提幣']]
const PAGE_LABELS = { previous: '上一頁', next: '下一頁' }

const inCategory = (row, category) => category === 'all' || row.category === category

const LedgerScreen = () => {
  const ledgers = useRequest(useCallback(async () => (await merchantApi.ledgers()).map(toLedgerRow), []))
  const [category, setCategory] = useState('all')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)

  const all = ledgers.data ?? []
  const matched = all.filter((row) => inCategory(row, category) && row.ref.toLowerCase().includes(query.toLowerCase()))
  const pageCount = Math.max(1, Math.ceil(matched.length / PAGE_SIZE))
  const current = Math.min(page, pageCount)
  const start = (current - 1) * PAGE_SIZE

  const columns = [
    { key: 'time', label: '時間', mono: true, render: (g) => <Box component="span" sx={{ color: tokens.textMuted }}>{formatTime(g.time)}</Box> },
    { key: 'label', label: '類型' },
    { key: 'available', label: '可用變動', align: 'right', mono: true, render: (g) => formatSignedUnits(g.available) },
    { key: 'locked', label: '鎖定變動', align: 'right', mono: true, render: (g) => formatSignedUnits(g.locked) },
    { key: 'ref', label: '關聯單號', mono: true, render: (g) => g.ref || EMPTY },
  ]

  return (
    <PageStack>
      <Row>
        <CurrencyPicker />
        <Tabs
          label="流水類型"
          value={category}
          onChange={(next) => { setCategory(next); setPage(1) }}
          options={CATEGORIES.map(([value, label]) => ({ value, label, count: all.filter((row) => inCategory(row, value)).length }))}
        />
        <OutlinedInput
          placeholder="搜尋關聯單號"
          inputProps={{ 'aria-label': '搜尋關聯單號' }}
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
        emptyText="沒有符合條件的流水"
        minWidth={720}
      />
      {matched.length > 0 && (
        <Row>
          <Typography sx={{ fontSize: 13, color: tokens.textSecondary }}>
            第 {start + 1}–{Math.min(start + PAGE_SIZE, matched.length)} 筆，共 {matched.length} 筆・每頁 {PAGE_SIZE} 筆
          </Typography>
          <Pagination
            aria-label="流水分頁"
            shape="rounded"
            variant="outlined"
            count={pageCount}
            page={current}
            onChange={(_event, next) => setPage(next)}
            renderItem={(item) => (
              <PaginationItem
                {...item}
                slots={{ previous: () => PAGE_LABELS.previous, next: () => PAGE_LABELS.next }}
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
