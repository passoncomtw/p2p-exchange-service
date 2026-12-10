import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { Button, Typography } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { LISTING_SIDE_TONE, ORDER_STATUS_TONE } from 'src/constants/status'
import { MockNotice } from 'console-web/components/MockNotice'
import { tokens } from 'src/theme/tokens'
import { formatDateTime, formatTwd, formatUsdt } from 'src/utils/format'
import { OrderDetail } from './OrderDetail'
import { toOrderView } from './toOrderView'

const PAGE_SIZE = 20
const ALL_TAB = 'all'
// 依設計稿的狀態分頁；待付款與逾時取消的訂單只在「全部」出現
const TABS = [ALL_TAB, 'paid', 'overdue', 'completed', 'cancelled']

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
    {
      key: 'side',
      label: t('order.column.side'),
      render: (o) => <StatusChip tone={LISTING_SIDE_TONE[o.side]} label={t(`listing.side.${o.side}`)} />,
    },
    { key: 'merchant', label: t('order.column.merchant') },
    { key: 'user', label: t('order.column.user'), mono: true },
    { key: 'fiatAmount', label: t('order.column.fiatAmount'), align: 'right', mono: true, render: (o) => formatTwd(o.fiatAmount) },
    { key: 'cryptoAmount', label: t('order.column.cryptoAmount'), align: 'right', mono: true, render: (o) => formatUsdt(o.cryptoAmount) },
    {
      key: 'flow',
      label: t('order.column.flow'),
      render: (o) => <Typography component="span" sx={{ fontSize: 13, color: tokens.textSecondary }}>{t(`order.flow.${o.flow}`)}</Typography>,
    },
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
        options={TABS.map((value) => ({ value, label: value === ALL_TAB ? t('common.all') : t(`order.tab.${value}`) }))}
      />
      <MockNotice>{t('order.flowNotice')}</MockNotice>
      <DataTable columns={columns} rows={data?.list} loading={loading} error={error} minWidth={1100} />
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
