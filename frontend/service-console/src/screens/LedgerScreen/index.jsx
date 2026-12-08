import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { ledgerApi, LEDGER_CATEGORIES } from 'src/apis/mock/ledger'
import { useRequest } from 'src/hooks/useRequest'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { MockNotice } from 'src/components/MockNotice'
import { ViewOnlyNotice } from 'src/components/ViewOnlyNotice'
import { PageStack } from 'src/components/PageStack'
import { Pager } from 'src/components/Pager'
import { formatSignedUsdt } from 'src/utils/format'

const PAGE_SIZE = 20

const LedgerScreen = () => {
  const { t } = useTranslation()
  const [query, setQuery] = useState({ category: 'all', page: 1 })

  const fetchLedger = useCallback(
    () => ledgerApi.list({ category: query.category, limit: PAGE_SIZE, offset: (query.page - 1) * PAGE_SIZE }),
    [query],
  )
  const { data, loading } = useRequest(fetchLedger)
  const total = data?.total ?? 0

  const columns = [
    { key: 'time', label: t('ledger.column.time'), mono: true },
    { key: 'wallet', label: t('ledger.column.wallet') },
    { key: 'type', label: t('ledger.column.type'), render: (g) => t(`ledger.type.${g.type}`) },
    { key: 'available', label: t('ledger.column.available'), align: 'right', mono: true, render: (g) => formatSignedUsdt(g.available) },
    { key: 'locked', label: t('ledger.column.locked'), align: 'right', mono: true, render: (g) => formatSignedUsdt(g.locked) },
    { key: 'ref', label: t('ledger.column.ref'), mono: true },
  ]

  return (
    <PageStack>
      <MockNotice />
      <ViewOnlyNotice module="ledger" />
      <CurrencySelect />
      <FilterTabs
        label={t('ledger.column.type')}
        value={query.category}
        onChange={(category) => setQuery({ category, page: 1 })}
        options={LEDGER_CATEGORIES.map((value) => ({ value, label: t(`ledger.category.${value}`), count: data?.counts[value] }))}
      />
      <DataTable columns={columns} rows={data?.list} loading={loading} />
      <Pager
        page={query.page}
        hasNext={query.page * PAGE_SIZE < total}
        onChange={(page) => setQuery({ ...query, page })}
        summary={t('ledger.summary', {
          from: total ? (query.page - 1) * PAGE_SIZE + 1 : 0,
          to: Math.min(query.page * PAGE_SIZE, total),
          total,
          size: PAGE_SIZE,
        })}
      />
    </PageStack>
  )
}

export default LedgerScreen
