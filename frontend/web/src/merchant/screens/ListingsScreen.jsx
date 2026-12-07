import { useCallback, useState } from 'react'
import { useOutletContext } from 'react-router'
import { Alert, Box, Button, Typography } from '@mui/material'
import { DataTable } from 'src/components/DataTable'
import { PageStack } from 'src/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { merchantApi } from 'src/merchant/apis/merchant'
import { useSubmit } from 'src/merchant/hooks/useSubmit'
import { ConfirmDialog, PrimaryButton, Row, Tabs } from 'src/merchant/components/ui'
import { formatFiat, formatUnits, formatUsdt } from 'src/merchant/utils/money'
import { formatTime, listingUsage } from 'src/merchant/utils/records'
import { merchantColors, monoSx, mutedSx } from 'src/merchant/theme'
import { CreateListingDrawer } from './CreateListingDrawer'
import { EditListingDialog } from './EditListingDialog'

const STATUS = {
  active: { label: '上架中', tone: 'success' },
  paused: { label: '已暫停', tone: 'warning' },
  completed: { label: '已售完', tone: 'neutral' },
  cancelled: { label: '已下架', tone: 'neutral' },
}
const OPEN_STATUSES = ['active', 'paused']
const LEGEND = [['已成交', tokens.textPrimary], ['訂單保留中', merchantColors.badge], ['剩餘可購', merchantColors.quotaRest]]
const rowButtonSx = { minHeight: 38, px: '12px', fontSize: 13, fontWeight: 400, borderColor: tokens.borderStrong }

// 僅用於長條寬度，以整數運算取到萬分位
const percent = (part, total) => (total > 0n ? `${Number((part * 10000n) / total) / 100}%` : '0%')

const Quota = ({ usage }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 248 }}>
    <Box aria-hidden sx={{ display: 'flex', height: 8, borderRadius: '4px', overflow: 'hidden', bgcolor: merchantColors.quotaRest }}>
      <Box sx={{ width: percent(usage.sold, usage.total), bgcolor: tokens.textPrimary }} />
      <Box sx={{ width: percent(usage.reserved, usage.total), bgcolor: merchantColors.badge }} />
    </Box>
    <Box sx={{ ...monoSx, fontSize: 12, color: tokens.textSecondary }}>
      {formatUnits(usage.sold)} / {formatUnits(usage.reserved)} / {formatUnits(usage.remaining)}　總量 {formatUnits(usage.total)}
    </Box>
  </Box>
)

const CancelDialog = ({ listing, onClose, onDone }) => {
  const { busy, submit } = useSubmit()

  const cancel = async () => {
    await submit(() => merchantApi.cancelListing(listing.id), '掛單已下架')
    onDone()
  }

  return (
    <ConfirmDialog
      danger
      title="下架並解除鎖定"
      items={[['掛單', `#${listing.id}`], ['解除鎖定', `${formatUsdt(listing.remainingAmount)} USDT`]]}
      warning="下架後無法恢復上架，需要時請另建掛單。仍有進行中訂單時無法下架。"
      confirmLabel="確認下架"
      busy={busy}
      onConfirm={cancel}
      onClose={onClose}
    />
  )
}

const ListingsScreen = () => {
  const orders = useOutletContext()
  const fetchListings = useCallback(() => merchantApi.listings(), [])
  const listings = useRequest(fetchListings)
  const [tab, setTab] = useState('all')
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState(null)
  const [cancelling, setCancelling] = useState(null)

  const rows = listings.data ?? []
  const countOf = (status) => rows.filter((l) => status === 'all' || l.status === status).length
  const usageOf = (listing) => listingUsage(listing, orders.data ?? [])

  const refresh = () => {
    setCreating(false)
    setCancelling(null)
    listings.reload()
  }

  const columns = [
    {
      key: 'id',
      label: '掛單編號',
      render: (l) => (
        <Box sx={monoSx}>
          <Box sx={{ fontSize: 13 }}>#{l.id}</Box>
          <Box sx={{ fontSize: 12, color: tokens.textMuted }}>{formatTime(l.createdAt)}</Box>
        </Box>
      ),
    },
    { key: 'price', label: '單價 TWD', align: 'right', mono: true, render: (l) => <strong>{formatFiat(l.price, 2)}</strong> },
    { key: 'quota', label: '額度使用（USDT）', render: (l) => <Quota usage={usageOf(l)} /> },
    { key: 'limit', label: '單筆限額 TWD', mono: true, render: (l) => `${formatFiat(l.minOrderFiat)} – ${formatFiat(l.maxOrderFiat)}` },
    { key: 'status', label: '狀態', render: (l) => <StatusChip tone={STATUS[l.status]?.tone} label={STATUS[l.status]?.label ?? l.status} /> },
    {
      key: 'action',
      label: '操作',
      align: 'right',
      render: (l) => OPEN_STATUSES.includes(l.status) && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="outlined" color="inherit" sx={rowButtonSx} onClick={() => setEditing(l)}>編輯</Button>
          <Button variant="outlined" color="inherit" sx={rowButtonSx} disabled title="暫停與恢復功能尚未開放">
            {l.status === 'active' ? '暫停' : '恢復上架'}
          </Button>
          <Button variant="outlined" color="error" sx={{ ...rowButtonSx, borderColor: tokens.dangerBorder }} onClick={() => setCancelling(l)}>
            下架並解除鎖定
          </Button>
        </Box>
      ),
    },
  ]

  return (
    <PageStack>
      <Row>
        <Tabs
          label="掛單狀態"
          value={tab}
          onChange={setTab}
          options={['all', ...Object.keys(STATUS)].map((value) => ({ value, label: STATUS[value]?.label ?? '全部', count: countOf(value) }))}
        />
        <PrimaryButton sx={{ px: '20px' }} onClick={() => setCreating(true)}>建立掛單</PrimaryButton>
      </Row>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '16px', fontSize: 13, color: tokens.textSecondary }}>
        {LEGEND.map(([label, color]) => (
          <Box key={label} component="span" sx={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
            <Box aria-hidden sx={{ width: 12, height: 12, borderRadius: '3px', bgcolor: color }} />
            {label}
          </Box>
        ))}
      </Box>
      {orders.error && <Alert severity="warning">訂單讀取失敗，已成交與保留數量暫時無法顯示正確。</Alert>}
      <DataTable
        columns={columns}
        rows={rows.filter((l) => tab === 'all' || l.status === tab)}
        loading={listings.loading && !listings.data}
        error={listings.error}
        emptyText="沒有此狀態的掛單"
        minWidth={900}
      />
      <Typography sx={mutedSx}>
        建立掛單時，總量自可用餘額鎖定。下架時剩餘可購數量解除鎖定；仍有進行中訂單的掛單，須待訂單完成或取消後才能下架。
      </Typography>
      {creating && <CreateListingDrawer onClose={() => setCreating(false)} onDone={refresh} />}
      {editing && <EditListingDialog listing={editing} onClose={() => setEditing(null)} />}
      {cancelling && (
        <CancelDialog listing={cancelling} onClose={() => setCancelling(null)} onDone={refresh} />
      )}
    </PageStack>
  )
}

export default ListingsScreen
