import { useCallback, useState } from 'react'
import { useOutletContext } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Button, TablePagination } from '@mui/material'
import { SecondaryButton } from 'src/components/Buttons'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { useRequest } from 'console-web/hooks/useRequest'
import { ordersApi } from 'src/apis/orders'
import { useRefreshOnChange } from 'src/hooks/useRefreshOnChange'
import { monoSx } from 'src/theme/sx'
import { tokens } from 'src/theme/tokens'
import { formatFiat, formatUsdt } from 'src/utils/money'
import { formatTime, maskUid } from 'src/utils/records'
import { OrderDetail } from './OrderDetail'
import { canRelease, releaseQuantity, Status } from './orderFields'
import { ReleaseDialog } from './ReleaseDialog'

const TABS = ['paid', 'pending', 'done', 'all']
// 分頁對應的訂單狀態；放行逾時是 paid 訂單的標記，all 不過濾
const TAB_STATUS = { paid: 'paid', pending: 'matched', done: 'completed' }
const PAGE_SIZE = 20

const countOf = (statusCounts, tab) => (tab === 'all'
  ? Object.values(statusCounts).reduce((total, count) => total + count, 0)
  : statusCounts[TAB_STATUS[tab]])

const OrderListScreen = () => {
  const { t } = useTranslation()
  const { summary, orderVersion } = useOutletContext()
  const [tab, setTab] = useState('paid')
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

  const muted = (text) => <Box component="span" sx={{ color: tokens.textMuted, fontSize: 13 }}>{text}</Box>
  const columns = [
    { key: 'orderNo', label: t('order.column.orderNo'), mono: true },
    { key: 'listing', label: t('order.field.listing'), mono: true, render: (o) => muted(`#${o.listingId}`) },
    { key: 'pay', label: t('order.column.payment'), render: (o) => <>{t(`order.method.${o.paymentChannel}`)} <Box component="span" sx={{ ...monoSx, fontSize: 12, color: tokens.textMuted }}>{maskUid(o.buyerId)}</Box></> },
    { key: 'fiat', label: t('order.field.fiat'), align: 'right', mono: true, render: (o) => formatFiat(o.fiatAmount) },
    { key: 'paid', label: t('order.field.paid'), align: 'right', mono: true, render: (o) => formatFiat(o.paidAmount) },
    { key: 'crypto', label: t('order.field.crypto'), align: 'right', mono: true, render: (o) => formatUsdt(o.cryptoAmount) },
    { key: 'release', label: t('order.column.release'), align: 'right', mono: true, render: (o) => formatUsdt(releaseQuantity(o)) },
    { key: 'status', label: t('common.status'), render: (o) => <Status order={o} /> },
    { key: 'time', label: t('order.field.createdAt'), mono: true, render: (o) => muted(formatTime(o.createdAt)) },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (o) => (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          {canRelease(o) && <Button variant="contained" sx={{ minHeight: 40, fontWeight: 500 }} onClick={() => setReleasing(o)}>{t('order.releaseAction')}</Button>}
          <SecondaryButton sx={{ minHeight: 40, px: '14px', fontSize: 14 }} onClick={() => setDetail(o)}>{t('common.detail')}</SecondaryButton>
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
        minWidth={960}
      />
      {total > PAGE_SIZE && (
        <TablePagination
          component="div"
          count={total}
          page={Math.min(page, lastPage)}
          rowsPerPage={PAGE_SIZE}
          rowsPerPageOptions={[PAGE_SIZE]}
          onPageChange={(_, value) => setPage(value)}
          labelDisplayedRows={({ from, to, count }) => t('order.pageRange', { from, to, count })}
          getItemAriaLabel={(type) => t(`order.page.${type}`)}
        />
      )}
      {detail && <OrderDetail order={detail} version={orderVersion} onRelease={setReleasing} onClose={() => setDetail(null)} />}
      {releasing && <ReleaseDialog order={releasing} onClose={() => setReleasing(null)} onDone={closeAll} />}
    </PageStack>
  )
}

export default OrderListScreen
