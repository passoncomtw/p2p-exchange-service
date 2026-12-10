import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch, useSelector } from 'react-redux'
import { Box, Button, MenuItem, TextField, Typography } from '@mui/material'
import { paymentAnomaliesApi } from 'src/apis/paymentAnomalies'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { useReloadOnBackendEvent } from 'src/hooks/useReloadOnBackendEvent'
import { BACKEND_EVENT } from 'src/constants/events'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { selectRole } from 'src/hooks/usePermission'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { EMPTY, formatDateTime, formatTwd } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { ResolveAnomalyDialog } from './ResolveAnomalyDialog'
import { ANOMALY_TYPES, canResolveAnomaly, listParams, PAGE_SIZE, STATUS_TABS } from './resolve'

const STATUS_TONE = { pending: 'warning', resolved: 'success' }

const PaymentAnomalyScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const role = useSelector(selectRole)
  const [status, setStatus] = useState('pending')
  const [type, setType] = useState('')
  const [page, setPage] = useState(1)
  const [resolving, setResolving] = useState(null)
  const [busy, setBusy] = useState(false)

  const fetchAnomalies = useCallback(
    () => paymentAnomaliesApi.list(listParams({ status, type, page })),
    [status, type, page],
  )
  const { data, loading, error, reload } = useRequest(fetchAnomalies)
  const total = data?.total ?? 0
  useReloadOnBackendEvent(BACKEND_EVENT.paymentAnomalyChanged, reload)

  const changeStatus = (next) => {
    setStatus(next)
    setPage(1)
  }

  const changeType = (next) => {
    setType(next)
    setPage(1)
  }

  // 失敗多半代表他人已先處理（409）：顯示後端訊息，不論成敗都重新載入最新狀態
  const resolve = async (note) => {
    if (busy) return
    setBusy(true)
    try {
      await paymentAnomaliesApi.resolve(resolving.id, note)
      dispatch(pushNotification({ type: 'success', message: t('anomaly.resolved', { merchantTradeNo: resolving.merchantTradeNo }) }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) {
        dispatch(pushNotification({ type: 'error', message: apiErrorMessage(requestError, t('common.loadFailed')) }))
      }
    } finally {
      setBusy(false)
      setResolving(null)
      reload()
    }
  }

  const columns = [
    { key: 'createdAt', label: t('anomaly.column.createdAt'), mono: true, render: (a) => formatDateTime(a.createdAt) },
    {
      key: 'type',
      label: t('anomaly.column.type'),
      render: (a) => <StatusChip tone="danger" label={t(`anomaly.type.${a.type}`, { defaultValue: a.type })} />,
    },
    {
      key: 'source',
      label: t('anomaly.column.source'),
      render: (a) => (a.orderId ? t('anomaly.source.order', { id: a.orderId }) : t('anomaly.source.fiatDeposit')),
    },
    { key: 'merchantTradeNo', label: t('anomaly.column.merchantTradeNo'), mono: true },
    { key: 'gatewayTradeNo', label: t('anomaly.column.gatewayTradeNo'), mono: true },
    { key: 'amount', label: t('anomaly.column.amount'), align: 'right', mono: true, render: (a) => formatTwd(a.amount) },
    {
      key: 'status',
      label: t('anomaly.column.status'),
      render: (a) => <StatusChip tone={STATUS_TONE[a.status]} label={t(`anomaly.status.${a.status}`, { defaultValue: a.status })} />,
    },
    {
      key: 'resolver',
      label: t('anomaly.column.resolver'),
      render: (a) => (a.resolvedAt ? (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <span>{`${a.resolvedByName || EMPTY}・${formatDateTime(a.resolvedAt)}`}</span>
          {a.resolveNote && <Box sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-word' }}>{a.resolveNote}</Box>}
        </Box>
      ) : EMPTY),
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (a) => canResolveAnomaly(role, a) && (
        <Button variant="outlined" size="small" disabled={busy} onClick={() => setResolving(a)}>{t('anomaly.resolve')}</Button>
      ),
    },
  ]

  return (
    <PageStack>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '12px', alignItems: 'center', justifyContent: 'space-between' }}>
        <FilterTabs
          label={t('anomaly.statusTabsLabel')}
          value={status}
          onChange={changeStatus}
          options={STATUS_TABS.map((value) => ({ value, label: t(`anomaly.statusTab.${value}`) }))}
        />
        <TextField
          select
          size="small"
          label={t('anomaly.column.type')}
          value={type}
          onChange={(e) => changeType(e.target.value)}
          sx={{ width: 220 }}
        >
          <MenuItem value="">{t('common.all')}</MenuItem>
          {ANOMALY_TYPES.map((value) => (
            <MenuItem key={value} value={value}>{t(`anomaly.type.${value}`)}</MenuItem>
          ))}
        </TextField>
      </Box>
      <DataTable columns={columns} rows={data?.list} loading={loading} error={error} emptyText={t('anomaly.empty')} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} summary={t('anomaly.summary', { total, page })} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('anomaly.hint')}</Typography>
      {resolving && (
        <ResolveAnomalyDialog anomaly={resolving} busy={busy} onCancel={() => setResolving(null)} onSubmit={resolve} />
      )}
    </PageStack>
  )
}

export default PaymentAnomalyScreen
