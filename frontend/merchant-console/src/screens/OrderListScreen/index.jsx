import { useState } from 'react'
import { useOutletContext } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Button } from '@mui/material'
import { SecondaryButton } from 'src/components/Buttons'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { ORDER_STATUS } from 'src/constants/status'
import { monoSx } from 'src/theme/sx'
import { tokens } from 'src/theme/tokens'
import { formatFiat, formatUsdt } from 'src/utils/money'
import { formatTime, maskUid, orderStatus } from 'src/utils/records'
import { OrderDetail } from './OrderDetail'
import { canRelease, releaseQuantity, Status } from './orderFields'
import { ReleaseDialog } from './ReleaseDialog'

const TABS = ['paid', 'pending', 'done', 'all']

const inTab = (order, tab) => tab === 'all' || ORDER_STATUS[orderStatus(order)]?.tab === tab

const OrderListScreen = () => {
  const { t } = useTranslation()
  const { data, loading, error, reload } = useOutletContext()
  const [tab, setTab] = useState('paid')
  const [detail, setDetail] = useState(null)
  const [releasing, setReleasing] = useState(null)
  const orders = data ?? []

  const closeAll = () => {
    setReleasing(null)
    setDetail(null)
    reload()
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
        onChange={setTab}
        options={TABS.map((value) => ({ value, label: t(`order.tab.${value}`), count: orders.filter((o) => inTab(o, value)).length }))}
      />
      <DataTable
        columns={columns}
        rows={orders.filter((o) => inTab(o, tab))}
        loading={loading && !data}
        error={error}
        emptyText={t('order.empty')}
        minWidth={960}
      />
      {detail && <OrderDetail order={detail} onRelease={setReleasing} onClose={() => setDetail(null)} />}
      {releasing && <ReleaseDialog order={releasing} onClose={() => setReleasing(null)} onDone={closeAll} />}
    </PageStack>
  )
}

export default OrderListScreen
