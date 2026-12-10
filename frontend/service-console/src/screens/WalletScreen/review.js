import { isValidRejectReason } from 'src/screens/KycScreen/review'

export const WALLET_TABS = ['deposit', 'withdraw']
export const DEPOSIT_KINDS = ['crypto', 'fiat']
export const PAGE_SIZE = 20
export const REJECT_REASON_MAX_LENGTH = 100

export const isValidWithdrawalRejectReason = isValidRejectReason

// 只有待審核可操作；是否有操作權限由呼叫端另外判斷
export const canReviewWithdrawal = (withdrawal) => withdrawal.status === 'pending_review'
