import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch, useSelector } from 'react-redux'
import { Button, Typography } from '@mui/material'
import { listingsApi } from 'src/apis/listings'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { selectRole } from 'src/hooks/usePermission'
import { canForceCancelListing } from 'src/utils/permissions'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { LISTING_SIDE_TONE, LISTING_STATUS_TONE } from 'src/constants/status'
import { SmallText, StrongText } from 'src/components/CellText'
import { fetchAll, paginate } from 'src/utils/fetchAll'
import { formatPrice } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { listingQuota } from './quota'
import { QuotaBar } from './QuotaBar'

const PAGE_SIZE = 20
const ALL = 'all'
const TABS = [ALL, 'active', 'paused', 'cancelled']
const SIDES = [ALL, 'sell', 'buy']
const TAKE_DOWN_STATUSES = ['active', 'paused']

const fetchListings = async () => (await fetchAll(listingsApi.list)).list
const inTab = (listing, tab) => tab === ALL || listing.status === tab
const inSide = (listing, side) => side === ALL || listing.type === side

const ListingListScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [tab, setTab] = useState(ALL)
  const [side, setSide] = useState(ALL)
  const [page, setPage] = useState(1)
  const [busyId, setBusyId] = useState(null)
  const canTakeDown = canForceCancelListing(useSelector(selectRole))

  const { data, loading, error, reload } = useRequest(fetchListings)
  const listings = data ?? []
  const sideListings = listings.filter((listing) => inSide(listing, side))
  const { rows, hasNext } = paginate(sideListings.filter((listing) => inTab(listing, tab)), page, PAGE_SIZE)

  const changeFilter = (setFilter) => (next) => {
    setFilter(next)
    setPage(1)
  }

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 後端錯誤（例如已下架）顯示後端訊息；401/403 由全域處理
  const takeDown = async (listing) => {
    setBusyId(listing.id)
    try {
      await listingsApi.forceCancel(listing.id)
      notify('success', t('listing.takenDown', { id: listing.id }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusyId(null)
      reload()
    }
  }

  const columns = [
    { key: 'id', label: t('listing.column.id'), mono: true, render: (l) => <SmallText>#{l.id}</SmallText> },
    {
      key: 'side',
      label: t('listing.column.side'),
      render: (l) => <StatusChip tone={LISTING_SIDE_TONE[l.type]} label={t(`listing.side.${l.type}`, l.type)} />,
    },
    { key: 'ownerName', label: t('listing.column.merchant') },
    { key: 'price', label: t('listing.column.price'), align: 'right', mono: true, render: (l) => <StrongText>{formatPrice(l.price)}</StrongText> },
    { key: 'quota', label: t('listing.column.quota'), render: (l) => <QuotaBar {...listingQuota(l)} /> },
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
        <Button variant="outlined" color="error" size="small" disabled={busyId !== null} onClick={() => takeDown(l)}>{t('listing.takeDown')}</Button>
      ),
    }] : []),
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('listing.statusTabsLabel')}
        value={tab}
        onChange={changeFilter(setTab)}
        options={TABS.map((value) => ({
          value,
          label: value === ALL ? t('common.all') : t(`listing.tab.${value}`),
          count: sideListings.filter((listing) => inTab(listing, value)).length,
        }))}
      />
      <FilterTabs
        label={t('listing.sideTabsLabel')}
        value={side}
        onChange={changeFilter(setSide)}
        options={SIDES.map((value) => ({
          value,
          label: value === ALL ? t('listing.allSides') : t(`listing.side.${value}`),
          count: listings.filter((listing) => inSide(listing, value)).length,
        }))}
      />
      <DataTable columns={columns} rows={rows} loading={loading && !data} error={error} minWidth={1040} />
      <Pager page={page} hasNext={hasNext} onChange={setPage} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('listing.takeDownHint')}</Typography>
    </PageStack>
  )
}

export default ListingListScreen
