import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useSelector } from 'react-redux'
import { Box, Button, Typography } from '@mui/material'
import { listingsApi } from 'src/apis/listings'
import { selectRole } from 'src/hooks/usePermission'
import { canForceCancelListing } from 'src/utils/permissions'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { LISTING_STATUS_TONE } from 'src/constants/status'
import { formatTwd, formatUsdt, EMPTY } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { ForceCancelDialog } from './ForceCancelDialog'
import { listingQuota } from './quota'

const PAGE_SIZE = 20
const TABS = ['all', 'active', 'paused', 'completed', 'cancelled']
const TAKE_DOWN_STATUSES = ['active', 'paused']

const ListingListScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState('all')
  const [page, setPage] = useState(1)
  const [takingDown, setTakingDown] = useState(null)
  const canTakeDown = canForceCancelListing(useSelector(selectRole))

  const fetchListings = useCallback(async () => {
    return listingsApi.list({
      type: 'sell',
      status: tab === 'all' ? '' : tab,
      limit: PAGE_SIZE,
      offset: (page - 1) * PAGE_SIZE,
    })
  }, [tab, page])

  const { data, loading, error, reload } = useRequest(fetchListings)
  const total = data?.total ?? 0

  const changeTab = (next) => {
    setTab(next)
    setPage(1)
  }

  const columns = [
    { key: 'id', label: t('listing.column.id'), mono: true, render: (l) => `#${l.id}` },
    {
      key: 'owner',
      label: t('listing.column.merchant'),
      render: (l) => (
        <Box>
          {l.ownerName}
          {!l.merchantId && <Box sx={{ fontSize: 12, color: tokens.textMuted }}>{t('listing.notMerchant')}</Box>}
        </Box>
      ),
    },
    { key: 'price', label: t('listing.column.price'), align: 'right', mono: true, render: (l) => formatTwd(l.price) },
    { key: 'total', label: t('listing.column.total'), align: 'right', mono: true, render: (l) => formatUsdt(l.totalAmount) },
    {
      key: 'quota',
      label: t('listing.column.quota'),
      mono: true,
      render: (l) => {
        const { sold, reserved, remaining } = listingQuota(l)
        return `${formatUsdt(sold)} / ${formatUsdt(reserved)} / ${formatUsdt(remaining)}`
      },
    },
    { key: 'activeOrders', label: t('listing.column.activeOrders'), align: 'right', mono: true, render: (l) => l.activeOrderCount },
    {
      key: 'status',
      label: t('listing.column.status'),
      render: (l) => <StatusChip tone={LISTING_STATUS_TONE[l.status]} label={t(`listing.status.${l.status}`, l.status)} />,
    },
    ...(canTakeDown ? [{
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (l) => TAKE_DOWN_STATUSES.includes(l.status) && (
        <Button variant="outlined" color="error" size="small" onClick={() => setTakingDown(l)}>{t('listing.takeDown')}</Button>
      ),
    }] : []),
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('listing.column.status')}
        value={tab}
        onChange={changeTab}
        options={TABS.map((value) => ({ value, label: value === 'all' ? t('common.all') : t(`listing.status.${value}`) }))}
      />
      <DataTable columns={columns} rows={data?.list} loading={loading} error={error} />
      <Pager
        page={page}
        hasNext={page * PAGE_SIZE < total}
        onChange={setPage}
        summary={t('listing.summary', { total, page })}
      />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('listing.takeDownHint')}</Typography>
      {takingDown && <ForceCancelDialog listing={takingDown} onClose={() => { setTakingDown(null); reload() }} />}
    </PageStack>
  )
}

export default ListingListScreen
