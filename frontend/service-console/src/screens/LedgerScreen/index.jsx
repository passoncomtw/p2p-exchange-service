import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { ledgersApi } from 'src/apis/ledgers'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { ViewOnlyNotice } from 'src/components/ViewOnlyNotice'
import { PageStack } from 'console-web/components/PageStack'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { FilterTabs } from 'src/components/FilterTabs'
import { NumberedPager } from 'src/components/NumberedPager'
import { EMPTY, formatDateTime, formatUsdt } from 'src/utils/format'
import { balanceChanges, categoryCount, LEDGER_CATEGORIES } from './categories'

const PAGE_SIZE = 20

// 帶正負號的金額（字串，避免浮點誤差）
const formatSigned = (amount) => {
  if (amount == null) return EMPTY
  return amount.startsWith('-') ? `−${formatUsdt(amount.slice(1))}` : `+${formatUsdt(amount)}`
}

const LedgerScreen = () => {
  const { t } = useTranslation()
  const [categoryId, setCategoryId] = useState('all')
  const [type, setType] = useState('')
  const [page, setPage] = useState(1)
  const category = LEDGER_CATEGORIES.find((c) => c.id === categoryId)

  const fetchLedgers = useCallback(
    () => ledgersApi.list({ type, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [type, page],
  )
  const { data, loading, error } = useRequest(fetchLedgers)
  const total = data?.total ?? 0
  // 後端的 counts 不受 type 篩選影響，各類型加總即全部筆數
  const counts = data?.counts
  const allCount = counts ? Object.values(counts).reduce((sum, n) => sum + n, 0) : total

  const selectCategory = (nextId) => {
    const next = LEDGER_CATEGORIES.find((c) => c.id === nextId)
    setCategoryId(nextId)
    setType(next.types[0] ?? '')
    setPage(1)
  }
  const selectType = (nextType) => {
    setType(nextType)
    setPage(1)
  }

  const columns = [
    { key: 'createdAt', label: t('ledger.column.time'), mono: true, render: (g) => formatDateTime(g.createdAt) },
    { key: 'ownerName', label: t('ledger.column.wallet') },
    { key: 'type', label: t('ledger.column.type'), render: (g) => t(`ledger.type.${g.type}`, { defaultValue: g.type }) },
    { key: 'available', label: t('ledger.column.available'), align: 'right', mono: true, render: (g) => formatSigned(balanceChanges(g).available) },
    { key: 'locked', label: t('ledger.column.locked'), align: 'right', mono: true, render: (g) => formatSigned(balanceChanges(g).locked) },
    {
      key: 'ref',
      label: t('ledger.column.ref'),
      mono: true,
      render: (g) => (g.ref ? `${g.ref}（${t(`ledger.refKind.${g.refKind}`)}）` : EMPTY),
    },
  ]

  return (
    <PageStack>
      <ViewOnlyNotice module="ledger" />
      <CurrencySelect />
      <FilterTabs
        label={t('ledger.categoryLabel')}
        value={categoryId}
        onChange={selectCategory}
        options={LEDGER_CATEGORIES.map((c) => ({ value: c.id, label: t(`ledger.category.${c.id}`), count: categoryCount(c, counts, allCount) }))}
      />
      {category.types.length > 1 && (
        <FilterTabs
          label={t('ledger.typeLabel')}
          value={type}
          onChange={selectType}
          options={category.types.map((value) => ({ value, label: t(`ledger.type.${value}`), count: counts?.[value] ?? 0 }))}
        />
      )}
      <DataTable columns={columns} rows={data?.list} loading={loading} error={error} emptyText={t('ledger.empty')} minWidth={820} />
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
