import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { DetailDrawer } from 'src/components/DetailDrawer'
import { InfoGrid } from 'src/components/InfoGrid'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { formatDateTime, formatTwd, formatUsdt, EMPTY } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'

// order: { orderNo, status, merchant, buyer, fiatAmount, paidAmount, cryptoAmount, releasedAmount, listing, cancelReason, timeline: [{ at, event }] }
export const OrderDrawer = ({ order, onClose, children }) => {
  const { t } = useTranslation()
  if (!order) return null

  const items = [
    { label: t('order.column.merchant'), value: order.merchant },
    { label: t('order.column.buyer'), value: order.buyer },
    { label: t('order.detail.fiatAmount'), value: `NT$ ${formatTwd(order.fiatAmount)}` },
    { label: t('order.detail.paidAmount'), value: order.paidAmount == null ? EMPTY : `NT$ ${formatTwd(order.paidAmount)}` },
    { label: t('order.detail.quantity'), value: `${formatUsdt(order.cryptoAmount)} USDT` },
    { label: t('order.detail.releasedQuantity'), value: order.releasedAmount == null ? EMPTY : `${formatUsdt(order.releasedAmount)} USDT` },
    { label: t('order.detail.listing'), value: order.listing },
  ]
  if (order.cancelReason) items.push({ label: t('order.detail.cancelReason'), value: order.cancelReason })

  return (
    <DetailDrawer
      open
      onClose={onClose}
      title={order.orderNo}
      status={<StatusChip tone={ORDER_STATUS_TONE[order.status]} label={t(`order.status.${order.status}`, order.status)} />}
    >
      <InfoGrid items={items} />
      <Box component="section">
        <Typography component="h3" sx={{ fontSize: 15, fontWeight: 600, mb: '10px' }}>{t('order.detail.timeline')}</Typography>
        {order.timeline.map(({ at, event }) => (
          <Box key={`${event}-${at}`} sx={{ display: 'flex', gap: '12px', pb: '14px' }}>
            <Typography sx={{ flex: '0 0 150px', fontSize: 12, color: tokens.textMuted }}>{formatDateTime(at)}</Typography>
            <Typography sx={{ fontSize: 14 }}>{t(`order.event.${event}`)}</Typography>
          </Box>
        ))}
      </Box>
      {children}
    </DetailDrawer>
  )
}
