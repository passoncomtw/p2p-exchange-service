import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Box, Button } from '@mui/material'
import { merchantsApi } from 'src/apis/mock/merchants'
import { useRequest } from 'src/hooks/useRequest'
import { DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { MERCHANT_STATUS_TONE } from 'src/constants/status'
import { formatUsdt } from 'src/utils/format'
import { MerchantDrawer } from './MerchantDrawer'

const TABS = ['all', 'ok', 'pending', 'banned']

const MerchantListScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState('all')
  const [openId, setOpenId] = useState(null)
  const { data, loading, reload } = useRequest(merchantsApi.list)
  const merchants = data ?? []
  const inTab = (value) => merchants.filter((m) => value === 'all' || m.status === value)

  const toggleBan = async (merchant) => {
    await merchantsApi.setBanned(merchant.id, merchant.status !== 'banned')
    reload()
  }

  const columns = [
    { key: 'name', label: t('merchant.column.name') },
    { key: 'email', label: t('merchant.column.email') },
    { key: 'listings', label: t('merchant.column.listings'), align: 'right', mono: true },
    { key: 'locked', label: t('merchant.column.locked'), align: 'right', mono: true, render: (m) => formatUsdt(m.locked) },
    { key: 'since', label: t('merchant.column.since'), mono: true },
    {
      key: 'status',
      label: t('merchant.column.status'),
      render: (m) => <StatusChip tone={MERCHANT_STATUS_TONE[m.status]} label={t(`merchant.status.${m.status}`)} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (m) => (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="outlined" color="inherit" size="small" onClick={() => setOpenId(m.id)}>{t('common.detail')}</Button>
          {m.status !== 'pending' && (
            <Button variant="outlined" color={m.status === 'banned' ? 'inherit' : 'error'} size="small" onClick={() => toggleBan(m)}>
              {t(m.status === 'banned' ? 'merchant.unban' : 'merchant.ban')}
            </Button>
          )}
        </Box>
      ),
    },
  ]

  return (
    <PageStack>
      <MockNotice />
      <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: '12px' }}>
        <FilterTabs
          label={t('merchant.column.status')}
          value={tab}
          onChange={setTab}
          options={TABS.map((value) => ({
            value,
            label: value === 'all' ? t('common.all') : t(`merchant.status.${value}`),
            count: inTab(value).length,
          }))}
        />
        <Button variant="contained" component={Link} to="/merchants/new">{t('merchant.create')}</Button>
      </Box>
      <DataTable columns={columns} rows={inTab(tab)} loading={loading && !data} />
      <MerchantDrawer merchant={merchants.find((m) => m.id === openId)} onClose={() => setOpenId(null)} onToggle={toggleBan} />
    </PageStack>
  )
}

export default MerchantListScreen
