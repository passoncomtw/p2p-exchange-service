import { useCallback, useState } from 'react'
import { useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Alert, Box, Button, Typography } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { MockNotice } from 'src/components/MockNotice'
import { SectionCard } from 'console-web/components/SectionCard'
import { StatusChip } from 'src/components/StatusChip'
import { useRequest } from 'console-web/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { walletApi } from 'src/apis/wallet'
import { paymentMethodsApi } from 'src/apis/paymentMethods'
import { DEPOSIT_STATUS_TONE, IN_PROGRESS_WITHDRAWALS, WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { profileApi } from 'src/apis/mock/profile'
import { PrimaryButton, SecondaryButton, buttonSx } from 'src/components/Buttons'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { FilterTabs } from 'src/components/FilterTabs'
import { Row } from 'src/components/Row'
import { StatCard } from 'src/components/StatCard'
import { EMPTY, formatFiat, formatUnits, sumUnits, toUnits } from 'src/utils/money'
import { formatTime } from 'src/utils/records'
import { monoSx, mutedSx } from 'src/theme/sx'
import { ChangePaymentMethodDialog } from './ChangePaymentMethodDialog'
import { DepositDialog } from './DepositDialog'
import { PaymentMethodDialog } from './PaymentMethodDialog'
import { WithdrawDialog } from './WithdrawDialog'

const RECORD_STATUS_TONE = { deposit: DEPOSIT_STATUS_TONE, withdraw: WITHDRAWAL_STATUS_TONE }
const RECORD_TABS = ['all', 'deposit', 'withdraw']

const fetchWallet = async () => {
  const [wallets, deposits, withdrawals] = await Promise.all([
    walletApi.wallets(), walletApi.deposits(), walletApi.withdrawals(),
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

// 商戶資料取自 GET /merchant/me（登入後由 ProtectedRoute 載入）
const MerchantInfo = () => {
  const { t } = useTranslation()
  const { merchantId, name, email, totpBound } = useSelector((state) => state.auth)
  const items = [
    [t('profile.info.name'), name],
    [t('profile.info.code'), merchantId],
    [t('profile.info.username'), email],
    [t('profile.info.twoFactor'), t(totpBound ? 'profile.info.twoFactorBound' : 'profile.info.twoFactorUnbound')],
  ]
  return (
    <SectionCard title={t('profile.info.title')}>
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

const PaymentMethods = () => {
  const { t } = useTranslation()
  const methods = useRequest(useCallback(() => paymentMethodsApi.list(), []))
  const [adding, setAdding] = useState(false)
  const [changing, setChanging] = useState(null)
  // 商家只能有一個啟用中的收款帳戶（列表只回啟用中的）；已有時以「更換」取代
  const canAdd = methods.data?.length === 0
  const close = () => { setAdding(false); methods.reload() }
  const closeChange = () => setChanging(null)
  const changed = () => { closeChange(); methods.reload() }
  const columns = [
    { key: 'bankName', label: t('profile.paymentMethod.bankName') },
    { key: 'accountName', label: t('profile.paymentMethod.accountName') },
    { key: 'accountNumber', label: t('profile.paymentMethod.accountNumber'), mono: true },
    {
      key: 'actions',
      label: '',
      align: 'right',
      render: (row) => <Button onClick={() => setChanging(row)}>{t('profile.paymentMethod.change')}</Button>,
    },
  ]
  return (
    <Section>
      <Row>
        <Heading>{t('profile.paymentMethod.title')}</Heading>
        {canAdd && <SecondaryButton sx={{ px: '22px' }} onClick={() => setAdding(true)}>{t('profile.paymentMethod.add')}</SecondaryButton>}
      </Row>
      <DataTable columns={columns} rows={methods.data} loading={methods.loading && !methods.data} error={methods.error} emptyText={t('profile.paymentMethod.empty')} />
      {adding && <PaymentMethodDialog onClose={close} onDone={close} />}
      {changing && <ChangePaymentMethodDialog current={changing} onClose={closeChange} onDone={changed} />}
    </Section>
  )
}

const Settlement = ({ data, loading }) => {
  const { t } = useTranslation()
  const columns = [
    { key: 'id', label: t('profile.settlement.id'), mono: true },
    { key: 'period', label: t('profile.settlement.period'), mono: true },
    { key: 'count', label: t('profile.settlement.count'), align: 'right', mono: true },
    { key: 'amount', label: t('profile.settlement.amount'), align: 'right', mono: true, render: (r) => <strong>{formatFiat(r.amount)}</strong> },
    { key: 'payDate', label: t('profile.settlement.payDate'), mono: true },
    { key: 'status', label: t('common.status'), render: (r) => <StatusChip tone={r.status === 'paid' ? 'success' : 'warning'} label={t(`profile.settlement.status.${r.status}`)} /> },
  ]
  return (
    <Section>
      <Row sx={{ alignItems: 'baseline' }}>
        <Heading>{t('profile.settlement.title')}</Heading>
        <Typography sx={mutedSx}>{t('profile.settlement.description')}</Typography>
      </Row>
      <Grid min={220}>
        <StatCard label={t('profile.settlement.pending')} value={formatFiat(data?.pending)} note={t('profile.settlement.pendingNote')} />
        <StatCard label={t('profile.settlement.settledThisMonth')} value={formatFiat(data?.settledThisMonth)} />
        <StatCard label={t('profile.settlement.nextPayDate')} value={data?.nextPayDate ?? EMPTY} />
      </Grid>
      <DataTable columns={columns} rows={data?.list} loading={loading} minWidth={760} />
    </Section>
  )
}

const ProfileScreen = () => {
  const { t } = useTranslation()
  const settlement = useRequest(useCallback(() => profileApi.settlement(), []))
  const wallet = useRequest(useCallback(fetchWallet, []))
  const [dialog, setDialog] = useState(null)
  const [tab, setTab] = useState('all')

  const records = wallet.data?.records ?? []
  const inTab = (record, value) => value === 'all' || record.kind === value
  const amountOf = (key) => (wallet.data ? formatUnits(wallet.data[key]) : EMPTY)
  const close = () => setDialog(null)

  const columns = [
    { key: 'key', label: t('profile.record.id'), mono: true, render: (r) => `#${r.id}` },
    { key: 'kind', label: t('profile.record.type'), render: (r) => t(`profile.record.kind.${r.kind}`) },
    {
      key: 'amount',
      label: t('profile.record.amount'),
      align: 'right',
      mono: true,
      render: (r) => (
        <Box component="strong" sx={{ color: r.kind === 'deposit' ? tokens.success : tokens.textPrimary }}>
          {r.kind === 'deposit' ? '+' : '−'}{formatUnits(toUnits(r.amount))}
        </Box>
      ),
    },
    { key: 'fee', label: t('profile.record.fee'), render: (r) => (r.kind === 'withdraw' ? formatUnits(toUnits(r.fee)) : EMPTY) },
    { key: 'reference', label: t('profile.record.reference'), render: (r) => <Box component="span" title={r.reference} sx={{ ...monoSx, fontSize: 13 }}>{r.reference ? r.reference.split('／').map(shorten).join('／') : EMPTY}</Box> },
    { key: 'createdAt', label: t('profile.record.time'), mono: true, render: (r) => formatTime(r.createdAt) },
    {
      key: 'status',
      label: t('common.status'),
      render: (r) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <StatusChip tone={RECORD_STATUS_TONE[r.kind][r.status]} label={t(`profile.record.status.${r.kind}.${r.status}`, { defaultValue: r.status })} />
          {r.rejectReason && <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{t('profile.record.rejectReason', { reason: r.rejectReason })}</Typography>}
        </Box>
      ),
    },
  ]

  return (
    <>
      <MerchantInfo />
      <PaymentMethods />
      <MockNotice messageKey="profile.mockNotice" />
      <Settlement data={settlement.data} loading={settlement.loading} />
      <Section>
        <Row>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
            <Heading>{t('profile.wallet.title')}</Heading>
            <CurrencySelect />
          </Box>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '10px' }}>
            <PrimaryButton sx={{ px: '22px' }} onClick={() => setDialog('deposit')}>{t('profile.wallet.deposit')}</PrimaryButton>
            <SecondaryButton sx={{ px: '22px' }} disabled={!wallet.data} onClick={() => setDialog('withdraw')}>{t('profile.wallet.withdraw')}</SecondaryButton>
            <Button component={Link} to="/ledger" sx={{ ...buttonSx, fontWeight: 400 }}>{t('profile.wallet.viewLedger')}</Button>
          </Box>
        </Row>
        {wallet.error && <Alert severity="error">{t('profile.wallet.loadFailed')}</Alert>}
        <Grid min={220}>
          <StatCard dark label={t('profile.wallet.total')} value={amountOf('total')} />
          <StatCard label={t('profile.wallet.available')} value={amountOf('available')} />
          <StatCard label={t('profile.wallet.locked')} value={amountOf('locked')} />
          <StatCard label={t('profile.wallet.withdrawing')} value={amountOf('withdrawing')} />
        </Grid>
      </Section>
      <Section>
        <Row>
          <Heading>{t('profile.record.title')}</Heading>
          <FilterTabs
            label={t('profile.record.tabsLabel')}
            value={tab}
            onChange={setTab}
            options={RECORD_TABS.map((value) => ({ value, label: value === 'all' ? t('common.all') : t(`profile.record.kind.${value}`), count: records.filter((r) => inTab(r, value)).length }))}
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
