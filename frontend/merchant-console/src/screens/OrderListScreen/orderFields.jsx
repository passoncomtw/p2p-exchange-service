import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS } from 'src/constants/status'
import { tokens } from 'src/theme/tokens'
import { EMPTY, formatFiat, parseAmount } from 'src/utils/money'
import { orderStatus } from 'src/utils/records'

export const canRelease = (order) => order.status === 'paid'

export const formatTwdAmount = (text) => (parseAmount(text) === null ? EMPTY : `NT$ ${formatFiat(text)}`)

// 已完成為實際到帳數量，待放行為預計放行數量；其他狀態後端皆回 null
export const releaseQuantity = (order) => order.releasedAmount ?? order.releasableAmount

export const isShortRelease = (order) => {
  const releasable = parseAmount(order.releasableAmount)
  return releasable !== null && releasable < parseAmount(order.cryptoAmount)
}

// method 只有詳情端點提供；manual 訂單沒有綠界付款方式
export const paymentMethodLabel = (order, t) => {
  if (order.paymentChannel === 'manual') return t('order.method.manual')
  return order.paymentMethod ? t(`order.method.${order.paymentMethod}`) : EMPTY
}

export const Status = ({ order }) => {
  const { t } = useTranslation()
  const status = orderStatus(order)
  const chip = <StatusChip tone={ORDER_STATUS[status]?.tone} label={t(`order.status.${status}`, { defaultValue: status })} />
  if (order.status !== 'paid' || !order.remindedAt) return chip
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'flex-start', gap: '4px' }}>
      {chip}
      <Box component="span" sx={{ fontSize: 12, color: tokens.warning }}>{t('order.reminded')}</Box>
    </Box>
  )
}
