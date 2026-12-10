import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { Button } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { formatDateTime, formatTwd, formatUsdt } from 'src/utils/format'
import { OrderDetail } from './OrderDetail'
import { toOrderView } from './toOrderView'

const PAGE_SIZE = 20
const ALL_TAB = 'all'
const TABS = [ALL_TAB, 'matched', 'paid', 'overdue', 'completed', 'cancelled', 'timeout']

const OrderListScreen = () => {
  const { t } = useTranslation()
  // 分頁放在網址，總覽的異常區可直接連到放行逾時
  const [searchParams, setSearchParams] = useSearchParams()
  const requestedTab = searchParams.get('tab')
  const tab = TABS.includes(requestedTab) ? requestedTab : ALL_TAB
  const [page, setPage] = useState(1)
  const [selected, setSelected] = useState(null)

  const fetchOrders = useCallback(async () => {
    const res = await ordersApi.list({
      ...(tab !== ALL_TAB && { tab }),
      limit: PAGE_SIZE,
      offset: (page - 1) * PAGE_SIZE,
    })
    return { list: (res.list || []).map(toOrderView), total: res.total }
  }, [tab, page])

  const { data, loading, error, reload } = useRequest(fetchOrders)
  const total = data?.total ?? 0

  useBackendWebSocket(useCallback((msg) => {
    if (msg.type === 'order.status.changed') reload()
  }, [reload]))

  const changeTab = (next) => {
    setSearchParams(next === ALL_TAB ? {} : { tab: next })
    setPage(1)
  }

  const columns = [
    { key: 'orderNo', label: t('order.column.orderNo'), mono: true },
    { key: 'merchant', label: t('order.column.merchant') },
    { key: 'buyer', label: t('order.column.buyer'), mono: true },
    { key: 'fiatAmount', label: t('order.column.fiatAmount'), align: 'right', mono: true, render: (o) => formatTwd(o.fiatAmount) },
    { key: 'paidAmount', label: t('order.column.paidAmount'), align: 'right', mono: true, render: (o) => formatTwd(o.paidAmount) },
    { key: 'cryptoAmount', label: t('order.column.cryptoAmount'), align: 'right', mono: true, render: (o) => formatUsdt(o.cryptoAmount) },
    { key: 'releasedAmount', label: t('order.column.releasedAmount'), align: 'right', mono: true, render: (o) => formatUsdt(o.releasedAmount) },
    {
      key: 'status',
      label: t('order.column.status'),
      render: (o) => <StatusChip tone={ORDER_STATUS_TONE[o.displayStatus]} label={t(`order.status.${o.displayStatus}`, o.displayStatus)} />,
    },
    { key: 'createdAt', label: t('order.column.createdAt'), mono: true, render: (o) => formatDateTime(o.createdAt) },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (o) => <Button variant="outlined" color="inherit" size="small" onClick={() => setSelected(o)}>{t('common.view')}</Button>,
    },
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('order.column.status')}
        value={tab}
        onChange={changeTab}
        options={TABS.map((value) => ({ value, label: value === ALL_TAB ? t('common.all') : t(`order.status.${value}`) }))}
      />
      <DataTable columns={columns} rows={data?.list} loading={loading} error={error} />
      <Pager
        page={page}
        hasNext={page * PAGE_SIZE < total}
        onChange={setPage}
        summary={t('order.summary', { total, page })}
      />
      {selected && <OrderDetail row={selected} onClose={() => setSelected(null)} onChanged={reload} />}
    </PageStack>
  )
}

export default OrderListScreen
