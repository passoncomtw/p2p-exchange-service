import { act, fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { fetchKycRequest, submitKycRequest } from '@/navigation/store/actions/kycActions';
import { fetchKycFailure, submitKycStart, submitKycSuccess } from '@/navigation/store/slices/kycSlice';
import { toLoaded } from '@/navigation/store/slices/resource';
import { createKyc, initialState, kycState } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { mockAlert, renderScreen } from '@/test/renderScreen';
import KycScreen from '.';

const ID_NUMBER = 'A123456789';

const pickSample = async (dialog: ReturnType<typeof mockAlert>, side: '正面' | '反面') => {
  await fireEvent.press(screen.getByRole('button', { name: `選擇${side}照片` }));
  await act(async () => dialog.press('測試圖片'));
};
const fillText = async (name: string, idNumber: string) => {
  await fireEvent.changeText(screen.getByLabelText('姓名'), name);
  await fireEvent.changeText(screen.getByLabelText('身分證字號'), idNumber);
};
const submit = () => fireEvent.press(screen.getByRole('button', { name: '送出審核' }));

describe('實名檢查', () => {
  it('載入前讀取狀態，讀取失敗時顯示無法載入', async () => {
    const { dispatched, update } = await renderScreen(<KycScreen />);
    expect(dispatched(fetchKycRequest.type)).toHaveLength(1);
    await update(fetchKycFailure({ code: 'SERVER_ERROR', message: '連線失敗' }));

    expect(screen.getByText('無法載入')).toBeOnTheScreen();
  });

  it.each([
    ['沒有姓名', '', ID_NUMBER, '請輸入姓名（1 至 50 字）'],
    ['身分證字號檢查碼錯誤', '測試', 'A123456780', '身分證字號格式不正確'],
    ['沒有照片', '測試', ID_NUMBER, '請提供身分證正反面照片'],
  ])('%s時顯示原因且不送出', async (_case, name, idNumber, message) => {
    const { dispatched } = await renderScreen(<KycScreen />, { state: kycState('none') });
    await fillText(name, idNumber);
    await submit();

    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(dispatched(submitKycRequest.type)).toEqual([]);
  });

  it('資料齊全時送出；審核中不再顯示表單', async () => {
    const dialog = mockAlert();
    const { dispatched, update } = await renderScreen(<KycScreen />, { state: kycState('none') });
    await fillText(' 測試姓名 ', ID_NUMBER.toLowerCase());
    await pickSample(dialog, '正面');
    await pickSample(dialog, '反面');
    await submit();

    expect(dispatched(submitKycRequest.type)).toEqual([
      submitKycRequest({
        name: '測試姓名',
        idNumber: ID_NUMBER,
        frontPhoto: expect.stringMatching(/.+/),
        backPhoto: expect.stringMatching(/.+/),
      }),
    ]);

    await update(submitKycSuccess(createKyc('pending')));
    expect(screen.getByText('審核中')).toBeOnTheScreen();
    expect(screen.queryByLabelText('身分證字號')).toBeNull();
  });

  it('送出中不可重複送出', async () => {
    const { dispatched, update } = await renderScreen(<KycScreen />, { state: kycState('none') });
    const button = screen.getByRole('button', { name: '送出審核' });
    await update(submitKycStart());
    await fireEvent.press(button);

    expect(screen.queryByRole('alert')).toBeNull();
    expect(dispatched(submitKycRequest.type)).toEqual([]);
  });

  it('被駁回時顯示原因並可重新送出', async () => {
    await renderScreen(<KycScreen />, {
      state: { kyc: { ...initialState.kyc, status: toLoaded({ ...createKyc('rejected'), rejectReason: '照片模糊' }) } },
    });

    expect(screen.getByText(/駁回原因：照片模糊。/)).toBeOnTheScreen();
    expect(screen.getByRole('button', { name: '重新送出' })).toBeOnTheScreen();
  });

  it('已通過時可回到掛單', async () => {
    await renderScreen(<KycScreen />, { state: kycState('approved') });
    await fireEvent.press(screen.getByRole('button', { name: '回到掛單' }));

    expect(navigation.popTo).toHaveBeenCalledWith('Tabs', { screen: 'Trade' });
  });
});
