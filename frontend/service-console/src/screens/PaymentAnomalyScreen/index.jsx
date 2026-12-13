import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Button } from '@mui/material'
import { paymentAnomaliesApi } from 'src/apis/paymentAnomalies'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { MutedText, SecondaryText, SmallText, StrongText } from 'src/components/CellText'
import { usePermission } from 'src/hooks/usePermission'
import { EMPTY, formatDateTime, formatTwd } from 'src/utils/format'
import { canResolveAnomaly } from './resolve'
import { ResolveAnomalyDialog } from './ResolveAnomalyDialog'

const PAGE_SIZE = 20
const ALL = ''
const STATUSES = ['pending', 'resolved', ALL]
const TYPES = [ALL, 'late_payment', 'amount_mismatch', 'wrong_payment_type', 'callback_missing']
const STATUS_TONE = { pending: 'warning', resolved: 'success' }

const PaymentAnomalyScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const levels = { ordersLevel: usePermission('orders'), walletLevel: usePermission('wallet') }
  const [status, setStatus] = useState('pending')
  const [type, setType] = useState(ALL)
  const [page, setPage] = useState(1)
  const [resolving, setResolving] = useState(null)
  const [busy, setBusy] = useState(false)

  const fetchAnomalies = useCallback(
    () => paymentAnomaliesApi.list({ status, type, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [status, type, page],
  )
  const { data, loading, error, reload } = useRequest(fetchAnomalies)
  const total = data?.total ?? 0

  const changeFilter = (setFilter) => (next) => {
    setFilter(next)
    setPage(1)
  }

  // 並發處理只有一筆生效，其餘回 409：顯示後端訊息，不論成敗都重新載入
  const resolve = async (note) => {
    setBusy(true)
    try {
      await paymentAnomaliesApi.resolve(resolving.id, note)
      dispatch(pushNotification({ type: 'success', message: t('anomaly.resolved', { tradeNo: resolving.merchantTradeNo }) }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) dispatch(pushNotification({ type: 'error', message: apiErrorMessage(requestError, t('common.loadFailed')) }))
    } finally {
      setBusy(false)
      setResolving(null)
      reload()
    }
  }

  const columns = [
    { key: 'createdAt', label: t('anomaly.column.createdAt'), mono: true, render: (a) => <MutedText>{formatDateTime(a.createdAt)}</MutedText> },
    { key: 'type', label: t('anomaly.column.type'), render: (a) => t(`anomaly.type.${a.type}`, { defaultValue: a.type }) },
    {
      key: 'source',
      label: t('anomaly.column.source'),
      render: (a) => <SecondaryText>{a.orderId != null ? t('anomaly.source.order', { id: a.orderId }) : t('anomaly.source.deposit')}</SecondaryText>,
    },
    { key: 'merchantTradeNo', label: t('anomaly.column.merchantTradeNo'), mono: true, render: (a) => <SmallText>{a.merchantTradeNo}</SmallText> },
    { key: 'gatewayTradeNo', label: t('anomaly.column.gatewayTradeNo'), mono: true, render: (a) => <SmallText>{a.gatewayTradeNo || EMPTY}</SmallText> },
    { key: 'amount', label: t('anomaly.column.amount'), align: 'right', mono: true, render: (a) => <StrongText>{formatTwd(a.amount)}</StrongText> },
    {
      key: 'status',
      label: t('anomaly.column.status'),
      render: (a) => <StatusChip tone={STATUS_TONE[a.status]} label={t(`anomaly.status.${a.status}`, { defaultValue: a.status })} />,
    },
    {
      key: 'resolution',
      label: t('anomaly.column.resolution'),
      render: (a) => (a.status === 'resolved'
        ? <SecondaryText>{t('anomaly.resolution', { name: a.resolvedByName ?? EMPTY, time: formatDateTime(a.resolvedAt), note: a.resolveNote ?? '' })}</SecondaryText>
        : EMPTY),
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (a) => canResolveAnomaly(a, levels) && (
        <Button variant="outlined" color="inherit" size="small" disabled={busy} onClick={() => setResolving(a)}>{t('anomaly.resolve')}</Button>
      ),
    },
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('anomaly.statusTabsLabel')}
        value={status}
        onChange={changeFilter(setStatus)}
        options={STATUSES.map((value) => ({ value, label: value === ALL ? t('common.all') : t(`anomaly.status.${value}`) }))}
      />
      <FilterTabs
        label={t('anomaly.typeTabsLabel')}
        value={type}
        onChange={changeFilter(setType)}
        options={TYPES.map((value) => ({ value, label: value === ALL ? t('anomaly.allTypes') : t(`anomaly.type.${value}`) }))}
      />
      <DataTable columns={columns} rows={data?.list} loading={loading && !data} error={error} emptyText={t('anomaly.empty')} minWidth={1240} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} />
      {resolving && <ResolveAnomalyDialog anomaly={resolving} busy={busy} onCancel={() => setResolving(null)} onSubmit={resolve} />}
    </PageStack>
  )
}

export default PaymentAnomalyScreen
