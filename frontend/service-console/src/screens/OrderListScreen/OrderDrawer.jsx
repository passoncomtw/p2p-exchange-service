import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { Drawer, InfoPanel } from 'src/components/Drawer'
import { StatusChip } from 'src/components/StatusChip'
import { MonoText, StrongText } from 'src/components/CellText'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { formatPrice, formatTime, formatTwd, formatUsdt, EMPTY } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'
import { timelineOf } from './timeline'

const formatTwdAmount = (value) => (value == null ? EMPTY : `NT$ ${formatTwd(value)}`)

const Timeline = ({ title, entries }) => (
  <Box component="section" aria-label={title}>
    <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500, mb: '10px' }}>{title}</Typography>
    {entries.length === 0 && <Typography sx={{ fontSize: 14, color: tokens.textMuted }}>{EMPTY}</Typography>}
    {entries.map(({ at, text }) => (
      <Box key={`${at}-${text}`} sx={{ display: 'flex', gap: '12px', pb: '14px' }}>
        <Typography sx={{ flex: '0 0 76px', fontSize: 12, fontFamily: fontFamily.mono, color: tokens.textMuted, pt: '2px' }}>{formatTime(at)}</Typography>
        <Typography sx={{ fontSize: 14, lineHeight: 1.5 }}>{text}</Typography>
      </Box>
    ))}
  </Box>
)

// order: toOrderView 的結果；logs、reminders 只有詳情端點提供，未載入前不顯示處理紀錄
export const OrderDrawer = ({ order, onClose, children }) => {
  const { t } = useTranslation()

  const items = [
    { label: t('order.column.merchant'), value: order.merchant },
    { label: t('order.column.user'), value: <MonoText>{order.user}</MonoText> },
    { label: t('order.column.side'), value: t('listing.sideListing', { side: t(`listing.side.${order.side}`) }) },
    { label: t('order.detail.listing'), value: <MonoText>{order.listing}</MonoText> },
    { label: t('order.detail.price'), value: <MonoText>{order.price == null ? EMPTY : `NT$ ${formatPrice(order.price)}`}</MonoText> },
    { label: t('order.detail.fiatAmount'), value: <MonoText>{formatTwdAmount(order.fiatAmount)}</MonoText> },
    {
      label: t('order.detail.quantity'),
      value: <MonoText><StrongText>{order.cryptoAmount == null ? EMPTY : `${formatUsdt(order.cryptoAmount)} USDT`}</StrongText></MonoText>,
    },
    { label: t('order.column.flow'), value: t(`order.flow.${order.flow}`) },
  ]

  return (
    <Drawer
      open
      onClose={onClose}
      title={order.orderNo}
      titleSx={{ fontFamily: fontFamily.mono }}
      status={<StatusChip tone={ORDER_STATUS_TONE[order.displayStatus]} label={t(`order.status.${order.displayStatus}`, order.displayStatus)} />}
    >
      <InfoPanel items={items} />
      {order.logs && <Timeline title={t('order.detail.timeline')} entries={timelineOf(order, t)} />}
      {children}
    </Drawer>
  )
}
