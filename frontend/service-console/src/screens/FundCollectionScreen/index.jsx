import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Box, Button, Chip, Divider, Typography } from '@mui/material'
import { fundCollectionApi } from 'src/apis/fundCollection'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { EMPTY, formatDateTime, formatUsdt } from 'src/utils/format'

const PAGE_SIZE = 20

const statusColor = (status) => {
  if (status === 'completed') return 'success'
  if (status === 'running') return 'info'
  if (status === 'failed') return 'error'
  return 'default'
}

const logStatusColor = (status) => {
  if (status === 'completed') return 'success'
  if (status === 'collecting') return 'info'
  if (status === 'failed') return 'error'
  if (status === 'abnormal') return 'warning'
  return 'default'
}

const RequestLogs = ({ requestId }) => {
  const { t } = useTranslation()
  const { data, loading, error } = useRequest(
    useCallback(() => fundCollectionApi.get(requestId), [requestId]),
  )

  const logColumns = [
    { key: 'address', label: t('fundCollection.log.address'), mono: true },
    {
      key: 'usdtBalance',
      label: t('fundCollection.log.balance'),
      align: 'right',
      mono: true,
      render: (r) => (r.usdtBalance != null ? formatUsdt(r.usdtBalance) : EMPTY),
    },
    {
      key: 'collectionAmount',
      label: t('fundCollection.log.amount'),
      align: 'right',
      mono: true,
      render: (r) => (r.collectionAmount != null ? formatUsdt(r.collectionAmount) : EMPTY),
    },
    {
      key: 'status',
      label: t('fundCollection.log.status'),
      render: (r) => (
        <Chip
          label={t(`fundCollection.logStatus.${r.status}`, { defaultValue: r.status })}
          color={logStatusColor(r.status)}
          size="small"
        />
      ),
    },
    { key: 'retryCount', label: t('fundCollection.log.retryCount'), align: 'right' },
    { key: 'errorMessage', label: t('fundCollection.log.error'), render: (r) => r.errorMessage ?? EMPTY },
    { key: 'updatedAt', label: t('fundCollection.log.updatedAt'), mono: true, render: (r) => formatDateTime(r.updatedAt) },
  ]

  return (
    <DataTable
      columns={logColumns}
      rows={data?.logs ?? []}
      rowKey="id"
      loading={loading}
      error={error}
      emptyText={t('fundCollection.noLogs')}
    />
  )
}

const FundCollectionScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [page, setPage] = useState(1)
  const [triggering, setTriggering] = useState(false)
  const [selectedId, setSelectedId] = useState(null)

  const fetchRequests = useCallback(
    () => fundCollectionApi.list({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [page],
  )
  const { data, loading, error, reload } = useRequest(fetchRequests)
  const total = data?.total ?? 0

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  const triggerCollection = async () => {
    if (triggering) return
    setTriggering(true)
    try {
      const result = await fundCollectionApi.trigger()
      notify('success', t('fundCollection.triggered', { id: result.requestId }))
      reload()
    } catch (err) {
      if (!isHandledGlobally(err)) notify('error', apiErrorMessage(err, t('common.loadFailed')))
    } finally {
      setTriggering(false)
    }
  }

  const columns = [
    { key: 'id', label: t('fundCollection.column.id'), mono: true },
    {
      key: 'triggerType',
      label: t('fundCollection.column.triggerType'),
      render: (r) => t(`fundCollection.triggerType.${r.triggerType}`, { defaultValue: r.triggerType }),
    },
    {
      key: 'status',
      label: t('fundCollection.column.status'),
      render: (r) => (
        <Chip
          label={t(`fundCollection.status.${r.status}`, { defaultValue: r.status })}
          color={statusColor(r.status)}
          size="small"
        />
      ),
    },
    {
      key: 'counts',
      label: t('fundCollection.column.counts'),
      render: (r) => `${r.completedCount} / ${r.failedCount} / ${r.totalCount}`,
    },
    {
      key: 'createdAt',
      label: t('fundCollection.column.createdAt'),
      mono: true,
      render: (r) => formatDateTime(r.createdAt),
    },
    {
      key: 'startedAt',
      label: t('fundCollection.column.startedAt'),
      mono: true,
      render: (r) => (r.startedAt ? formatDateTime(r.startedAt) : EMPTY),
    },
    {
      key: 'completedAt',
      label: t('fundCollection.column.completedAt'),
      mono: true,
      render: (r) => (r.completedAt ? formatDateTime(r.completedAt) : EMPTY),
    },
    {
      key: 'detail',
      label: '',
      render: (r) => (
        <Button size="small" variant="text" onClick={() => setSelectedId(selectedId === r.id ? null : r.id)}>
          {selectedId === r.id ? t('common.close') : t('common.detail')}
        </Button>
      ),
    },
  ]

  return (
    <PageStack>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" disabled={triggering} onClick={triggerCollection}>
          {t('fundCollection.trigger')}
        </Button>
      </Box>
      <DataTable
        columns={columns}
        rows={data?.list ?? []}
        rowKey="id"
        loading={loading}
        error={error}
        emptyText={t('fundCollection.empty')}
      />
      <Pager total={total} page={page} pageSize={PAGE_SIZE} onChange={setPage} />
      {selectedId !== null && (
        <>
          <Divider />
          <Typography variant="subtitle2">
            {t('fundCollection.logsTitle', { id: selectedId })}
          </Typography>
          <RequestLogs requestId={selectedId} />
        </>
      )}
    </PageStack>
  )
}

export default FundCollectionScreen
