import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Alert, Box, Button, Paper, Skeleton, Typography } from '@mui/material'
import { useCallback, useState } from 'react'
import { useDispatch } from 'react-redux'
import { dashboardApi } from 'src/apis/dashboard'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { fiatWithdrawalsApi } from 'src/apis/fiatWithdrawals'
import { ordersApi } from 'src/apis/orders'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { ViewOnlyNotice } from 'src/components/ViewOnlyNotice'
import { usePermission } from 'src/hooks/usePermission'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { BACKEND_EVENT } from 'src/constants/events'
import { LEVEL } from 'src/utils/permissions'
import { formatDateTime, formatTwd, formatUsdt } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'

const PENDING_PREVIEW_COUNT = 5
const OVERDUE_PREVIEW_COUNT = 5

const KpiCard = ({ label, value, note, alert, to }) => (
  <Paper
    variant="outlined"
    {...(to && { component: Link, to })}
    sx={{ p: '18px 20px', display: 'block', textDecoration: 'none', ...(to && { '&:hover': { borderColor: tokens.textMuted } }) }}
  >
    <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{label}</Typography>
    <Typography sx={{ fontSize: 28, fontWeight: 600, fontFamily: fontFamily.mono, color: alert ? tokens.danger : tokens.textPrimary }}>
      {value}
    </Typography>
    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{note}</Typography>
  </Paper>
)

const SectionTitle = ({ children }) => (
  <Typography component="h2" sx={{ fontSize: 17, fontWeight: 500 }}>{children}</Typography>
)

const DashboardScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [remindingId, setRemindingId] = useState(null)
  // 全部指標取自 GET /backend/dashboard，今日以台北時間計算
  const summary = useRequest(dashboardApi.summary)
  const ordersLevel = usePermission('orders')
  const canOpenOrders = ordersLevel !== LEVEL.none
  const canRemind = ordersLevel === LEVEL.full
  const canOpenWallet = usePermission('wallet') !== LEVEL.none
  // 待審核下發的明細需錢包檢視權限；無權限（客服）不呼叫，只顯示指標數量
  const fetchPendingWithdrawals = useCallback(
    () => (canOpenWallet
      ? cryptoWithdrawalsApi.list({ tab: 'pending_review', limit: PENDING_PREVIEW_COUNT, offset: 0 })
      : Promise.resolve({ list: [], total: 0 })),
    [canOpenWallet],
  )
  const pendingWithdrawals = useRequest(fetchPendingWithdrawals)
  // 需要介入的訂單：放行逾時（已付款且超過放行期限）；明細需訂單檢視權限，財務角色只看筆數
  const fetchOverdueOrders = useCallback(
    () => (canOpenOrders
      ? ordersApi.list({ tab: 'overdue', limit: OVERDUE_PREVIEW_COUNT, offset: 0 })
      : Promise.resolve({ list: [], total: 0 })),
    [canOpenOrders],
  )
  const overdueOrders = useRequest(fetchOverdueOrders)
  const fetchPendingFiatWithdrawals = useCallback(
    () => (canOpenWallet
      ? fiatWithdrawalsApi.list({ status: 'pending', limit: PENDING_PREVIEW_COUNT, offset: 0 })
      : Promise.resolve({ list: [], total: 0 })),
    [canOpenWallet],
  )
  const pendingFiatWithdrawals = useRequest(fetchPendingFiatWithdrawals)

  const { reload: reloadSummary } = summary
  const { reload: reloadFiatWithdrawals } = pendingFiatWithdrawals
  const { reload: reloadCryptoWithdrawals } = pendingWithdrawals
  useBackendWebSocket((msg) => {
    if (!Object.values(BACKEND_EVENT).includes(msg.type)) return
    reloadSummary()
    if (msg.type === BACKEND_EVENT.fiatWithdrawalCreated) reloadFiatWithdrawals()
    if (msg.type === BACKEND_EVENT.cryptoWithdrawalChanged) reloadCryptoWithdrawals()
  })

  const remind = async (order) => {
    setRemindingId(order.id)
    try {
      await ordersApi.remind(order.id)
      dispatch(pushNotification({ type: 'success', message: t('dashboard.reminded') }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) dispatch(pushNotification({ type: 'error', message: apiErrorMessage(requestError, t('common.loadFailed')) }))
    } finally {
      setRemindingId(null)
      overdueOrders.reload()
    }
  }

  if (summary.error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
  if (!summary.data) return <Skeleton variant="rounded" height={160} />

  const data = summary.data
  const kpis = [
    { id: 'turnover', value: formatTwd(data.todayTradeAmount) },
    { id: 'completed', value: data.todayTradeCount },
    { id: 'inProgress', value: data.activeOrderCount },
    { id: 'abnormal', value: data.pendingAnomalyCount, alert: data.pendingAnomalyCount > 0, to: canOpenOrders ? '/payment-anomalies' : undefined },
    { id: 'pendingWithdrawals', value: data.pendingWithdrawalCount },
    { id: 'pendingFiatWithdrawals', value: data.pendingFiatWithdrawalCount },
    { id: 'pendingKyc', value: data.pendingKycCount },
  ]
  const overdueCount = data.overdueReleaseCount

  const overdueColumns = [
    { key: 'orderNo', label: t('order.column.orderNo'), mono: true },
    { key: 'status', label: t('order.column.status'), render: () => <StatusChip tone={ORDER_STATUS_TONE.overdue} label={t('order.status.overdue')} /> },
    { key: 'merchant', label: t('order.column.merchant'), render: (o) => o.sellerName || `#${o.sellerId}` },
    { key: 'buyer', label: t('order.column.buyer'), render: (o) => o.buyerName || `#${o.buyerId}` },
    { key: 'fiatAmount', label: t('order.column.fiatAmount'), align: 'right', mono: true, render: (o) => formatTwd(o.fiatAmount) },
    {
      key: 'record',
      label: t('dashboard.overdueColumn.record'),
      render: (o) => (o.remindedAt ? t('dashboard.lastReminded', { time: formatDateTime(o.remindedAt) }) : t('dashboard.notReminded')),
    },
    ...(canRemind ? [{
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (o) => (
        <Button variant="outlined" color="inherit" size="small" disabled={remindingId === o.id} onClick={() => remind(o)}>
          {t('dashboard.remind')}
        </Button>
      ),
    }] : []),
  ]

  const withdrawalColumns = [
    { key: 'orderNo', label: t('wallet.column.withdrawalNo'), mono: true },
    { key: 'username', label: t('wallet.column.applicant') },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => formatUsdt(w.amount) },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => formatDateTime(w.createdAt) },
  ]

  const fiatWithdrawalColumns = [
    { key: 'id', label: t('wallet.fiat.column.no'), mono: true, render: (w) => `#${w.id}` },
    { key: 'userId', label: t('wallet.fiat.column.user'), mono: true, render: (w) => `#${w.userId}` },
    { key: 'amount', label: t('wallet.fiat.column.amount'), align: 'right', mono: true, render: (w) => formatTwd(w.amount) },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => formatDateTime(w.createdAt) },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
      <ViewOnlyNotice module="dashboard" />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(220px, 100%), 1fr))', gap: '14px' }}>
        {kpis.map(({ id, value, alert, to }) => (
          <KpiCard key={id} label={t(`dashboard.kpi.${id}.label`)} note={t(`dashboard.kpi.${id}.note`)} value={value} alert={alert} to={to} />
        ))}
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <SectionTitle>{t('dashboard.overdueOrders')}</SectionTitle>
          {canOpenOrders && overdueCount > 0 && <Button component={Link} to="/orders?tab=overdue">{t('dashboard.viewOverdue')}</Button>}
        </Box>
        {overdueCount === 0 && (
          <Paper variant="outlined" sx={{ p: '24px', textAlign: 'center', color: tokens.textMuted }}>{t('dashboard.noOverdue')}</Paper>
        )}
        {overdueCount > 0 && (
          <Typography sx={{ fontSize: 14, color: tokens.danger }}>{t('dashboard.overdueCount', { count: overdueCount })}</Typography>
        )}
        {overdueCount > 0 && canOpenOrders && (
          <DataTable
            columns={overdueColumns}
            rows={overdueOrders.data?.list}
            loading={overdueOrders.loading}
            error={overdueOrders.error}
            emptyText={t('dashboard.noOverdue')}
          />
        )}
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <SectionTitle>{t('dashboard.pendingWithdrawals')}</SectionTitle>
          {canOpenWallet && <Button component={Link} to="/wallet">{t('dashboard.goReview')}</Button>}
        </Box>
        <DataTable
          columns={withdrawalColumns}
          rows={pendingWithdrawals.data?.list}
          loading={pendingWithdrawals.loading}
          error={pendingWithdrawals.error}
          emptyText={t('wallet.withdrawalEmpty')}
        />
      </Box>

      {canOpenWallet && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <SectionTitle>{t('dashboard.pendingFiatWithdrawals')}</SectionTitle>
            <Button component={Link} to="/wallet?tab=fiatWithdraw">{t('dashboard.goReviewFiat')}</Button>
          </Box>
          <DataTable
            columns={fiatWithdrawalColumns}
            rows={pendingFiatWithdrawals.data?.list}
            loading={pendingFiatWithdrawals.loading}
            error={pendingFiatWithdrawals.error}
            emptyText={t('wallet.fiat.empty')}
          />
        </Box>
      )}
    </Box>
  )
}

export default DashboardScreen
