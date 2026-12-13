import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch, useSelector } from 'react-redux'
import { useSearchParams } from 'react-router'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { depositsApi } from 'src/apis/deposits'
import { fiatWithdrawalsApi } from 'src/apis/fiatWithdrawals'
import { settingsApi } from 'src/apis/settings'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { useReloadOnBackendEvent } from 'src/hooks/useReloadOnBackendEvent'
import { BACKEND_EVENT } from 'src/constants/events'
import { selectRole, usePermission } from 'src/hooks/usePermission'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { canView, LEVEL } from 'src/utils/permissions'
import { EMPTY, formatTwd } from 'src/utils/format'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { DepositPanel } from './DepositPanel'
import { FiatWithdrawalPanel } from './FiatWithdrawalPanel'
import { PlatformWalletPanel } from './PlatformWalletPanel'
import { RejectWithdrawalDialog } from './RejectWithdrawalDialog'
import { WithdrawalTable } from './WithdrawalTable'
import { PAGE_SIZE, WALLET_TABS } from './review'

// 分頁籤筆數只取 total
const countOf = async (list, params) => (await list({ ...params, limit: 1, offset: 0 })).total
const fetchDepositCount = async () => {
  const totals = await Promise.all([depositsApi.listCrypto, depositsApi.listFiat].map((list) => countOf(list, { status: 'all' })))
  return totals[0] + totals[1]
}
const fetchPendingCount = () => countOf(cryptoWithdrawalsApi.list, { tab: 'pending_review' })
const fetchPendingFiatCount = () => countOf(fiatWithdrawalsApi.list, { status: 'pending' })

const WalletScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const canOperate = usePermission('wallet') === LEVEL.full
  const [searchParams, setSearchParams] = useSearchParams()
  const requestedTab = searchParams.get('tab')
  const tab = WALLET_TABS.includes(requestedTab) ? requestedTab : 'withdraw'
  const setTab = (next) => setSearchParams({ tab: next })
  const [page, setPage] = useState(1)
  const [busyId, setBusyId] = useState(null)
  const [rejecting, setRejecting] = useState(null)

  // 依設計稿以單一表格列出全部下發，待審核的列可直接通過或駁回
  const fetchWithdrawals = useCallback(
    () => cryptoWithdrawalsApi.list({ tab: 'all', limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [page],
  )
  const withdrawals = useRequest(fetchWithdrawals)
  const total = withdrawals.data?.total ?? 0
  const depositCount = useRequest(fetchDepositCount)
  const pendingCount = useRequest(fetchPendingCount)
  const pendingFiatCount = useRequest(fetchPendingFiatCount)
  const reload = useCallback(() => {
    withdrawals.reload()
    pendingCount.reload()
  }, [withdrawals.reload, pendingCount.reload])
  useReloadOnBackendEvent(BACKEND_EVENT.cryptoWithdrawalChanged, reload)

  // 門檻在系統設定內，只有可檢視系統設定的角色能查詢
  const canViewSettings = canView(useSelector(selectRole), 'settings')
  const fetchThreshold = useCallback(
    async () => (canViewSettings ? (await settingsApi.get()).withdrawAutoApproveThreshold : null),
    [canViewSettings],
  )
  const { data: threshold } = useRequest(fetchThreshold)
  const counts = { deposit: depositCount.data, withdraw: pendingCount.data, fiatWithdraw: pendingFiatCount.data }

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 失敗多半代表他人已先審核（409）：顯示後端訊息，不論成敗都重新載入最新狀態
  const review = async (withdrawal, request, successKey) => {
    if (busyId !== null) return
    setBusyId(withdrawal.id)
    try {
      await request()
      notify('success', t(successKey, { orderNo: withdrawal.orderNo }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusyId(null)
      setRejecting(null)
      reload()
    }
  }

  const approve = (withdrawal) => review(withdrawal, () => cryptoWithdrawalsApi.approve(withdrawal.id), 'wallet.approved')
  const reject = (reason) => review(rejecting, () => cryptoWithdrawalsApi.reject(rejecting.id, reason), 'wallet.rejected')

  return (
    <PageStack>
      <CurrencySelect />
      <FilterTabs
        label={t('wallet.tabsLabel')}
        value={tab}
        onChange={setTab}
        options={WALLET_TABS.map((value) => ({ value, label: t(`wallet.tab.${value}`), count: value === 'platform' ? undefined : counts[value] ?? EMPTY }))}
      />
      {tab === 'withdraw' && (
        <>
          <WithdrawalTable
            rows={withdrawals.data?.list}
            loading={withdrawals.loading}
            error={withdrawals.error}
            canOperate={canOperate}
            busyId={busyId}
            threshold={threshold == null ? EMPTY : formatTwd(threshold)}
            onApprove={approve}
            onReject={setRejecting}
          />
          <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} />
        </>
      )}
      {tab === 'deposit' && <DepositPanel />}
      {tab === 'platform' && <PlatformWalletPanel />}
      {tab === 'fiatWithdraw' && <FiatWithdrawalPanel canOperate={canOperate} onChanged={pendingFiatCount.reload} />}
      {rejecting && (
        <RejectWithdrawalDialog
          title={t('wallet.rejectDialog.title', { orderNo: rejecting.orderNo })}
          body={t('wallet.rejectDialog.body')}
          busy={busyId !== null}
          onCancel={() => setRejecting(null)}
          onSubmit={reject}
        />
      )}
    </PageStack>
  )
}

export default WalletScreen
