import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { AUTH_SAGA_ACTIONS, loginRequest } from '@/navigation/store/actions/authActions';
import { loginStart } from '@/navigation/store/slices/authSlices';
import { credentials } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { renderScreen } from '@/test/renderScreen';
import V1LoginScreen from '.';

const fill = async (account: string, password: string) => {
  await fireEvent.changeText(screen.getByLabelText('帳號'), account);
  await fireEvent.changeText(screen.getByLabelText('密碼'), password);
};
const submit = () => fireEvent.press(screen.getByTestId('login-submit-button'));

describe('登入', () => {
  it.each([
    ['帳號空白', '  ', 'test1234', '請輸入帳號'],
    ['密碼空白', '0912345678', '', '請輸入密碼'],
  ])('%s時顯示提示且不送出，重新輸入後提示消失', async (_case, account, password, message) => {
    const { dispatched } = await renderScreen(<V1LoginScreen />);
    await fill(account, password);
    await submit();

    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(dispatched(AUTH_SAGA_ACTIONS.LOGIN_REQUEST)).toEqual([]);

    await fill(credentials.account, credentials.password);
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('送出去除前後空白的帳號與原樣的密碼', async () => {
    const { dispatched } = await renderScreen(<V1LoginScreen />);
    await fill(` ${credentials.account} `, ' pass 1234 ');
    await submit();

    expect(dispatched(AUTH_SAGA_ACTIONS.LOGIN_REQUEST)).toEqual([
      loginRequest({ account: credentials.account, password: ' pass 1234 ' }),
    ]);
  });

  it('載入中不可重複送出', async () => {
    const { update, dispatched } = await renderScreen(<V1LoginScreen />);
    await fill(credentials.account, credentials.password);
    await update(loginStart());
    await submit();

    expect(dispatched(AUTH_SAGA_ACTIONS.LOGIN_REQUEST)).toEqual([]);
  });

  it('可前往註冊', async () => {
    await renderScreen(<V1LoginScreen />);
    await fireEvent.press(screen.getByRole('button', { name: '用手機號碼註冊' }));

    expect(navigation.navigate).toHaveBeenCalledWith('Register');
  });
});
