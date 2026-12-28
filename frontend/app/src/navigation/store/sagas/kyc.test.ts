import { describe, expect, test } from 'vitest';
import { isKycApproved } from '@/constants/kyc';
import type { KycStatus } from '@/interfaces/kyc';
import { validateKycSubmission } from '@/rules/kycRules';
import { createKyc, kycState, timeoutError } from '@/test/fixtures';
import { setupStore } from '@/test/setupStore';
import { fetchKycRequest, submitKycRequest } from '../actions/kycActions';
import { sanitizeAction } from '../devToolsSanitizer';
import { selectKycApproved } from '../selectors';

const KYC_URL = '/app/kyc';
const submission = {
  name: '測試姓名',
  idNumber: 'A123456789',
  frontPhoto: 'front-photo-base64',
  backPhoto: 'back-photo-base64',
};

describe('實名狀態與送審', () => {
  test.each<{ status: KycStatus; approved: boolean }>([
    { status: 'none', approved: false },
    { status: 'pending', approved: false },
    { status: 'approved', approved: true },
    { status: 'rejected', approved: false },
  ])('K01 狀態 $status 寫入 state，可否交易：$approved', async ({ status, approved }) => {
    const store = setupStore({ auth: kycState('none').auth });
    await store.dispatch(fetchKycRequest());

    await store.reply(KYC_URL, createKyc(status));

    expect(store.getState().kyc.status.data).toEqual(createKyc(status));
    expect(selectKycApproved(store.getState())).toBe(approved);
    expect(isKycApproved(status)).toBe(approved);
  });

  test.each([
    { label: '0 字', name: '', accepted: false },
    { label: '1 字', name: '王', accepted: true },
    { label: '50 字', name: '王'.repeat(50), accepted: true },
    { label: '51 字', name: '王'.repeat(51), accepted: false },
    { label: '50 個 emoji', name: '😀'.repeat(50), accepted: true },
  ])('K02 姓名長度 $label，可否送出：$accepted', ({ name, accepted }) => {
    expect(validateKycSubmission({ ...submission, name }) === '').toBe(accepted);
  });

  test.each([
    { label: '身分證字號錯誤', change: { idNumber: 'A123456788' } },
    { label: '缺正面照片', change: { frontPhoto: '' } },
    { label: '缺反面照片', change: { backPhoto: '' } },
  ])('送審內容不完整時不可送出：$label', ({ change }) => {
    expect(validateKycSubmission({ ...submission, ...change })).not.toBe('');
  });

  test('K03 送審成功後更新狀態並通知一次', async () => {
    const store = setupStore(kycState('none'));
    await store.dispatch(submitKycRequest(submission));
    expect(store.getState().kyc.submitting).toBe(true);

    await store.reply(KYC_URL, createKyc('pending'));

    expect(store.getState().kyc).toEqual(kycState('pending').kyc);
    expect(store.messages()).toEqual(['實名資料已送出，等待審核']);
  });

  test.each([400, 409, 413, 500])('K03 送審回 %i 時保留原狀態並通知一次', async (status) => {
    const store = setupStore(kycState('rejected'));
    await store.dispatch(submitKycRequest(submission));

    await store.replyError(KYC_URL, status, '後端訊息');

    expect(store.getState().kyc).toEqual(kycState('rejected').kyc);
    expect(store.messages()).toEqual(['後端訊息']);
  });

  test('K03 送審逾時上限為 30 秒，逾時後保留原狀態並通知一次', async () => {
    const store = setupStore(kycState('none'));
    await store.dispatch(submitKycRequest(submission));
    expect(store.requests[0].timeout).toBe(30_000);

    await store.replyConnectionError(KYC_URL, timeoutError());

    expect(store.getState().kyc).toEqual(kycState('none').kyc);
    expect(store.messages()).toEqual(['連線逾時，請稍後再試']);
  });

  test('K04 送審期間與完成後，state 都沒有身分證字號與照片', async () => {
    const store = setupStore(kycState('none'));
    const expectNoSensitiveData = () => {
      const serialized = JSON.stringify(store.getState());
      [submission.idNumber, submission.frontPhoto, submission.backPhoto].forEach((value) =>
        expect(serialized).not.toContain(value),
      );
    };

    await store.dispatch(submitKycRequest(submission));
    expectNoSensitiveData();
    await store.reply(KYC_URL, createKyc('pending'));
    expectNoSensitiveData();
  });

  test('K04 傳給 Redux DevTools 的送審 action 已過濾，其他 action 不變', () => {
    expect(sanitizeAction(submitKycRequest(submission))).toEqual({ type: submitKycRequest.type, payload: '<已過濾>' });
    const other = fetchKycRequest();
    expect(sanitizeAction(other)).toBe(other);
  });

  test('K05 連續送審兩次只送出一次', async () => {
    const store = setupStore(kycState('none'));

    await store.dispatch(submitKycRequest(submission));
    await store.dispatch(submitKycRequest(submission));

    expect(store.requestCountOf(KYC_URL)).toBe(1);
  });
});
