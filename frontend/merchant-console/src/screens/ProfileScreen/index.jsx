import { useCallback, useState } from 'react'
import { useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Alert, Box } from '@mui/material'
import { useRequest } from 'console-web/hooks/useRequest'
import { PrimaryButton, rowButtonSx, SecondaryButton, TextButton } from 'src/components/Buttons'
import { StatusChip } from 'src/components/Chips'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { cardSx, DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { Row } from 'src/components/Row'
import { StatCard } from 'src/components/StatCard'
import { paymentMethodsApi } from 'src/apis/paymentMethods'
import { walletApi } from 'src/apis/wallet'
import { DEPOSIT_STATUS_TONE, IN_PROGRESS_WITHDRAWALS, WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { tokens } from 'src/theme/tokens'
import { EMPTY, formatUnits, sumUnits, toUnits } from 'src/utils/money'
import { formatTime } from 'src/utils/records'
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

const shorten = (text) => (text && text.length > 16 ? `${text.slice(0, 4)}…${text.slice(-4)}` : text)

const headingSx = { m: 0, fontSize: 17, fontWeight: 600 }

const Section = ({ children }) => (
  <Box component="section" sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>{children}</Box>
)

// 商戶資料取自 GET /merchant/me（登入後由 ProtectedRoute 載入）；認證主體與開通日期後端未提供
const MerchantInfo = () => {
  const { t } = useTranslation()
  const { merchantId, name, email, totpBound } = useSelector((state) => state.auth)
  const items = [
    { key: 'name', value: name, sx: { fontWeight: 500 } },
    { key: 'code', value: merchantId },
    { key: 'username', value: email },
    { key: 'subject', value: null },
    { key: 'twoFactor', value: t(totpBound ? 'profile.info.twoFactorBound' : 'profile.info.twoFactorUnbound'), sx: totpBound ? { color: tokens.success } : undefined },
    { key: 'openedAt', value: null },
  ]
  return (
    <Box sx={{ ...cardSx, p: '20px 24px', display: 'flex', flexDirection: 'column', gap: '16px' }}>
      <Box component="h2" sx={headingSx}>{t('profile.info.title')}</Box>
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(240px, 100%), 1fr))', gap: '16px 24px', fontSize: 14 }}>
        {items.map(({ key, value, sx }) => (
          <Box key={key} sx={{ display: 'flex', flexDirection: 'column', gap: '4px', wordBreak: 'break-all' }}>
            <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted }}>{t(`profile.info.${key}`)}</Box>
            <Box component="span" sx={sx}>{value ?? EMPTY}</Box>
          </Box>
        ))}
      </Box>
    </Box>
  )
}

// 賣幣掛單須有一個啟用中的收款帳戶（列表只回啟用中的）；已有時以「更換」取代，更換須輸入二次驗證碼
const PaymentMethods = () => {
  const { t } = useTranslation()
  const methods = useRequest(useCallback(() => paymentMethodsApi.list(), []))
  const [adding, setAdding] = useState(false)
  const [changing, setChanging] = useState(null)
  const canAdd = methods.data?.length === 0
  const closeAdd = () => { setAdding(false); methods.reload() }
  const changed = () => { setChanging(null); methods.reload() }
  const columns = [
    { key: 'bankName', label: t('profile.paymentMethod.bankName') },
    { key: 'accountName', label: t('profile.paymentMethod.accountName') },
    { key: 'accountNumber', label: t('profile.paymentMethod.accountNumber'), mono: true },
    {
      key: 'actions',
      label: t('common.action'),
      align: 'right',
      render: (row) => <TextButton sx={rowButtonSx} onClick={() => setChanging(row)}>{t('profile.paymentMethod.change')}</TextButton>,
    },
  ]
  return (
    <Section>
      <Row>
        <Box component="h2" sx={headingSx}>{t('profile.paymentMethod.title')}</Box>
        {canAdd && <SecondaryButton sx={{ px: '22px' }} onClick={() => setAdding(true)}>{t('profile.paymentMethod.add')}</SecondaryButton>}
      </Row>
      <DataTable
        columns={columns}
        rows={methods.data}
        loading={methods.loading && !methods.data}
        error={methods.error}
        emptyText={t('profile.paymentMethod.empty')}
      />
      {adding && <PaymentMethodDialog onClose={closeAdd} onDone={closeAdd} />}
      {changing && <ChangePaymentMethodDialog current={changing} onClose={() => setChanging(null)} onDone={changed} />}
    </Section>
  )
}

const ProfileScreen = () => {
  const { t } = useTranslation()
  const wallet = useRequest(useCallback(fetchWallet, []))
  const [dialog, setDialog] = useState(null)
  const [tab, setTab] = useState('all')

  const records = wallet.data?.records ?? []
  const inTab = (record, value) => value === 'all' || record.kind === value
  const amountOf = (key) => (wallet.data ? formatUnits(wallet.data[key]) : EMPTY)
  const close = () => setDialog(null)

  const columns = [
    { key: 'id', label: t('profile.record.id'), mono: true, sx: { fontSize: 13 }, render: (r) => r.key },
    { key: 'kind', label: t('profile.record.type'), render: (r) => t(`profile.record.kind.${r.kind}`) },
    {
      key: 'amount',
      label: t('profile.record.amount'),
      align: 'right',
      mono: true,
      sx: { fontWeight: 600 },
      render: (r) => (
        <Box component="span" sx={{ color: r.kind === 'deposit' ? tokens.success : tokens.textPrimary }}>
          {r.kind === 'deposit' ? '+' : '−'}{formatUnits(toUnits(r.amount))}
        </Box>
      ),
    },
    { key: 'fee', label: t('profile.record.fee'), sx: { fontSize: 13, color: tokens.textSecondary }, render: (r) => (r.kind === 'withdraw' ? t('profile.record.feeValue', { fee: formatUnits(toUnits(r.fee)), networkFee: formatUnits(toUnits(r.networkFee)) }) : EMPTY) },
    { key: 'reference', label: t('profile.record.reference'), mono: true, sx: { fontSize: 13, color: tokens.textSecondary }, render: (r) => <span title={r.reference}>{r.reference ? r.reference.split('／').map(shorten).join('／') : EMPTY}</span> },
    { key: 'createdAt', label: t('profile.record.time'), mono: true, sx: { fontSize: 13, color: tokens.textMuted }, render: (r) => formatTime(r.createdAt) },
    {
      key: 'status',
      label: t('common.status'),
      render: (r) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px', alignItems: 'flex-start' }}>
          <StatusChip tone={RECORD_STATUS_TONE[r.kind][r.status]} label={t(`profile.record.status.${r.kind}.${r.status}`, { defaultValue: r.status })} />
          {r.rejectReason && <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted }}>{t('profile.record.rejectReason', { reason: r.rejectReason })}</Box>}
        </Box>
      ),
    },
  ]

  return (
    <Box component="section" sx={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
      <MerchantInfo />
      <PaymentMethods />
      <Section>
        <Row>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
            <Box component="h2" sx={headingSx}>{t('profile.wallet.title')}</Box>
            <CurrencySelect />
          </Box>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '10px' }}>
            <PrimaryButton sx={{ px: '22px' }} onClick={() => setDialog('deposit')}>{t('profile.wallet.deposit')}</PrimaryButton>
            <SecondaryButton sx={{ px: '22px' }} disabled={!wallet.data} onClick={() => setDialog('withdraw')}>{t('profile.wallet.withdraw')}</SecondaryButton>
            <TextButton component={Link} to="/ledger" sx={{ px: '16px' }}>{t('profile.wallet.viewLedger')}</TextButton>
          </Box>
        </Row>
        {wallet.error && <Alert severity="error">{t('profile.wallet.loadFailed')}</Alert>}
        <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(220px, 100%), 1fr))', gap: '14px' }}>
          <StatCard dark label={t('profile.wallet.total')} value={amountOf('total')} />
          <StatCard label={t('profile.wallet.available')} value={amountOf('available')} />
          <StatCard label={t('profile.wallet.locked')} value={amountOf('locked')} />
          <StatCard label={t('profile.wallet.withdrawing')} value={amountOf('withdrawing')} />
        </Box>
      </Section>
      <Section>
        <Row>
          <Box component="h2" sx={headingSx}>{t('profile.record.title')}</Box>
          <FilterTabs
            label={t('profile.record.tabsLabel')}
            value={tab}
            onChange={setTab}
            options={RECORD_TABS.map((value) => ({ value, label: value === 'all' ? t('common.all') : t(`profile.record.kind.${value}`), count: records.filter((r) => inTab(r, value)).length }))}
          />
        </Row>
        <DataTable columns={columns} rows={records.filter((r) => inTab(r, tab))} rowKey="key" loading={wallet.loading} error={wallet.error} minWidth={900} cellPadding="13px 16px" />
      </Section>
      {dialog === 'deposit' && <DepositDialog onClose={close} />}
      {dialog === 'withdraw' && (
        <WithdrawDialog available={wallet.data.available} onClose={close} onDone={() => { close(); wallet.reload() }} />
      )}
    </Box>
  )
}

export default ProfileScreen
