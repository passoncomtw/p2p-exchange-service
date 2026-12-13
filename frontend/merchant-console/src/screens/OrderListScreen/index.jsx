import { useCallback, useState } from 'react'
import { useOutletContext } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { TypeChip } from 'src/components/Chips'
import { DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { PageStack } from 'console-web/components/PageStack'
import { useRequest } from 'console-web/hooks/useRequest'
import { ordersApi } from 'src/apis/orders'
import { useRefreshOnChange } from 'src/hooks/useRefreshOnChange'
import { tokens } from 'src/theme/tokens'
import { formatFiat, formatUsdt } from 'src/utils/money'
import { formatListingId, formatTime, maskUid, PENDING_RELEASE_STATUSES, pendingReleaseCount } from 'src/utils/records'
import { OrderDetail } from './OrderDetail'
import { canRelease, flowKey, Status } from './orderFields'
import { ReleaseDialog } from './ReleaseDialog'

const TABS = ['pending', 'done', 'cancelled', 'all']
// 分頁對應的訂單狀態（逗號分隔）；放行逾時是待放行訂單的標記，all 不過濾
const TAB_STATUS = { pending: PENDING_RELEASE_STATUSES.join(','), done: 'completed', cancelled: 'cancelled' }
const PAGE_SIZE = 20

const countOf = (statusCounts, tab) => {
  if (tab === 'all') return Object.values(statusCounts).reduce((total, count) => total + count, 0)
  if (tab === 'pending') return pendingReleaseCount(statusCounts)
  return statusCounts[TAB_STATUS[tab]]
}

const mutedMono = { fontSize: 13, color: tokens.textMuted }
const actionSx = { whiteSpace: 'nowrap', minHeight: 40, borderRadius: '8px', fontSize: 14 }

const OrderListScreen = () => {
  const { t } = useTranslation()
  const { summary, orderVersion } = useOutletContext()
  const [tab, setTab] = useState('pending')
  const [page, setPage] = useState(0)
  const [detail, setDetail] = useState(null)
  const [releasing, setReleasing] = useState(null)
  const fetchPage = useCallback(
    (config) => ordersApi.list({ status: TAB_STATUS[tab], limit: PAGE_SIZE, offset: page * PAGE_SIZE }, config),
    [tab, page],
  )
  const orders = useRequest(fetchPage)
  useRefreshOnChange(orderVersion, orders.refresh)

  const statusCounts = summary.data?.statusCounts
  const total = statusCounts ? countOf(statusCounts, tab) : 0
  const lastPage = Math.max(0, Math.ceil(total / PAGE_SIZE) - 1)
  // 訂單狀態改變後本頁可能已超出範圍
  if (statusCounts && page > lastPage) setPage(lastPage)

  const selectTab = (value) => {
    setTab(value)
    setPage(0)
  }

  const closeAll = () => {
    setReleasing(null)
    setDetail(null)
    orders.reload()
    summary.reload()
  }

  const columns = [
    { key: 'orderNo', label: t('order.column.orderNo'), mono: true, sx: { fontSize: 13 } },
    { key: 'listing', label: t('order.field.listing'), mono: true, sx: mutedMono, render: (o) => formatListingId(o.listingId) },
    { key: 'type', label: t('order.column.type'), render: (o) => <TypeChip type={o.listingType} /> },
    { key: 'buyer', label: t('order.field.buyer'), mono: true, sx: mutedMono, render: (o) => maskUid(o.buyerId) },
    { key: 'flow', label: t('order.field.flow'), sx: { fontSize: 13, color: tokens.textSecondary }, render: (o) => t(flowKey(o)) },
    { key: 'fiat', label: t('order.field.fiat'), align: 'right', mono: true, render: (o) => formatFiat(o.fiatAmount) },
    { key: 'crypto', label: t('order.field.crypto'), align: 'right', mono: true, sx: { fontWeight: 600 }, render: (o) => formatUsdt(o.cryptoAmount) },
    { key: 'status', label: t('common.status'), render: (o) => <Status order={o} /> },
    { key: 'time', label: t('order.field.createdAt'), mono: true, sx: mutedMono, render: (o) => formatTime(o.createdAt) },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      compact: true,
      render: (o) => (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          {canRelease(o) && <PrimaryButton sx={{ ...actionSx, px: '16px' }} onClick={() => setReleasing(o)}>{t('order.releaseAction')}</PrimaryButton>}
          <SecondaryButton sx={{ ...actionSx, px: '14px' }} onClick={() => setDetail(o)}>{t('common.detail')}</SecondaryButton>
        </Box>
      ),
    },
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('order.tabsLabel')}
        value={tab}
        onChange={selectTab}
        options={TABS.map((value) => ({ value, label: t(`order.tab.${value}`), count: statusCounts ? countOf(statusCounts, value) : 0 }))}
      />
      <DataTable
        columns={columns}
        rows={orders.data ?? []}
        loading={orders.loading}
        error={orders.error}
        emptyText={t('order.empty')}
        minWidth={1040}
      />
      {total > PAGE_SIZE && (
        <Pager label={t('order.pagination')} page={Math.min(page, lastPage) + 1} pageSize={PAGE_SIZE} total={total} onChange={(next) => setPage(next - 1)} />
      )}
      {detail && <OrderDetail order={detail} version={orderVersion} onRelease={setReleasing} onClose={() => setDetail(null)} />}
      {releasing && <ReleaseDialog order={releasing} onClose={() => setReleasing(null)} onDone={closeAll} />}
    </PageStack>
  )
}

export default OrderListScreen
