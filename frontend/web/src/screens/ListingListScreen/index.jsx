import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Typography } from '@mui/material'
import { listingsApi } from 'src/apis/listings'
import { useRequest } from 'src/hooks/useRequest'
import { DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'src/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { LISTING_STATUS_TONE } from 'src/constants/status'
import { formatTwd, formatUsdt, EMPTY } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'

const PAGE_SIZE = 20
const TABS = ['all', 'active', 'paused', 'completed', 'cancelled']
const TAKE_DOWN_STATUSES = ['active', 'paused']

const ListingListScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState('all')
  const [page, setPage] = useState(1)

  const fetchListings = useCallback(async () => {
    const res = await listingsApi.list({
      type: 'sell',
      status: tab === 'all' ? '' : tab,
      limit: PAGE_SIZE,
      offset: (page - 1) * PAGE_SIZE,
    })
    return res.list || []
  }, [tab, page])

  const { data, loading, error } = useRequest(fetchListings)

  const changeTab = (next) => {
    setTab(next)
    setPage(1)
  }

  const columns = [
    { key: 'id', label: t('listing.column.id'), mono: true, render: (l) => `#${l.id}` },
    { key: 'userId', label: t('listing.column.merchant'), render: (l) => `#${l.userId}` },
    { key: 'price', label: t('listing.column.price'), align: 'right', mono: true, render: (l) => formatTwd(l.price) },
    {
      key: 'quota',
      label: t('listing.column.quota'),
      mono: true,
      render: (l) => `${EMPTY} / ${EMPTY} / ${formatUsdt(l.remainingAmount)}`,
    },
    { key: 'activeOrders', label: t('listing.column.activeOrders'), align: 'right', render: () => EMPTY },
    {
      key: 'status',
      label: t('listing.column.status'),
      render: (l) => <StatusChip tone={LISTING_STATUS_TONE[l.status]} label={t(`listing.status.${l.status}`, l.status)} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (l) => TAKE_DOWN_STATUSES.includes(l.status) && (
        <Button variant="outlined" color="error" size="small" disabled>{t('listing.takeDown')}</Button>
      ),
    },
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('listing.column.status')}
        value={tab}
        onChange={changeTab}
        options={TABS.map((value) => ({ value, label: value === 'all' ? t('common.all') : t(`listing.status.${value}`) }))}
      />
      <DataTable columns={columns} rows={data} loading={loading} error={error} />
      <Pager page={page} hasNext={data?.length === PAGE_SIZE} onChange={setPage} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('listing.takeDownHint')}</Typography>
    </PageStack>
  )
}

export default ListingListScreen
