import { isValidRejectReason } from 'src/screens/KycScreen/review'
import { WITHDRAWAL_STATUS_TONE } from 'src/constants/status'

export const WALLET_TABS = ['deposit', 'withdraw', 'fiatWithdraw', 'platform']
export const PAGE_SIZE = 20
export const REJECT_REASON_MAX_LENGTH = 100

export const isValidWithdrawalRejectReason = isValidRejectReason

// 只有待審核可操作；是否有操作權限由呼叫端另外判斷
export const canReviewWithdrawal = (withdrawal) => withdrawal.status === 'pending_review'

const AUTO_LABELLED = ['approved', 'sending', 'broadcasting', 'confirmed']

// 小額自動通過且未失敗者，依設計稿以通過方式取代出金進度
export const withdrawalStatusView = ({ status, approvalMode }) => (
  approvalMode === 'auto' && AUTO_LABELLED.includes(status)
    ? { labelKey: 'auto', tone: 'success' }
    : { labelKey: status, tone: WITHDRAWAL_STATUS_TONE[status] }
)
