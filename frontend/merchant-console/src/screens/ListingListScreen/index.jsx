import { useCallback, useState } from 'react'
import { useOutletContext } from 'react-router'
import { Alert, Box, Button, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { useRequest } from 'console-web/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { listingsApi } from 'src/apis/listings'
import { LISTING_STATUS_TONE } from 'src/constants/status'
import { useSubmit } from 'src/hooks/useSubmit'
import { useRefreshOnChange } from 'src/hooks/useRefreshOnChange'
import { PrimaryButton } from 'src/components/Buttons'
import { ConfirmDialog } from 'src/components/ConfirmDialog'
import { FilterTabs } from 'src/components/FilterTabs'
import { Row } from 'src/components/Row'
import { formatFiat, formatUnits, formatUsdt } from 'src/utils/money'
import { formatTime, listingUsage } from 'src/utils/records'
import { monoSx, mutedSx } from 'src/theme/sx'
import { CreateListingDrawer } from './CreateListingDrawer'
import { EditListingDialog } from './EditListingDialog'

const OPEN_STATUSES = ['active', 'paused']
const LEGEND = [['sold', tokens.textPrimary], ['reserved', tokens.badge], ['remaining', tokens.quotaRest]]
const rowButtonSx = { minHeight: 38, px: '12px', fontSize: 13, fontWeight: 400, borderColor: tokens.borderStrong }

// 僅用於長條寬度，以整數運算取到萬分位
const percent = (part, total) => (total > 0n ? `${Number((part * 10000n) / total) / 100}%` : '0%')

const Quota = ({ usage, totalLabel }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 248 }}>
    <Box aria-hidden sx={{ display: 'flex', height: 8, borderRadius: '4px', overflow: 'hidden', bgcolor: tokens.quotaRest }}>
      <Box sx={{ width: percent(usage.sold, usage.total), bgcolor: tokens.textPrimary }} />
      <Box sx={{ width: percent(usage.reserved, usage.total), bgcolor: tokens.badge }} />
    </Box>
    <Box sx={{ ...monoSx, fontSize: 12, color: tokens.textSecondary }}>
      {formatUnits(usage.sold)} / {formatUnits(usage.reserved)} / {formatUnits(usage.remaining)}　{totalLabel} {formatUnits(usage.total)}
    </Box>
  </Box>
)

const CancelDialog = ({ listing, onClose, onDone }) => {
  const { t } = useTranslation()
  const { busy, submit } = useSubmit()

  const cancel = async () => {
    await submit(() => listingsApi.cancel(listing.id), t('listing.cancel.done'))
    onDone()
  }

  return (
    <ConfirmDialog
      danger
      title={t('listing.cancel.title')}
      items={[[t('listing.cancel.listing'), `#${listing.id}`], [t('listing.cancel.unlock'), `${formatUsdt(listing.remainingAmount)} USDT`]]}
      warning={t('listing.cancel.warning')}
      confirmLabel={t('listing.cancel.confirm')}
      busy={busy}
      onConfirm={cancel}
      onClose={onClose}
    />
  )
}

const ListingListScreen = () => {
  const { t } = useTranslation()
  const { summary, orderVersion } = useOutletContext()
  const fetchListings = useCallback((config) => listingsApi.list(config), [])
  const listings = useRequest(fetchListings)
  // 訂單成立或結束會改變掛單剩餘量
  useRefreshOnChange(orderVersion, listings.refresh)
  const [tab, setTab] = useState('all')
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState(null)
  const [cancelling, setCancelling] = useState(null)
  const { busy, submit } = useSubmit()

  const rows = listings.data ?? []
  const countOf = (status) => rows.filter((l) => status === 'all' || l.status === status).length
  const usageOf = (listing) => listingUsage(listing, summary.data?.listings.find((a) => a.listingId === listing.id))

  const refresh = () => {
    setCreating(false)
    setEditing(null)
    setCancelling(null)
    listings.reload()
  }

  // 成功或失敗都重新讀取：失敗多半是狀態已在別處變更
  const toggle = async (listing) => {
    const active = listing.status === 'active'
    await submit(
      () => (active ? listingsApi.pause(listing.id) : listingsApi.resume(listing.id)),
      t(active ? 'listing.paused' : 'listing.resumed'),
    )
    listings.reload()
  }

  const columns = [
    {
      key: 'id',
      label: t('listing.column.id'),
      render: (l) => (
        <Box sx={monoSx}>
          <Box sx={{ fontSize: 13 }}>#{l.id}</Box>
          <Box sx={{ fontSize: 12, color: tokens.textMuted }}>{formatTime(l.createdAt)}</Box>
        </Box>
      ),
    },
    { key: 'price', label: t('listing.column.price'), align: 'right', mono: true, render: (l) => <strong>{formatFiat(l.price, 2)}</strong> },
    { key: 'quota', label: t('listing.column.quota'), render: (l) => <Quota usage={usageOf(l)} totalLabel={t('listing.total')} /> },
    { key: 'limit', label: t('listing.column.limit'), mono: true, render: (l) => `${formatFiat(l.minOrderFiat)} – ${formatFiat(l.maxOrderFiat)}` },
    { key: 'status', label: t('common.status'), render: (l) => <StatusChip tone={LISTING_STATUS_TONE[l.status]} label={t(`listing.status.${l.status}`, { defaultValue: l.status })} /> },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (l) => OPEN_STATUSES.includes(l.status) && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="outlined" color="inherit" sx={rowButtonSx} onClick={() => setEditing(l)}>{t('listing.edit.action')}</Button>
          <Button variant="outlined" color="inherit" sx={rowButtonSx} disabled={busy} onClick={() => toggle(l)}>
            {l.status === 'active' ? t('listing.pause') : t('listing.resume')}
          </Button>
          <Button variant="outlined" color="error" sx={{ ...rowButtonSx, borderColor: tokens.dangerBorder }} onClick={() => setCancelling(l)}>
            {t('listing.cancel.title')}
          </Button>
        </Box>
      ),
    },
  ]

  return (
    <PageStack>
      <Row>
        <FilterTabs
          label={t('listing.tabsLabel')}
          value={tab}
          onChange={setTab}
          options={['all', ...Object.keys(LISTING_STATUS_TONE)].map((value) => ({ value, label: value === 'all' ? t('common.all') : t(`listing.status.${value}`), count: countOf(value) }))}
        />
        <PrimaryButton sx={{ px: '20px' }} onClick={() => setCreating(true)}>{t('listing.create.title')}</PrimaryButton>
      </Row>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '16px', fontSize: 13, color: tokens.textSecondary }}>
        {LEGEND.map(([key, color]) => (
          <Box key={key} component="span" sx={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
            <Box aria-hidden sx={{ width: 12, height: 12, borderRadius: '3px', bgcolor: color }} />
            {t(`listing.legend.${key}`)}
          </Box>
        ))}
      </Box>
      {summary.error && <Alert severity="warning">{t('listing.ordersFailed')}</Alert>}
      <DataTable
        columns={columns}
        rows={rows.filter((l) => tab === 'all' || l.status === tab)}
        loading={listings.loading && !listings.data}
        error={listings.error}
        emptyText={t('listing.empty')}
        minWidth={900}
      />
      <Typography sx={mutedSx}>
        {t('listing.footnote')}
      </Typography>
      {creating && <CreateListingDrawer onClose={() => setCreating(false)} onDone={refresh} />}
      {editing && <EditListingDialog listing={editing} onClose={refresh} onDone={refresh} />}
      {cancelling && (
        <CancelDialog listing={cancelling} onClose={() => setCancelling(null)} onDone={refresh} />
      )}
    </PageStack>
  )
}

export default ListingListScreen
