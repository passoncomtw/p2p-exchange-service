import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { DetailDrawer } from 'console-web/components/DetailDrawer'
import { InfoGrid } from 'console-web/components/InfoGrid'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { formatDateTime, formatTwd, formatUsdt, EMPTY } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'

const formatTwdAmount = (value) => (value == null ? EMPTY : `NT$ ${formatTwd(value)}`)
const formatUsdtAmount = (value) => (value == null ? EMPTY : `${formatUsdt(value)} USDT`)

const logText = (log, t) => {
  const operator = t(`order.operator.${log.operatorType}`, log.operatorType)
  const admin = log.adminName ? ` ${log.adminName}` : ''
  const remark = log.remark ? `（${log.remark}）` : ''
  return `${operator}${admin}：${t(`order.log.${log.toStatus}`, log.toStatus)}${remark}`
}

const Timeline = ({ title, entries }) => (
  <Box component="section" aria-label={title}>
    <Typography component="h3" sx={{ fontSize: 15, fontWeight: 600, mb: '10px' }}>{title}</Typography>
    {entries.length === 0 && <Typography sx={{ fontSize: 14, color: tokens.textMuted }}>{EMPTY}</Typography>}
    {entries.map(({ at, text }) => (
      <Box key={`${at}-${text}`} sx={{ display: 'flex', gap: '12px', pb: '14px' }}>
        <Typography sx={{ flex: '0 0 150px', fontSize: 12, color: tokens.textMuted }}>{formatDateTime(at)}</Typography>
        <Typography sx={{ fontSize: 14 }}>{text}</Typography>
      </Box>
    ))}
  </Box>
)

// order: toOrderView 的結果；logs、reminders 只有詳情端點提供，未載入前不顯示紀錄區塊
export const OrderDrawer = ({ order, onClose, children }) => {
  const { t } = useTranslation()
  const pendingRelease = order.status === 'paid'

  const items = [
    { label: t('order.column.merchant'), value: order.merchant },
    { label: t('order.column.buyer'), value: order.buyer },
    { label: t('order.detail.fiatAmount'), value: formatTwdAmount(order.fiatAmount) },
    { label: t('order.detail.paidAmount'), value: formatTwdAmount(order.paidAmount) },
    { label: t('order.detail.quantity'), value: formatUsdtAmount(order.cryptoAmount) },
    {
      label: t(pendingRelease ? 'order.detail.releasableQuantity' : 'order.detail.releasedQuantity'),
      value: formatUsdtAmount(pendingRelease ? order.releasableAmount : order.releasedAmount),
    },
    { label: t('order.detail.releaseDeadline'), value: formatDateTime(order.releaseDeadline) },
    { label: t('order.detail.remindedAt'), value: formatDateTime(order.remindedAt) },
    { label: t('order.detail.listing'), value: order.listing },
  ]
  if (order.cancelReason) items.push({ label: t('order.detail.cancelReason'), value: order.cancelReason })

  return (
    <DetailDrawer
      open
      onClose={onClose}
      title={order.orderNo}
      status={<StatusChip tone={ORDER_STATUS_TONE[order.displayStatus]} label={t(`order.status.${order.displayStatus}`, order.displayStatus)} />}
    >
      <InfoGrid items={items} />
      {order.logs && (
        <Timeline title={t('order.detail.timeline')} entries={order.logs.map((log) => ({ at: log.createdAt, text: logText(log, t) }))} />
      )}
      {order.reminders && (
        <Timeline
          title={t('order.detail.reminders')}
          entries={order.reminders.map((r) => ({ at: r.createdAt, text: t('order.detail.reminderBy', { name: r.adminName }) }))}
        />
      )}
      {children}
    </DetailDrawer>
  )
}
