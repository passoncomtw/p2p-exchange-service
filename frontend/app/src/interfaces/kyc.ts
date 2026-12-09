/** 實名狀態：未送出、審核中、已通過、已駁回；與後端 GET /app/kyc 一致 */
export type KycStatus = 'none' | 'pending' | 'approved' | 'rejected';

/** GET /app/kyc 與 POST /app/kyc 的回應 */
export interface KycStatusResponse {
  status: KycStatus;
  /** 只在 rejected 時有值 */
  rejectReason: string;
  /** 只保留首字母與末 3 碼，例如 A******789；未送出時為空字串 */
  maskedIdNumber: string;
  /** 最近一次送審時間（RFC 3339） */
  submittedAt: string | null;
  /** 審核時間（RFC 3339），審核中為 null */
  reviewedAt: string | null;
}

/** POST /app/kyc；照片為不含 data URL 前綴的標準 base64（JPEG 或 PNG） */
export interface SubmitKycRequest {
  name: string;
  idNumber: string;
  frontPhoto: string;
  backPhoto: string;
}
