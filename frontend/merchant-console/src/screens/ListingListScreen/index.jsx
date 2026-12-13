import { useCallback, useState } from 'react'
import { useOutletContext } from 'react-router'
import { Alert, Box } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { PageStack } from 'console-web/components/PageStack'
import { useRequest } from 'console-web/hooks/useRequest'
import { DangerButton, PrimaryButton, rowButtonSx, SecondaryButton } from 'src/components/Buttons'
import { StatusChip, TypeChip } from 'src/components/Chips'
import { cardSx, DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { Row } from 'src/components/Row'
import { tokens } from 'src/theme/tokens'
import { listingsApi } from 'src/apis/listings'
import { LISTING_STATUS_TONE } from 'src/constants/status'
import { useSubmit } from 'src/hooks/useSubmit'
import { useRefreshOnChange } from 'src/hooks/useRefreshOnChange'
import { formatFiat, formatUnits } from 'src/utils/money'
import { formatListingId, formatTime, listingUsage } from 'src/utils/records'
import { monoSx } from 'src/theme/sx'
import { CreateListingDrawer } from './CreateListingDrawer'
import { EditListingDialog } from './EditListingDialog'

const OPEN_STATUSES = ['active', 'paused']
const TYPES = ['all', 'sell', 'buy']
const LEGEND = [['sold', tokens.textPrimary], ['reserved', tokens.badge], ['remaining', tokens.quotaRest]]

// 僅用於長條寬度，以整數運算取到萬分位
const percent = (part, total) => (total > 0n ? `${Number((part * 10000n) / total) / 100}%` : '0%')

const Quota = ({ usage, closed, totalLabel }) => {
  // 已下架掛單的剩餘額度已解除鎖定，長條只呈現成交與保留
  const base = closed ? usage.sold + usage.reserved : usage.total
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
      <Box aria-hidden sx={{ display: 'flex', height: 8, borderRadius: '4px', overflow: 'hidden', bgcolor: tokens.quotaRest }}>
        <Box sx={{ width: percent(usage.sold, base), bgcolor: tokens.textPrimary }} />
        <Box sx={{ width: percent(usage.reserved, base), bgcolor: tokens.badge }} />
      </Box>
      <Box sx={{ ...monoSx, fontSize: 12, color: tokens.textSecondary }}>
        {formatUnits(usage.sold)} / {formatUnits(usage.reserved)} / {formatUnits(usage.remaining)}　{totalLabel} {formatUnits(usage.total)}
      </Box>
    </Box>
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
  const [type, setType] = useState('all')
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState(null)
  const { busy, submit } = useSubmit()

  const all = listings.data ?? []
  const typed = all.filter((l) => type === 'all' || l.type === type)
  const rows = typed.filter((l) => tab === 'all' || l.status === tab)
  const usageOf = (listing) => listingUsage(listing, summary.data?.listings.find((a) => a.listingId === listing.id))

  const refresh = () => {
    setCreating(false)
    setEditing(null)
    listings.reload()
  }

  // 成功或失敗都重新讀取：失敗多半是狀態已在別處變更
  const run = async (action, message) => {
    await submit(action, message)
    listings.reload()
  }
  const toggle = (listing) => (listing.status === 'active'
    ? run(() => listingsApi.pause(listing.id), t('listing.paused'))
    : run(() => listingsApi.resume(listing.id), t('listing.resumed')))
  const cancel = (listing) => run(() => listingsApi.cancel(listing.id), t('listing.cancel.done'))

  const statusLabel = (l) => (l.status === 'completed' && l.type === 'buy'
    ? t('listing.status.filled')
    : t(`listing.status.${l.status}`, { defaultValue: l.status }))

  const columns = [
    {
      key: 'id',
      label: t('listing.column.id'),
      render: (l) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '2px', ...monoSx }}>
          <Box component="span" sx={{ fontSize: 13 }}>{formatListingId(l.id)}</Box>
          <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted }}>{formatTime(l.createdAt)}</Box>
        </Box>
      ),
    },
    {
      key: 'type',
      label: t('listing.column.type'),
      render: (l) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px', alignItems: 'flex-start' }}>
          <TypeChip type={l.type} />
          <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted, whiteSpace: 'nowrap' }}>{t(`listing.lockNote.${l.type}`)}</Box>
        </Box>
      ),
    },
    { key: 'price', label: t('listing.column.price'), align: 'right', mono: true, sx: { fontWeight: 600 }, render: (l) => formatFiat(l.price, 2) },
    { key: 'quota', label: t('listing.column.quota'), width: 280, render: (l) => <Quota usage={usageOf(l)} closed={l.status === 'cancelled'} totalLabel={t('listing.total')} /> },
    { key: 'limit', label: t('listing.column.limit'), mono: true, sx: { fontSize: 13 }, render: (l) => `${formatFiat(l.minOrderFiat)} – ${formatFiat(l.maxOrderFiat)}` },
    { key: 'status', label: t('common.status'), render: (l) => <StatusChip tone={LISTING_STATUS_TONE[l.status]} label={statusLabel(l)} /> },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      compact: true,
      render: (l) => OPEN_STATUSES.includes(l.status) && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <SecondaryButton sx={rowButtonSx} onClick={() => setEditing(l)}>{t('listing.edit.action')}</SecondaryButton>
          <SecondaryButton sx={rowButtonSx} disabled={busy} onClick={() => toggle(l)}>
            {l.status === 'active' ? t('listing.pause') : t('listing.resume')}
          </SecondaryButton>
          <DangerButton sx={rowButtonSx} disabled={busy} onClick={() => cancel(l)}>{t(`listing.cancel.action.${l.type}`)}</DangerButton>
        </Box>
      ),
    },
  ]

  const tabs = ['all', ...Object.keys(LISTING_STATUS_TONE)]

  return (
    <PageStack>
      <Row>
        <FilterTabs
          label={t('listing.tabsLabel')}
          value={tab}
          onChange={setTab}
          options={tabs.map((value) => ({ value, label: t(`listing.tab.${value}`), count: typed.filter((l) => value === 'all' || l.status === value).length }))}
        />
        <PrimaryButton sx={{ px: '20px' }} onClick={() => setCreating(true)}>{t('listing.create.title')}</PrimaryButton>
      </Row>
      <Row>
        <FilterTabs
          label={t('listing.typeTabsLabel')}
          value={type}
          onChange={setType}
          options={TYPES.map((value) => ({ value, label: t(`listing.typeTab.${value}`), count: all.filter((l) => value === 'all' || l.type === value).length }))}
        />
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '16px', fontSize: 13, color: tokens.textSecondary }}>
          {LEGEND.map(([key, color]) => (
            <Box key={key} component="span" sx={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
              <Box component="span" aria-hidden sx={{ width: 12, height: 12, borderRadius: '3px', bgcolor: color }} />
              {t(`listing.legend.${key}`)}
            </Box>
          ))}
        </Box>
      </Row>
      {summary.error && <Alert severity="warning">{t('listing.ordersFailed')}</Alert>}
      <DataTable
        columns={columns}
        rows={rows}
        loading={listings.loading && !listings.data}
        error={listings.error}
        emptyText={t('listing.empty')}
        minWidth={1000}
        emptyOutside
      />
      <Box component="p" sx={{ m: 0, fontSize: 13, lineHeight: 1.6, color: tokens.textMuted }}>{t('listing.footnote')}</Box>
      {creating && <CreateListingDrawer onClose={() => setCreating(false)} onDone={refresh} />}
      {editing && <EditListingDialog listing={editing} onClose={refresh} onDone={refresh} />}
    </PageStack>
  )
}

export default ListingListScreen
