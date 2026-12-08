import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Button } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { useRequest } from 'src/hooks/useRequest'
import { DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { OrderDrawer } from 'src/components/OrderDrawer'
import { PageStack } from 'src/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { formatDateTime, formatTwd, formatUsdt } from 'src/utils/format'
import { toOrderView } from './toOrderView'

const PAGE_SIZE = 20
const UNSUPPORTED_TAB = 'overdue'
const TABS = ['all', 'matched', 'paid', UNSUPPORTED_TAB, 'completed', 'cancelled', 'timeout']

const UnavailableActions = ({ status, t }) => {
  const actionKey = { matched: 'forceCancel', paid: 'notifyMerchant' }[status]
  if (!actionKey) return null
  return (
    <>
      <Button variant="outlined" color="inherit" disabled>{t(`order.action.${actionKey}`)}</Button>
      <Alert severity="info">{t('common.actionUnavailable')}</Alert>
    </>
  )
}

const OrderListScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState('all')
  const [page, setPage] = useState(1)
  const [selected, setSelected] = useState(null)

  const fetchOrders = useCallback(async () => {
    if (tab === UNSUPPORTED_TAB) return []
    const res = await ordersApi.list({
      status: tab === 'all' ? '' : tab,
      limit: PAGE_SIZE,
      offset: (page - 1) * PAGE_SIZE,
    })
    return (res.list || []).map(toOrderView)
  }, [tab, page])

  const { data, loading, error, reload } = useRequest(fetchOrders)

  useBackendWebSocket(useCallback((msg) => {
    if (msg.type === 'order.status.changed') reload()
  }, [reload]))

  const changeTab = (next) => {
    setTab(next)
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
      render: (o) => <StatusChip tone={ORDER_STATUS_TONE[o.status]} label={t(`order.status.${o.status}`, o.status)} />,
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
        options={TABS.map((value) => ({ value, label: value === 'all' ? t('common.all') : t(`order.status.${value}`) }))}
      />
      <DataTable
        columns={columns}
        rows={data}
        loading={loading}
        error={error}
        emptyText={tab === UNSUPPORTED_TAB ? t('order.overdueUnavailable') : undefined}
      />
      <Pager page={page} hasNext={data?.length === PAGE_SIZE} onChange={setPage} />
      <OrderDrawer order={selected} onClose={() => setSelected(null)}>
        <UnavailableActions status={selected?.status} t={t} />
      </OrderDrawer>
    </PageStack>
  )
}

export default OrderListScreen
