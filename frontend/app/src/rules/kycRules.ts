import { isValidIdNumber } from '@/constants/kyc';
import type { SubmitKycRequest } from '@/interfaces/kyc';

const NAME_MAX_LENGTH = 50;

/** 送審內容；照片尚未選擇時為空字串。回傳不能送出的原因，空字串代表可以送出 */
export function validateKycSubmission({ name, idNumber, frontPhoto, backPhoto }: SubmitKycRequest): string {
  // 以字元計長度，emoji 算 1 字
  if (name === '' || Array.from(name).length > NAME_MAX_LENGTH) return `請輸入姓名（1 至 ${NAME_MAX_LENGTH} 字）`;
  if (!isValidIdNumber(idNumber)) return '身分證字號格式不正確';
  if (!frontPhoto || !backPhoto) return '請提供身分證正反面照片';
  return '';
}
