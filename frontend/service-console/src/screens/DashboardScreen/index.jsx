import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Button, Paper, Skeleton, Typography } from '@mui/material'
import { dashboardApi } from 'src/apis/dashboard'
import { ordersApi } from 'src/apis/orders'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { useRequest } from 'console-web/hooks/useRequest'
import { usePermission } from 'src/hooks/usePermission'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { BACKEND_EVENT } from 'src/constants/events'
import { LEVEL } from 'src/utils/permissions'
import { fetchAll } from 'src/utils/fetchAll'
import { formatTwd, formatUsdt, taipeiDay, EMPTY } from 'src/utils/format'
import { tokens, fontFamily, radius } from 'src/theme/tokens'
import { OrderDetail } from 'src/screens/OrderListScreen/OrderDetail'
import { toOrderView } from 'src/screens/OrderListScreen/toOrderView'

// 總覽指標沒有賣幣、買幣分項，以已完成訂單依台北時間今日計算
const countTodayBySide = async () => {
  const today = taipeiDay(new Date().toISOString())
  const { list } = await fetchAll(ordersApi.list, { tab: 'completed' })
  const todays = list.filter((order) => order.completedAt && taipeiDay(order.completedAt) === today)
  const buy = todays.filter((order) => order.listingType === 'buy').length
  return { sell: todays.length - buy, buy }
}

const KpiCard = ({ label, value, note, alert }) => (
  <Paper variant="outlined" sx={{ p: '18px 20px', display: 'flex', flexDirection: 'column', gap: '6px', borderRadius: `${radius.lg}px` }}>
    <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{label}</Typography>
    <Typography sx={{ fontSize: 28, fontWeight: 600, fontFamily: fontFamily.mono, color: alert ? tokens.danger : tokens.textPrimary }}>
      {value}
    </Typography>
    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{note}</Typography>
  </Paper>
)

const EmptyCard = ({ children }) => (
  <Paper variant="outlined" sx={{ p: '24px', textAlign: 'center', fontSize: 14, color: tokens.textMuted, borderRadius: '12px' }}>{children}</Paper>
)

const OverdueOrderCard = ({ order, onOpen }) => {
  const { t } = useTranslation()
  return (
    <Paper
      variant="outlined"
      sx={{ p: '14px 18px', borderRadius: '12px', display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}
    >
      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '12px' }}>
        <StatusChip tone={ORDER_STATUS_TONE.overdue} label={t('order.status.overdue')} />
        <Typography component="span" sx={{ fontSize: 13, fontFamily: fontFamily.mono }}>{order.orderNo}</Typography>
        <Typography component="span" sx={{ fontSize: 14 }}>
          {[order.merchant, t('listing.sideListing', { side: t(`listing.side.${order.side}`) }), order.user].join(' · ')}
        </Typography>
        <Typography component="span" sx={{ fontSize: 14, fontWeight: 600, fontFamily: fontFamily.mono }}>
          {t('dashboard.orderAmount', { usdt: formatUsdt(order.cryptoAmount), twd: formatTwd(order.fiatAmount) })}
        </Typography>
      </Box>
      <Button variant="outlined" color="inherit" size="small" sx={{ minHeight: 40, px: '16px', fontSize: 14 }} onClick={() => onOpen(order)}>{t('dashboard.handle')}</Button>
    </Paper>
  )
}

const DashboardScreen = () => {
  const { t } = useTranslation()
  const [selected, setSelected] = useState(null)
  // 全部指標取自 GET /backend/dashboard，今日以台北時間計算
  const summary = useRequest(dashboardApi.summary)
  const canOpenOrders = usePermission('orders') !== LEVEL.none
  const canSeeWallet = usePermission('wallet') !== LEVEL.none
  const canSeeKyc = usePermission('kyc') !== LEVEL.none
  // 待處理異常為放行逾時（已付款且超過放行期限）的訂單；明細需訂單檢視權限，財務角色只看筆數
  const fetchOverdueOrders = useCallback(async () => {
    if (!canOpenOrders) return []
    return (await fetchAll(ordersApi.list, { tab: 'overdue' })).list.map(toOrderView)
  }, [canOpenOrders])
  const overdueOrders = useRequest(fetchOverdueOrders)
  const fetchSideCounts = useCallback(async () => (canOpenOrders ? countTodayBySide() : null), [canOpenOrders])
  const sideCounts = useRequest(fetchSideCounts)

  const { reload: reloadSummary } = summary
  const { reload: reloadOverdue } = overdueOrders
  useBackendWebSocket((msg) => {
    if (Object.values(BACKEND_EVENT).includes(msg.type)) reloadSummary()
  })

  const onOrderChanged = () => {
    reloadSummary()
    reloadOverdue()
  }

  if (summary.error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
  if (!summary.data) return <Skeleton variant="rounded" height={160} />

  const data = summary.data
  const overdueCount = data.overdueReleaseCount
  const kpis = [
    { id: 'turnover', value: formatTwd(data.todayTradeAmount) },
    {
      id: 'completed',
      value: data.todayTradeCount,
      noteParams: sideCounts.data ?? { sell: EMPTY, buy: EMPTY },
    },
    { id: 'inProgress', value: data.activeOrderCount },
    { id: 'abnormal', value: overdueCount, alert: overdueCount > 0 },
    { id: 'pendingWithdrawals', value: data.pendingWithdrawalCount, visible: canSeeWallet },
    { id: 'pendingKyc', value: data.pendingKycCount, visible: canSeeKyc },
  ].filter((kpi) => kpi.visible !== false)
  const overdueList = overdueOrders.data ?? []

  const renderOverdue = () => {
    if (overdueCount === 0) return <EmptyCard>{t('dashboard.noOverdue')}</EmptyCard>
    if (!canOpenOrders) return <Typography sx={{ fontSize: 14, color: tokens.danger }}>{t('dashboard.overdueCount', { count: overdueCount })}</Typography>
    if (overdueOrders.error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
    if (overdueOrders.loading && overdueList.length === 0) return <Skeleton variant="rounded" height={72} />
    return overdueList.map((order) => <OverdueOrderCard key={order.id} order={order} onOpen={setSelected} />)
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(220px, 100%), 1fr))', gap: '14px' }}>
        {kpis.map(({ id, value, alert, noteParams }) => (
          <KpiCard key={id} label={t(`dashboard.kpi.${id}.label`)} note={t(`dashboard.kpi.${id}.note`, noteParams)} value={value} alert={alert} />
        ))}
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <Typography component="h2" sx={{ fontSize: 17, fontWeight: 500 }}>{t('dashboard.issues')}</Typography>
        {renderOverdue()}
      </Box>
      {selected && <OrderDetail row={selected} onClose={() => setSelected(null)} onChanged={onOrderChanged} />}
    </Box>
  )
}

export default DashboardScreen
