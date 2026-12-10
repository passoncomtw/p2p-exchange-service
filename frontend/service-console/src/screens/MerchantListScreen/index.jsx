import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Box, Button } from '@mui/material'
import { merchantsApi } from 'src/apis/merchants'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { MERCHANT_STATUS_TONE } from 'src/constants/status'
import { formatDateTime } from 'src/utils/format'
import { MerchantDrawer } from './MerchantDrawer'

const PAGE_SIZE = 20
const ALL = 'all'
const TABS = [ALL, 'active', 'pending', 'suspended']

const MerchantListScreen = () => {
  const { t } = useTranslation()
  const [query, setQuery] = useState({ status: ALL, page: 1 })
  const [openId, setOpenId] = useState(null)

  const fetchMerchants = useCallback(() => merchantsApi.list({
    status: query.status === ALL ? undefined : query.status,
    limit: PAGE_SIZE,
    offset: (query.page - 1) * PAGE_SIZE,
  }), [query])
  const merchants = useRequest(fetchMerchants)
  const total = merchants.data?.total ?? 0

  const columns = [
    { key: 'id', label: t('merchant.column.id'), mono: true },
    { key: 'name', label: t('merchant.column.name') },
    { key: 'loginEmail', label: t('merchant.column.email') },
    { key: 'createdAt', label: t('merchant.column.since'), mono: true, render: (m) => formatDateTime(m.createdAt) },
    {
      key: 'status',
      label: t('merchant.column.status'),
      render: (m) => <StatusChip tone={MERCHANT_STATUS_TONE[m.status]} label={t(`merchant.status.${m.status}`, { defaultValue: m.status })} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (m) => <Button variant="outlined" color="inherit" size="small" onClick={() => setOpenId(m.id)}>{t('common.detail')}</Button>,
    },
  ]

  return (
    <PageStack>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: '12px' }}>
        <FilterTabs
          label={t('merchant.column.status')}
          value={query.status}
          onChange={(status) => setQuery({ status, page: 1 })}
          options={TABS.map((value) => ({ value, label: value === ALL ? t('common.all') : t(`merchant.status.${value}`) }))}
        />
        <Button variant="contained" component={Link} to="/merchants/new">{t('merchant.create')}</Button>
      </Box>
      <DataTable columns={columns} rows={merchants.data?.list} loading={merchants.loading && !merchants.data} error={merchants.error} />
      <Pager
        page={query.page}
        hasNext={query.page * PAGE_SIZE < total}
        onChange={(page) => setQuery({ ...query, page })}
        summary={t('merchant.summary', { total, page: query.page })}
      />
      {openId !== null && (
        <MerchantDrawer merchantId={openId} onClose={() => setOpenId(null)} onChanged={merchants.reload} />
      )}
    </PageStack>
  )
}

export default MerchantListScreen
