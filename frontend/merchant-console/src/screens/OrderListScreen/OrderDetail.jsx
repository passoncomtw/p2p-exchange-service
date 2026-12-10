import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { PrimaryButton } from 'src/components/Buttons'
import { TypeChip } from 'src/components/Chips'
import { Drawer } from 'src/components/Drawer'
import { useRefreshOnChange } from 'src/hooks/useRefreshOnChange'
import { useRequest } from 'console-web/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'
import { formatFiat, formatUsdt } from 'src/utils/money'
import { formatListingId, formatTime, maskUid } from 'src/utils/records'
import { canRelease, flowKey, Status } from './orderFields'

// 處理紀錄依訂單目前狀態產生
const timelineOf = (order, t) => {
  const amount = formatUsdt(order.cryptoAmount)
  const closed = order.status === 'timeout' ? 'cancelled' : order.status
  return [
    `${formatTime(order.createdAt)} ${t(`order.timeline.created.${order.listingType}`, { amount })}`,
    order.releaseOverdue && t('order.timeline.overdue'),
    (closed === 'completed' || closed === 'cancelled') && t(`order.timeline.${closed}.${order.listingType}`),
  ].filter(Boolean)
}

const Cell = ({ label, value, mono, bold, chip }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: chip ? '4px' : '2px', alignItems: chip ? 'flex-start' : 'stretch', minWidth: 0 }}>
    <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Box>
    <Box component="span" sx={{ fontWeight: bold ? 600 : 400, ...(mono && monoSx) }}>{value}</Box>
  </Box>
)

export const OrderDetail = ({ order: row, version, onRelease, onClose }) => {
  const { t } = useTranslation()
  const { data, error, refresh } = useRequest(useCallback((config) => ordersApi.get(row.id, config), [row.id]))
  useRefreshOnChange(version, refresh)
  const order = data ?? row

  return (
    <Drawer
      label={order.orderNo}
      headingAlign="flex-start"
      onClose={onClose}
      heading={(
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
          <Box component="h2" sx={{ m: 0, fontSize: 18, fontWeight: 600, ...monoSx }}>{order.orderNo}</Box>
          <Status order={order} />
        </Box>
      )}
    >
      {error && <Alert severity="error">{t('common.loadFailed')}</Alert>}
      <Box sx={{ p: '14px 16px', bgcolor: tokens.bgPage, borderRadius: '12px', display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '12px', fontSize: 14 }}>
        <Cell label={t('order.field.listingType')} value={<TypeChip type={order.listingType} />} chip />
        <Cell label={t('order.field.buyer')} value={maskUid(order.buyerId)} mono />
        <Cell label={t('order.field.fiat')} value={formatFiat(order.fiatAmount)} mono />
        <Cell label={t('order.field.price')} value={formatFiat(order.price, 2)} mono />
        <Cell label={t('order.field.crypto')} value={formatUsdt(order.cryptoAmount)} mono bold />
        <Cell label={t('order.field.listing')} value={formatListingId(order.listingId)} mono />
        <Cell label={t('order.field.createdAt')} value={formatTime(order.createdAt)} mono />
        <Cell label={t('order.field.flow')} value={t(flowKey(order))} />
      </Box>
      <Box component="section" aria-label={t('order.timelineTitle')} sx={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
        <Box component="h3" sx={{ m: 0, fontSize: 15, fontWeight: 500 }}>{t('order.timelineTitle')}</Box>
        {timelineOf(order, t).map((line) => (
          <Box key={line} sx={{ display: 'flex', gap: '10px', alignItems: 'flex-start', fontSize: 14, lineHeight: 1.5 }}>
            <Box component="span" aria-hidden sx={{ width: 8, height: 8, mt: '7px', borderRadius: '50%', bgcolor: '#8F969E', flexShrink: 0 }} />
            <span>{line}</span>
          </Box>
        ))}
      </Box>
      {canRelease(order) && (
        <Box component="section" sx={{ pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}`, display: 'flex' }}>
          <PrimaryButton sx={{ flex: '1 1 180px', minHeight: 46 }} onClick={() => onRelease(order)}>{t('order.releaseShort')}</PrimaryButton>
        </Box>
      )}
    </Drawer>
  )
}
