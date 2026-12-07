import { useCallback, useState } from 'react'
import { useSelector } from 'react-redux'
import { Link } from 'react-router'
import { Alert, Box, Button, Typography } from '@mui/material'
import { DataTable } from 'src/components/DataTable'
import { MockNotice } from 'src/components/MockNotice'
import { SectionCard } from 'src/components/SectionCard'
import { StatusChip } from 'src/components/StatusChip'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { merchantApi } from 'src/merchant/apis/merchant'
import { profileApi } from 'src/merchant/apis/mock/profile'
import { CurrencyPicker, PrimaryButton, Row, SecondaryButton, StatCard, Tabs, buttonSx } from 'src/merchant/components/ui'
import { EMPTY, formatFiat, formatUnits, sumUnits, toUnits } from 'src/merchant/utils/money'
import { formatTime } from 'src/merchant/utils/records'
import { monoSx, mutedSx } from 'src/merchant/theme'
import { DepositDialog } from './DepositDialog'
import { WithdrawDialog } from './WithdrawDialog'

const RECORD_STATUS = {
  deposit: {
    pending: ['等待鏈上確認', 'warning'],
    confirmed: ['已入帳', 'success'],
    failed: ['入帳失敗', 'danger'],
  },
  withdraw: {
    pending: ['待廣播', 'warning'],
    broadcasting: ['等待鏈上確認', 'warning'],
    confirmed: ['已出金', 'success'],
    failed: ['失敗，退回可用', 'neutral'],
  },
}
const IN_PROGRESS_WITHDRAWALS = ['pending', 'broadcasting']
const RECORD_TABS = [['all', '全部'], ['deposit', '充值'], ['withdraw', '提幣']]

const fetchWallet = async () => {
  const [wallets, deposits, withdrawals] = await Promise.all([
    merchantApi.wallets(), merchantApi.deposits(), merchantApi.withdrawals(),
  ])
  const usdt = wallets.find((w) => w.currency === 'USDT')
  const available = toUnits(usdt?.availableBalance)
  const frozen = toUnits(usdt?.frozenBalance)
  const withdrawing = sumUnits(withdrawals.filter((w) => IN_PROGRESS_WITHDRAWALS.includes(w.status)).map((w) => w.amount))
  const records = [
    ...deposits.map((d) => ({ ...d, kind: 'deposit', key: `D${d.id}`, reference: d.txHash })),
    ...withdrawals.map((w) => ({ ...w, kind: 'withdraw', key: `W${w.id}`, reference: w.txHash ? `${w.toAddress}／${w.txHash}` : w.toAddress })),
  ].sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt))
  return { available, withdrawing, locked: frozen - withdrawing, total: available + frozen, records }
}

const shorten = (text) => (text && text.length > 16 ? `${text.slice(0, 6)}…${text.slice(-6)}` : text)

const Grid = ({ min, children, sx }) => (
  <Box sx={{ display: 'grid', gridTemplateColumns: `repeat(auto-fit, minmax(min(${min}px, 100%), 1fr))`, gap: '14px', ...sx }}>{children}</Box>
)

const Section = ({ children }) => (
  <Box component="section" sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>{children}</Box>
)

const Heading = ({ children }) => <Typography component="h2" sx={{ fontSize: 17, fontWeight: 600 }}>{children}</Typography>

const MerchantInfo = ({ merchant }) => {
  const username = useSelector((state) => state.auth.username)
  const items = [
    ['商戶名稱', merchant?.name],
    ['商戶編號', merchant?.code],
    ['登入帳號', username],
    ['認證主體', merchant?.entity],
    ['二次驗證', merchant?.twoFactor],
    ['開通日期', merchant?.since],
  ]
  return (
    <SectionCard title="商戶資料">
      <Grid min={240} sx={{ gap: '16px 24px' }}>
        {items.map(([label, value]) => (
          <Box key={label} sx={{ fontSize: 14, wordBreak: 'break-all' }}>
            <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
            {value ?? EMPTY}
          </Box>
        ))}
      </Grid>
    </SectionCard>
  )
}

const Settlement = ({ data, loading }) => {
  const columns = [
    { key: 'id', label: '結算單號', mono: true },
    { key: 'period', label: '結算期間', mono: true },
    { key: 'count', label: '訂單數', align: 'right', mono: true },
    { key: 'amount', label: '金額 TWD', align: 'right', mono: true, render: (r) => <strong>{formatFiat(r.amount)}</strong> },
    { key: 'payDate', label: '撥款日', mono: true },
    { key: 'status', label: '狀態', render: (r) => <StatusChip tone={r.status === 'paid' ? 'success' : 'warning'} label={r.status === 'paid' ? '已撥款' : '待撥款'} /> },
  ]
  return (
    <Section>
      <Row sx={{ alignItems: 'baseline' }}>
        <Heading>新台幣結算</Heading>
        <Typography sx={mutedSx}>買家經綠界付款，平台收款後依結算週期撥付；撥款帳戶由營運設定</Typography>
      </Row>
      <Grid min={220}>
        <StatCard label="待結算 TWD" value={formatFiat(data?.pending)} note="已放行、尚未撥付的訂單" />
        <StatCard label="本月已撥付 TWD" value={formatFiat(data?.settledThisMonth)} />
        <StatCard label="下次撥款日" value={data?.nextPayDate ?? EMPTY} />
      </Grid>
      <DataTable columns={columns} rows={data?.list} loading={loading} minWidth={760} />
    </Section>
  )
}

const ProfileScreen = () => {
  const merchant = useRequest(useCallback(() => profileApi.merchant(), []))
  const settlement = useRequest(useCallback(() => profileApi.settlement(), []))
  const wallet = useRequest(useCallback(fetchWallet, []))
  const [dialog, setDialog] = useState(null)
  const [tab, setTab] = useState('all')

  const records = wallet.data?.records ?? []
  const inTab = (record, value) => value === 'all' || record.kind === value
  const amountOf = (key) => (wallet.data ? formatUnits(wallet.data[key]) : EMPTY)
  const close = () => setDialog(null)

  const columns = [
    { key: 'key', label: '單號', mono: true, render: (r) => `#${r.id}` },
    { key: 'kind', label: '類型', render: (r) => (r.kind === 'deposit' ? '充值' : '提幣') },
    {
      key: 'amount',
      label: '數量 USDT',
      align: 'right',
      mono: true,
      render: (r) => (
        <Box component="strong" sx={{ color: r.kind === 'deposit' ? tokens.success : tokens.textPrimary }}>
          {r.kind === 'deposit' ? '+' : '−'}{formatUnits(toUnits(r.amount))}
        </Box>
      ),
    },
    { key: 'fee', label: '費用', render: () => EMPTY },
    { key: 'reference', label: '地址／鏈上交易', render: (r) => <Box component="span" title={r.reference} sx={{ ...monoSx, fontSize: 13 }}>{r.reference ? r.reference.split('／').map(shorten).join('／') : EMPTY}</Box> },
    { key: 'createdAt', label: '時間', mono: true, render: (r) => formatTime(r.createdAt) },
    {
      key: 'status',
      label: '狀態',
      render: (r) => {
        const [label, tone] = RECORD_STATUS[r.kind][r.status] ?? [r.status, 'neutral']
        return <StatusChip tone={tone} label={label} />
      },
    },
  ]

  return (
    <>
      <MockNotice messageKey="merchant.profileMockNotice" />
      <MerchantInfo merchant={merchant.data} />
      <Settlement data={settlement.data} loading={settlement.loading} />
      <Section>
        <Row>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
            <Heading>錢包</Heading>
            <CurrencyPicker />
          </Box>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '10px' }}>
            <PrimaryButton sx={{ px: '22px' }} onClick={() => setDialog('deposit')}>充值</PrimaryButton>
            <SecondaryButton sx={{ px: '22px' }} disabled={!wallet.data} onClick={() => setDialog('withdraw')}>提幣</SecondaryButton>
            <Button component={Link} to="/ledger" sx={{ ...buttonSx, fontWeight: 400 }}>查看流水列表</Button>
          </Box>
        </Row>
        {wallet.error && <Alert severity="error">錢包資料讀取失敗。</Alert>}
        <Grid min={220}>
          <StatCard dark label="總資產 USDT" value={amountOf('total')} />
          <StatCard label="可用" value={amountOf('available')} />
          <StatCard label="掛單鎖定" value={amountOf('locked')} />
          <StatCard label="提幣處理中" value={amountOf('withdrawing')} />
        </Grid>
      </Section>
      <Section>
        <Row>
          <Heading>充值與提幣紀錄</Heading>
          <Tabs
            label="紀錄類型"
            value={tab}
            onChange={setTab}
            options={RECORD_TABS.map(([value, label]) => ({ value, label, count: records.filter((r) => inTab(r, value)).length }))}
          />
        </Row>
        <DataTable columns={columns} rows={records.filter((r) => inTab(r, tab))} rowKey="key" loading={wallet.loading} error={wallet.error} minWidth={900} />
      </Section>
      {dialog === 'deposit' && <DepositDialog onClose={close} />}
      {dialog === 'withdraw' && (
        <WithdrawDialog available={wallet.data.available} onClose={close} onDone={() => { close(); wallet.reload() }} />
      )}
    </>
  )
}

export default ProfileScreen
