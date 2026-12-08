import { useState } from 'react'
import { useOutletContext } from 'react-router'
import { Box, Button, Checkbox, FormControlLabel, Typography } from '@mui/material'
import { DataTable } from 'src/components/DataTable'
import { DetailDrawer } from 'src/components/DetailDrawer'
import { InfoGrid } from 'src/components/InfoGrid'
import { PageStack } from 'src/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { tokens } from 'src/theme/tokens'
import { merchantApi } from 'src/merchant/apis/merchant'
import { useSubmit } from 'src/merchant/hooks/useSubmit'
import { Modal, ModalActions, PrimaryButton, SecondaryButton, SummaryList, Tabs } from 'src/merchant/components/ui'
import { EMPTY, formatFiat, formatUsdt } from 'src/merchant/utils/money'
import { ORDER_STATUS, formatTime, maskUid, orderStatus } from 'src/merchant/utils/records'
import { monoSx, mutedSx } from 'src/merchant/theme'

const TABS = [['paid', '待放行'], ['pending', '待買家付款'], ['done', '已完成'], ['all', '全部']]

const inTab = (order, tab) => tab === 'all' || ORDER_STATUS[orderStatus(order)]?.tab === tab

const canRelease = (order) => order.status === 'paid'

const Status = ({ order }) => {
  const status = orderStatus(order)
  return <StatusChip tone={ORDER_STATUS[status]?.tone} label={ORDER_STATUS[status]?.label ?? status} />
}

const timelineOf = (order) => [
  [order.createdAt, `買家建立訂單，自掛單保留 ${formatUsdt(order.cryptoAmount)} USDT`],
  [order.paidAt, '買家標記已付款'],
  [order.completedAt, '商家放行，USDT 已轉給買家'],
  [order.cancelledAt, order.status === 'timeout' ? '付款逾時，系統取消' : `訂單取消${order.cancelReason ? `：${order.cancelReason}` : ''}`],
].filter(([at]) => at)

const OrderDetail = ({ order, onRelease, onClose }) => (
  <DetailDrawer open onClose={onClose} title={order.orderNo} status={<Status order={order} />}>
    <InfoGrid
      items={[
        { label: '付款方式', value: EMPTY },
        { label: '買家 UID', value: maskUid(order.buyerId) },
        { label: '訂單金額 TWD', value: formatFiat(order.fiatAmount) },
        { label: '實付金額 TWD', value: EMPTY },
        { label: '放行 USDT', value: formatUsdt(order.cryptoAmount) },
        { label: '掛單', value: `#${order.listingId}` },
        { label: '建立時間', value: formatTime(order.createdAt) },
      ]}
    />
    <Box component="section" aria-label="處理紀錄" sx={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
      <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500 }}>處理紀錄</Typography>
      {timelineOf(order).map(([at, text]) => (
        <Box key={text} sx={{ display: 'flex', gap: '10px', fontSize: 14, lineHeight: 1.5 }}>
          <Box aria-hidden sx={{ width: 8, height: 8, mt: '7px', borderRadius: '50%', bgcolor: tokens.textDisabled, flexShrink: 0 }} />
          <span>{formatTime(at)} {text}</span>
        </Box>
      ))}
    </Box>
    {canRelease(order) && (
      <Box sx={{ pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}`, display: 'flex' }}>
        <PrimaryButton sx={{ flex: 1 }} onClick={() => onRelease(order)}>確認收款並放行</PrimaryButton>
      </Box>
    )}
    {order.status === 'matched' && (
      <Typography sx={{ ...mutedSx, pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}` }}>
        等待買家付款。逾時未付款時，系統自動取消並把數量退回掛單。
      </Typography>
    )}
  </DetailDrawer>
)

const ReleaseDialog = ({ order, onClose, onDone }) => {
  const [checked, setChecked] = useState(false)
  const { busy, submit } = useSubmit()
  const amount = formatUsdt(order.cryptoAmount)

  const release = async () => {
    await submit(() => merchantApi.confirmOrder(order.id), '已放行')
    onDone()
  }

  return (
    <Modal title="確認收款並放行" maxWidth={480} onClose={busy ? undefined : onClose}>
      <SummaryList
        items={[
          ['訂單金額', `NT$ ${formatFiat(order.fiatAmount)}`],
          ['實付金額', EMPTY],
          ['付款方式', EMPTY],
          ['綠界交易編號', EMPTY],
          ['放行數量', `${amount} USDT`],
          ['訂單編號', order.orderNo],
        ]}
      />
      <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>
        目前僅代表買家已標記付款，系統尚未以綠界確認收款。請先核對實際入帳；放行後 USDT 會從掛單鎖定額度轉入買家錢包，無法撤回。
      </Typography>
      <FormControlLabel
        control={<Checkbox checked={checked} onChange={(e) => setChecked(e.target.checked)} />}
        label={`我確認放行 ${amount} USDT 給此訂單買家`}
        slotProps={{ typography: { sx: { fontSize: 14 } } }}
      />
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>取消</SecondaryButton>
        <PrimaryButton disabled={!checked || busy} onClick={release}>確認放行</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}

const OrdersScreen = () => {
  const { data, loading, error, reload } = useOutletContext()
  const [tab, setTab] = useState('paid')
  const [detail, setDetail] = useState(null)
  const [releasing, setReleasing] = useState(null)
  const orders = data ?? []

  const closeAll = () => {
    setReleasing(null)
    setDetail(null)
    reload()
  }

  const muted = (text) => <Box component="span" sx={{ color: tokens.textMuted, fontSize: 13 }}>{text}</Box>
  const columns = [
    { key: 'orderNo', label: '訂單編號', mono: true },
    { key: 'listing', label: '掛單', mono: true, render: (o) => muted(`#${o.listingId}`) },
    { key: 'pay', label: '付款方式（綠界）', render: (o) => <>{EMPTY} <Box component="span" sx={{ ...monoSx, fontSize: 12, color: tokens.textMuted }}>{maskUid(o.buyerId)}</Box></> },
    { key: 'fiat', label: '訂單金額 TWD', align: 'right', mono: true, render: (o) => formatFiat(o.fiatAmount) },
    { key: 'paid', label: '實付金額 TWD', align: 'right', mono: true, render: () => EMPTY },
    { key: 'crypto', label: '放行 USDT', align: 'right', mono: true, render: (o) => formatUsdt(o.cryptoAmount) },
    { key: 'status', label: '狀態', render: (o) => <Status order={o} /> },
    { key: 'time', label: '建立時間', mono: true, render: (o) => muted(formatTime(o.createdAt)) },
    {
      key: 'action',
      label: '操作',
      align: 'right',
      render: (o) => (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          {canRelease(o) && <Button variant="contained" sx={{ minHeight: 40, fontWeight: 500 }} onClick={() => setReleasing(o)}>確認收款並放行</Button>}
          <SecondaryButton sx={{ minHeight: 40, px: '14px', fontSize: 14 }} onClick={() => setDetail(o)}>詳情</SecondaryButton>
        </Box>
      ),
    },
  ]

  return (
    <PageStack>
      <Tabs
        label="訂單狀態"
        value={tab}
        onChange={setTab}
        options={TABS.map(([value, label]) => ({ value, label, count: orders.filter((o) => inTab(o, value)).length }))}
      />
      <DataTable
        columns={columns}
        rows={orders.filter((o) => inTab(o, tab))}
        loading={loading && !data}
        error={error}
        emptyText="目前沒有此狀態的訂單"
        minWidth={860}
      />
      {detail && <OrderDetail order={detail} onRelease={setReleasing} onClose={() => setDetail(null)} />}
      {releasing && <ReleaseDialog order={releasing} onClose={() => setReleasing(null)} onDone={closeAll} />}
    </PageStack>
  )
}

export default OrdersScreen
