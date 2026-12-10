import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { useSearchParams } from 'react-router'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { useReloadOnBackendEvent } from 'src/hooks/useReloadOnBackendEvent'
import { BACKEND_EVENT } from 'src/constants/events'
import { usePermission } from 'src/hooks/usePermission'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { LEVEL } from 'src/utils/permissions'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { ApproveWithdrawalDialog } from './ApproveWithdrawalDialog'
import { DepositPanel } from './DepositPanel'
import { RejectWithdrawalDialog } from './RejectWithdrawalDialog'
import { WithdrawalTable } from './WithdrawalTable'
import { PAGE_SIZE, WALLET_TABS } from './review'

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
  const [approving, setApproving] = useState(null)
  const [rejecting, setRejecting] = useState(null)

  // 依設計稿以單一表格列出全部下發，待審核的列可直接通過或駁回
  const fetchWithdrawals = useCallback(
    () => cryptoWithdrawalsApi.list({ tab: 'all', limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [page],
  )
  const withdrawals = useRequest(fetchWithdrawals)
  const total = withdrawals.data?.total ?? 0
  useReloadOnBackendEvent(BACKEND_EVENT.cryptoWithdrawalChanged, withdrawals.reload)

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
      setApproving(null)
      setRejecting(null)
      withdrawals.reload()
    }
  }

  const approve = () => review(approving, () => cryptoWithdrawalsApi.approve(approving.id), 'wallet.approved')
  const reject = (reason) => review(rejecting, () => cryptoWithdrawalsApi.reject(rejecting.id, reason), 'wallet.rejected')

  return (
    <PageStack>
      <CurrencySelect />
      <FilterTabs
        label={t('wallet.tabsLabel')}
        value={tab}
        onChange={setTab}
        options={WALLET_TABS.map((value) => ({ value, label: t(`wallet.tab.${value}`) }))}
      />
      {tab === 'withdraw' && (
        <>
          <WithdrawalTable
            rows={withdrawals.data?.list}
            loading={withdrawals.loading}
            error={withdrawals.error}
            canOperate={canOperate}
            busyId={busyId}
            onApprove={setApproving}
            onReject={setRejecting}
          />
          <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} summary={t('wallet.summary', { total, page })} />
        </>
      )}
      {tab === 'deposit' && <DepositPanel />}
      {approving && (
        <ApproveWithdrawalDialog
          withdrawal={approving}
          busy={busyId !== null}
          onCancel={() => setApproving(null)}
          onConfirm={approve}
        />
      )}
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
