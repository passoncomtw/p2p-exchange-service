import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Box, Button, Typography } from '@mui/material'
import { merchantsApi } from 'src/apis/merchants'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { MockNotice } from 'console-web/components/MockNotice'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { MERCHANT_STATUS_TONE } from 'src/constants/status'
import { formatDateTime } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { MerchantDrawer } from './MerchantDrawer'
import { toggleActionOf, useMerchantStatusToggle } from './useMerchantStatusToggle'

const PAGE_SIZE = 20
const ALL = 'all'
const TABS = [ALL, 'active', 'pending', 'suspended']

// 後端列表沒有掛單與鎖定統計，以示意標記占位，實際數字在詳情
const MockCell = () => {
  const { t } = useTranslation()
  return <Typography component="span" sx={{ fontSize: 13, color: tokens.textMuted }}>{t('merchant.mockCell')}</Typography>
}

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
  const toggle = useMerchantStatusToggle(merchants.reload)
  const total = merchants.data?.total ?? 0

  const columns = [
    { key: 'name', label: t('merchant.column.name'), render: (m) => <Box component="span" sx={{ fontWeight: 500 }}>{m.name}</Box> },
    { key: 'loginEmail', label: t('merchant.column.email') },
    { key: 'activeListings', label: t('merchant.stats.activeListings'), align: 'right', render: () => <MockCell /> },
    { key: 'lockedAmount', label: t('merchant.stats.lockedAmount'), align: 'right', render: () => <MockCell /> },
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
      render: (m) => {
        const action = toggleActionOf(m)
        return (
          <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
            <Button variant="outlined" color="inherit" size="small" onClick={() => setOpenId(m.id)}>{t('common.detail')}</Button>
            <Button
              variant="outlined"
              color={action === 'suspend' ? 'error' : 'inherit'}
              size="small"
              disabled={toggle.busy}
              onClick={() => toggle.ask(m)}
            >
              {t(`merchant.action.${action}`)}
            </Button>
          </Box>
        )
      },
    },
  ]

  return (
    <PageStack>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: '12px' }}>
        <FilterTabs
          label={t('merchant.tabsLabel')}
          value={query.status}
          onChange={(status) => setQuery({ status, page: 1 })}
          options={TABS.map((value) => ({ value, label: value === ALL ? t('common.all') : t(`merchant.status.${value}`) }))}
        />
        <Button variant="contained" component={Link} to="/merchants/new">{t('merchant.create')}</Button>
      </Box>
      <MockNotice>{t('merchant.listNotice')}</MockNotice>
      <DataTable columns={columns} rows={merchants.data?.list} loading={merchants.loading && !merchants.data} error={merchants.error} minWidth={980} />
      <Pager
        page={query.page}
        hasNext={query.page * PAGE_SIZE < total}
        onChange={(page) => setQuery({ ...query, page })}
        summary={t('merchant.summary', { total, page: query.page })}
      />
      {openId !== null && (
        <MerchantDrawer merchantId={openId} onClose={() => setOpenId(null)} onChanged={merchants.reload} />
      )}
      {toggle.dialog}
    </PageStack>
  )
}

export default MerchantListScreen
