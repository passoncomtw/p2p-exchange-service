import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { walletApi } from 'src/apis/mock/wallet'
import { useRequest } from 'src/hooks/useRequest'
import { pushNotification } from 'src/slices/notificationSlice'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { FilterTabs } from 'src/components/FilterTabs'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { DepositTable } from './DepositTable'
import { WithdrawalTable } from './WithdrawalTable'

const WalletScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [tab, setTab] = useState('withdraw')
  const withdrawals = useRequest(walletApi.listWithdrawals)
  const deposits = useRequest(walletApi.listDeposits)

  const review = async (withdrawal, approved) => {
    await walletApi.review(withdrawal.id, approved)
    dispatch(pushNotification({ type: 'success', message: t(approved ? 'wallet.approved' : 'wallet.rejected') }))
    withdrawals.reload()
  }

  const pendingCount = withdrawals.data?.filter((w) => w.status === 'review').length

  return (
    <PageStack>
      <MockNotice />
      <CurrencySelect />
      <FilterTabs
        label={t('wallet.tabsLabel')}
        value={tab}
        onChange={setTab}
        options={[
          { value: 'deposit', label: t('wallet.tab.deposit'), count: deposits.data?.length },
          { value: 'withdraw', label: t('wallet.tab.withdraw'), count: pendingCount },
        ]}
      />
      {tab === 'withdraw'
        ? <WithdrawalTable rows={withdrawals.data} loading={withdrawals.loading} onReview={review} />
        : <DepositTable rows={deposits.data} loading={deposits.loading} />}
    </PageStack>
  )
}

export default WalletScreen
