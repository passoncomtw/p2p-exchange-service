import { isValidRejectReason } from 'src/screens/KycScreen/review'

export const WALLET_TABS = ['deposit', 'withdraw', 'fiatWithdraw']
export const WITHDRAWAL_TABS = ['pending_review', 'auto', 'processed', 'all']
export const DEPOSIT_KINDS = ['crypto', 'fiat']
export const DEPOSIT_STATUS_FILTERS = {
  crypto: ['all', 'pending', 'confirmed', 'failed'],
  fiat: ['all', 'waiting_payment', 'awaiting_result', 'credited', 'incomplete'],
}
export const PAGE_SIZE = 20
export const REJECT_REASON_MAX_LENGTH = 100

export const isValidWithdrawalRejectReason = isValidRejectReason

// 只有待審核可操作；是否有操作權限由呼叫端另外判斷
export const canReviewWithdrawal = (withdrawal) => withdrawal.status === 'pending_review'

export const FIAT_WITHDRAWAL_STATUSES = ['pending', 'approved', 'rejected', 'all']

export const canReviewFiatWithdrawal = (withdrawal) => withdrawal.status === 'pending'
