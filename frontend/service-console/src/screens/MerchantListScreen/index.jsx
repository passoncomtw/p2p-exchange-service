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
import { MutedText } from 'src/components/CellText'
import { MERCHANT_STATUS_TONE } from 'src/constants/status'
import { fetchAll, paginate } from 'src/utils/fetchAll'
import { EMPTY, formatDate, formatUsdt } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { MerchantDrawer } from './MerchantDrawer'
import { canToggleStatus, toggleActionOf, useMerchantStatusToggle } from './useMerchantStatusToggle'
import { useMerchantStats } from './useMerchantStats'

const PAGE_SIZE = 20
const ALL = 'all'
const TABS = [ALL, 'active', 'pending', 'suspended']

const inTab = (merchant, tab) => tab === ALL || merchant.status === tab
const fetchMerchants = async () => (await fetchAll(merchantsApi.list)).list

const MerchantListScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState(ALL)
  const [page, setPage] = useState(1)
  const [openId, setOpenId] = useState(null)

  const merchants = useRequest(fetchMerchants)
  const all = merchants.data ?? []
  const { rows, hasNext } = paginate(all.filter((m) => inTab(m, tab)), page, PAGE_SIZE)
  const stats = useMerchantStats(rows)
  const reload = useCallback(() => {
    merchants.reload()
    stats.reload()
  }, [merchants.reload, stats.reload])
  const toggle = useMerchantStatusToggle(reload)

  const changeTab = (next) => {
    setTab(next)
    setPage(1)
  }

  const statOf = (merchant, pick) => (stats.data?.[merchant.id] ? pick(stats.data[merchant.id]) : EMPTY)

  const columns = [
    { key: 'name', label: t('merchant.column.name'), render: (m) => <Box component="span" sx={{ fontWeight: 500 }}>{m.name}</Box> },
    { key: 'loginEmail', label: t('merchant.column.email'), render: (m) => <Box component="span" sx={{ color: tokens.textSecondary }}>{m.loginEmail}</Box> },
    { key: 'activeListings', label: t('merchant.stats.activeListings'), align: 'right', mono: true, render: (m) => statOf(m, (s) => s.activeListings) },
    { key: 'lockedAmount', label: t('merchant.stats.lockedAmount'), align: 'right', mono: true, render: (m) => statOf(m, (s) => formatUsdt(s.lockedAmount)) },
    { key: 'createdAt', label: t('merchant.column.since'), mono: true, render: (m) => <MutedText>{formatDate(m.createdAt)}</MutedText> },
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
            {canToggleStatus(m) && (
              <Button
                variant="outlined"
                color={action === 'suspend' ? 'error' : 'inherit'}
                size="small"
                disabled={toggle.busy}
                onClick={() => toggle.ask(m)}
              >
                {t(`merchant.action.${action}`)}
              </Button>
            )}
          </Box>
        )
      },
    },
  ]

  return (
    <PageStack>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
        <FilterTabs
          label={t('merchant.tabsLabel')}
          value={tab}
          onChange={changeTab}
          options={TABS.map((value) => ({
            value,
            label: value === ALL ? t('common.all') : t(`merchant.status.${value}`),
            count: all.filter((m) => inTab(m, value)).length,
          }))}
        />
        <Button variant="contained" component={Link} to="/merchants/new" sx={{ px: '20px' }}>{t('merchant.create')}</Button>
      </Box>
      <DataTable columns={columns} rows={rows} loading={merchants.loading && !merchants.data} error={merchants.error} minWidth={980} />
      <Pager page={page} hasNext={hasNext} onChange={setPage} />
      {openId !== null && (
        <MerchantDrawer merchantId={openId} onClose={() => setOpenId(null)} onChanged={reload} />
      )}
      {toggle.dialog}
    </PageStack>
  )
}

export default MerchantListScreen
