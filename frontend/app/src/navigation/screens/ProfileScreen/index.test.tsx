import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { AUTH_SAGA_ACTIONS, logoutRequest } from '@/navigation/store/actions/authActions';
import { fetchKycRequest } from '@/navigation/store/actions/kycActions';
import { fetchKycSuccess } from '@/navigation/store/slices/kycSlice';
import { createKyc, loggedInAuth } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { mockAlert, renderScreen } from '@/test/renderScreen';
import ProfileScreen from '.';

const renderProfile = () => renderScreen(<ProfileScreen />, { state: { auth: loggedInAuth() } });

describe('我的', () => {
  it('遮蔽手機號碼，實名狀態載入後才顯示', async () => {
    const { dispatched, update } = await renderProfile();
    expect(screen.getByTestId('profile-account')).toHaveTextContent('0912***678');
    expect(dispatched(fetchKycRequest.type)).toHaveLength(1);
    expect(screen.queryByText('已通過')).toBeNull();

    await update(fetchKycSuccess(createKyc('approved')));
    expect(screen.getByText('已通過')).toBeOnTheScreen();
  });

  it('可前往實名檢查', async () => {
    await renderProfile();
    await fireEvent.press(screen.getByRole('button', { name: '實名檢查' }));

    expect(navigation.navigate).toHaveBeenCalledWith('Kyc');
  });

  it('確認後才登出', async () => {
    const dialog = mockAlert();
    const { dispatched } = await renderProfile();
    await fireEvent.press(screen.getByTestId('profile-logout-button'));
    dialog.press('取消');
    expect(dispatched(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST)).toEqual([]);

    dialog.press('登出');
    expect(dispatched(AUTH_SAGA_ACTIONS.LOGOUT_REQUEST)).toEqual([logoutRequest()]);
  });
});
