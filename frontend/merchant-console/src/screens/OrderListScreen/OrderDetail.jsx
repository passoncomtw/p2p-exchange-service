import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Typography } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { PrimaryButton } from 'src/components/Buttons'
import { DetailDrawer } from 'console-web/components/DetailDrawer'
import { InfoGrid } from 'console-web/components/InfoGrid'
import { useRefreshOnChange } from 'src/hooks/useRefreshOnChange'
import { useRequest } from 'console-web/hooks/useRequest'
import { mutedSx } from 'src/theme/sx'
import { tokens } from 'src/theme/tokens'
import { EMPTY, formatUsdt } from 'src/utils/money'
import { formatTime, maskUid } from 'src/utils/records'
import { canRelease, formatTwdAmount, paymentMethodLabel, Status } from './orderFields'

// 後端以 "ecpay" 表示足額付款確認，不需另外顯示
const PLAIN_PAID_REMARK = 'ecpay'

const logText = (log, t) => {
  const event = t(`order.log.${log.toStatus}`, { defaultValue: log.toStatus })
  const operator = t(`order.operator.${log.operatorType}`, { defaultValue: log.operatorType })
  const remark = log.remark && log.remark !== PLAIN_PAID_REMARK ? `（${log.remark}）` : ''
  return `${operator}：${event}${remark}`
}

// 期限只在對應狀態有意義；其餘時間與取消原因有值才顯示
const lifecycleItems = (order, t) => [
  order.status === 'matched' && ['paymentDeadline', formatTime(order.paymentDeadline)],
  order.paidAt && ['paidAt', formatTime(order.paidAt)],
  order.status === 'paid' && order.releaseDeadline && ['releaseDeadline', formatTime(order.releaseDeadline)],
  order.completedAt && ['completedAt', formatTime(order.completedAt)],
  order.cancelledAt && ['cancelledAt', formatTime(order.cancelledAt)],
  order.cancelReason && ['cancelReason', order.cancelReason],
].filter(Boolean).map(([key, value]) => ({ label: t(`order.field.${key}`), value }))

// 買方自行轉帳的訂單才有收款帳戶（訂單成立時的帳戶，更換收款方式後仍為原帳戶）
const receivingAccountItems = (account, t) => (account
  ? [
      { label: t('order.field.receivingBank'), value: account.bankName },
      { label: t('order.field.receivingName'), value: account.accountName },
      { label: t('order.field.receivingNumber'), value: account.accountNumber },
    ]
  : [])

const Timeline = ({ orderId, version }) => {
  const { t } = useTranslation()
  const { data, error, refresh } = useRequest(useCallback((config) => ordersApi.logs(orderId, config), [orderId]))
  useRefreshOnChange(version, refresh)

  return (
    <Box component="section" aria-label={t('order.timelineTitle')} sx={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
      <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500 }}>{t('order.timelineTitle')}</Typography>
      {error && <Alert severity="error">{t('common.loadFailed')}</Alert>}
      {data?.list.map((log) => (
        <Box key={`${log.toStatus}-${log.createdAt}`} sx={{ display: 'flex', gap: '10px', fontSize: 14, lineHeight: 1.5 }}>
          <Box aria-hidden sx={{ width: 8, height: 8, mt: '7px', borderRadius: '50%', bgcolor: tokens.textDisabled, flexShrink: 0 }} />
          <span>{formatTime(log.createdAt)} {logText(log, t)}</span>
        </Box>
      ))}
    </Box>
  )
}

export const OrderDetail = ({ order: row, version, onRelease, onClose }) => {
  const { t } = useTranslation()
  const { data, error, refresh } = useRequest(useCallback((config) => ordersApi.get(row.id, config), [row.id]))
  useRefreshOnChange(version, refresh)
  const order = data ?? row
  const completed = order.status === 'completed'

  return (
    <DetailDrawer open onClose={onClose} title={order.orderNo} status={<Status order={order} />}>
      {error && <Alert severity="error">{t('common.loadFailed')}</Alert>}
      <InfoGrid
        items={[
          { label: t('order.field.payment'), value: paymentMethodLabel(order, t) },
          { label: t('order.field.tradeNo'), value: order.gatewayTradeNo ?? EMPTY },
          ...receivingAccountItems(order.receivingAccount, t),
          { label: t('order.field.fiat'), value: formatTwdAmount(order.fiatAmount) },
          { label: t('order.field.paid'), value: formatTwdAmount(order.paidAmount) },
          { label: t('order.field.crypto'), value: formatUsdt(order.cryptoAmount) },
          {
            label: t(completed ? 'order.field.released' : 'order.field.releasable'),
            value: formatUsdt(completed ? order.releasedAmount : order.releasableAmount),
          },
          { label: t('order.field.buyer'), value: maskUid(order.buyerId) },
          { label: t('order.field.listing'), value: `#${order.listingId}` },
          { label: t('order.field.createdAt'), value: formatTime(order.createdAt) },
          ...lifecycleItems(order, t),
        ]}
      />
      <Timeline orderId={row.id} version={version} />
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
