import { useTranslation } from 'react-i18next'
import { StatusChip } from 'src/components/Chips'
import { ORDER_STATUS } from 'src/constants/status'
import { EMPTY, formatFiat, formatUsdt, parseAmount } from 'src/utils/money'
import { orderStatus } from 'src/utils/records'

export const canRelease = (order) => order.status === 'paid'

export const formatTwdAmount = (text) => (parseAmount(text) === null ? EMPTY : `NT$ ${formatFiat(text)}`)

export const withUnit = (text) => (formatUsdt(text) === EMPTY ? EMPTY : `${formatUsdt(text)} USDT`)

// 已取消與逾時取消的額度退回原處，其餘為放行後的流向
export const flowKey = (order) => {
  const returned = order.status === 'cancelled' || order.status === 'timeout'
  return `order.flow.${order.listingType}.${returned ? 'returned' : 'release'}`
}

export const Status = ({ order }) => {
  const { t } = useTranslation()
  const status = orderStatus(order)
  return <StatusChip tone={ORDER_STATUS[status]?.tone} label={t(`order.status.${status}`, { defaultValue: status })} />
}
