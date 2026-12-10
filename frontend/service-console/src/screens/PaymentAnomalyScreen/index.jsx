import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Typography } from '@mui/material'
import { paymentAnomaliesApi } from 'src/apis/paymentAnomalies'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { formatDateTime, formatTwd } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'

const PAGE_SIZE = 20

const PaymentAnomalyScreen = () => {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)

  const fetchAnomalies = useCallback(
    () => paymentAnomaliesApi.list({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [page],
  )
  const { data, loading, error } = useRequest(fetchAnomalies)
  const total = data?.total ?? 0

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
  ]

  return (
    <PageStack>
      <DataTable columns={columns} rows={data?.list} loading={loading} error={error} emptyText={t('anomaly.empty')} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} summary={t('anomaly.summary', { total, page })} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('anomaly.hint')}</Typography>
    </PageStack>
  )
}

export default PaymentAnomalyScreen
