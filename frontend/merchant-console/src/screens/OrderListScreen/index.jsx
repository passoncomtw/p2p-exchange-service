import { useState } from 'react'
import { useOutletContext } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Button, Checkbox, FormControlLabel, Typography } from '@mui/material'
import { DataTable } from 'src/components/DataTable'
import { DetailDrawer } from 'src/components/DetailDrawer'
import { InfoGrid } from 'src/components/InfoGrid'
import { PageStack } from 'src/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { tokens } from 'src/theme/tokens'
import { ordersApi } from 'src/apis/orders'
import { ORDER_STATUS } from 'src/constants/status'
import { useSubmit } from 'src/hooks/useSubmit'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { FilterTabs } from 'src/components/FilterTabs'
import { Modal, ModalActions } from 'src/components/Modal'
import { SummaryList } from 'src/components/SummaryList'
import { EMPTY, formatFiat, formatUsdt } from 'src/utils/money'
import { formatTime, maskUid, orderStatus } from 'src/utils/records'
import { monoSx, mutedSx } from 'src/theme/sx'

const TABS = ['paid', 'pending', 'done', 'all']

const inTab = (order, tab) => tab === 'all' || ORDER_STATUS[orderStatus(order)]?.tab === tab

const canRelease = (order) => order.status === 'paid'

const Status = ({ order }) => {
  const { t } = useTranslation()
  const status = orderStatus(order)
  return <StatusChip tone={ORDER_STATUS[status]?.tone} label={t(`order.status.${status}`, { defaultValue: status })} />
}

const cancelText = (order, t) => {
  if (order.status === 'timeout') return t('order.timeline.timeout')
  return order.cancelReason
    ? t('order.timeline.cancelledWithReason', { reason: order.cancelReason })
    : t('order.timeline.cancelled')
}

const timelineOf = (order, t) => [
  [order.createdAt, t('order.timeline.created', { amount: formatUsdt(order.cryptoAmount) })],
  [order.paidAt, t('order.timeline.paid')],
  [order.completedAt, t('order.timeline.completed')],
  [order.cancelledAt, cancelText(order, t)],
].filter(([at]) => at)

const OrderDetail = ({ order, onRelease, onClose }) => {
  const { t } = useTranslation()

  return (
  <DetailDrawer open onClose={onClose} title={order.orderNo} status={<Status order={order} />}>
    <InfoGrid
      items={[
        { label: t('order.field.payment'), value: EMPTY },
        { label: t('order.field.buyer'), value: maskUid(order.buyerId) },
        { label: t('order.field.fiat'), value: formatFiat(order.fiatAmount) },
        { label: t('order.field.paid'), value: EMPTY },
        { label: t('order.field.crypto'), value: formatUsdt(order.cryptoAmount) },
        { label: t('order.field.listing'), value: `#${order.listingId}` },
        { label: t('order.field.createdAt'), value: formatTime(order.createdAt) },
      ]}
    />
    <Box component="section" aria-label={t('order.timelineTitle')} sx={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
      <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500 }}>{t('order.timelineTitle')}</Typography>
      {timelineOf(order, t).map(([at, text]) => (
        <Box key={text} sx={{ display: 'flex', gap: '10px', fontSize: 14, lineHeight: 1.5 }}>
          <Box aria-hidden sx={{ width: 8, height: 8, mt: '7px', borderRadius: '50%', bgcolor: tokens.textDisabled, flexShrink: 0 }} />
          <span>{formatTime(at)} {text}</span>
        </Box>
      ))}
    </Box>
    {canRelease(order) && (
      <Box sx={{ pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}`, display: 'flex' }}>
        <PrimaryButton sx={{ flex: 1 }} onClick={() => onRelease(order)}>{t('order.releaseAction')}</PrimaryButton>
      </Box>
    )}
    {order.status === 'matched' && (
      <Typography sx={{ ...mutedSx, pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}` }}>
        {t('order.waitingPayment')}
      </Typography>
    )}
  </DetailDrawer>
  )
}

const ReleaseDialog = ({ order, onClose, onDone }) => {
  const { t } = useTranslation()
  const [checked, setChecked] = useState(false)
  const { busy, submit } = useSubmit()
  const amount = formatUsdt(order.cryptoAmount)

  const release = async () => {
    await submit(() => ordersApi.confirm(order.id), t('order.released'))
    onDone()
  }

  return (
    <Modal title={t('order.releaseAction')} maxWidth={480} onClose={busy ? undefined : onClose}>
      <SummaryList
        items={[
          [t('order.release.fiat'), `NT$ ${formatFiat(order.fiatAmount)}`],
          [t('order.release.paid'), EMPTY],
          [t('order.field.payment'), EMPTY],
          [t('order.release.tradeNo'), EMPTY],
          [t('order.release.amount'), `${amount} USDT`],
          [t('order.column.orderNo'), order.orderNo],
        ]}
      />
      <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>
        {t('order.release.warning')}
      </Typography>
      <FormControlLabel
        control={<Checkbox checked={checked} onChange={(e) => setChecked(e.target.checked)} />}
        label={t('order.release.check', { amount })}
        slotProps={{ typography: { sx: { fontSize: 14 } } }}
      />
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={!checked || busy} onClick={release}>{t('order.release.confirm')}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}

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
    { key: 'pay', label: t('order.column.payment'), render: (o) => <>{EMPTY} <Box component="span" sx={{ ...monoSx, fontSize: 12, color: tokens.textMuted }}>{maskUid(o.buyerId)}</Box></> },
    { key: 'fiat', label: t('order.field.fiat'), align: 'right', mono: true, render: (o) => formatFiat(o.fiatAmount) },
    { key: 'paid', label: t('order.field.paid'), align: 'right', mono: true, render: () => EMPTY },
    { key: 'crypto', label: t('order.field.crypto'), align: 'right', mono: true, render: (o) => formatUsdt(o.cryptoAmount) },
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
        minWidth={860}
      />
      {detail && <OrderDetail order={detail} onRelease={setReleasing} onClose={() => setDetail(null)} />}
      {releasing && <ReleaseDialog order={releasing} onClose={() => setReleasing(null)} onDone={closeAll} />}
    </PageStack>
  )
}

export default OrderListScreen
