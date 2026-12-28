import { fireEvent, screen } from '@testing-library/react-native';
import * as React from 'react';
import { AUTH_SAGA_ACTIONS, loginRequest, registerRequest } from '@/navigation/store/actions/authActions';
import { loginFailure, loginStart, registerSuccess } from '@/navigation/store/slices/authSlices';
import { registration } from '@/test/fixtures';
import { navigation } from '@/test/navigationMock';
import { renderScreen } from '@/test/renderScreen';
import RegisterScreen from '.';

const { phone, password } = registration;

const fill = async (values: { phone: string; password: string }) => {
  await fireEvent.changeText(screen.getByLabelText('手機號碼'), values.phone);
  await fireEvent.changeText(screen.getByLabelText('設定密碼'), values.password);
};
const agree = () => fireEvent.press(screen.getByRole('checkbox'));
const submit = () => fireEvent.press(screen.getByTestId('register-submit-button'));

describe('註冊', () => {
  it.each([
    ['手機格式錯誤', '12345', password, '請輸入 09 開頭的 10 碼手機號碼'],
    ['密碼太短', phone, 'abc123', '密碼需為 8 至 72 碼，含英文與數字'],
    ['密碼沒有數字', phone, 'abcdefgh', '密碼需為 8 至 72 碼，含英文與數字'],
  ])('%s時顯示提示且不送出', async (_case, phoneInput, passwordInput, message) => {
    const { dispatched } = await renderScreen(<RegisterScreen />);
    await fill({ phone: phoneInput, password: passwordInput });
    await agree();
    await submit();

    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(dispatched(AUTH_SAGA_ACTIONS.REGISTER_REQUEST)).toEqual([]);
  });

  it('未勾選同意時不送出，勾選後可送出', async () => {
    const { dispatched } = await renderScreen(<RegisterScreen />);
    await fill({ phone, password });
    await submit();
    expect(screen.getByRole('alert')).toHaveTextContent('請先同意服務條款與隱私權政策');
    expect(dispatched(AUTH_SAGA_ACTIONS.REGISTER_REQUEST)).toEqual([]);

    await agree();
    expect(screen.getByRole('checkbox')).toBeChecked();
    await submit();
    expect(dispatched(AUTH_SAGA_ACTIONS.REGISTER_REQUEST)).toEqual([registerRequest(registration)]);
  });

  it('省略開頭 0 的號碼以完整號碼送出', async () => {
    const { dispatched } = await renderScreen(<RegisterScreen />);
    await fill({ phone: phone.slice(1), password });
    await agree();
    await submit();

    expect(dispatched(AUTH_SAGA_ACTIONS.REGISTER_REQUEST)).toEqual([registerRequest(registration)]);
  });

  describe('送出後', () => {
    const submitValid = async () => {
      const view = await renderScreen(<RegisterScreen />);
      await fill({ phone, password });
      await agree();
      await submit();
      await view.update(loginStart());
      return view;
    };

    it('載入中不可重複送出', async () => {
      const { dispatched } = await submitValid();
      await submit();

      expect(dispatched(AUTH_SAGA_ACTIONS.REGISTER_REQUEST)).toHaveLength(1);
    });

    it('註冊成功後返回並以相同帳密登入一次', async () => {
      const { update, dispatched } = await submitValid();
      await update(registerSuccess());

      expect(navigation.goBack).toHaveBeenCalledTimes(1);
      expect(dispatched(AUTH_SAGA_ACTIONS.LOGIN_REQUEST)).toEqual([loginRequest({ account: phone, password })]);
    });

    it('註冊失敗時留在原畫面且不登入，可再次送出', async () => {
      const { update, dispatched } = await submitValid();
      await update(loginFailure({ code: 'SERVER_ERROR', message: '此號碼已註冊' }));

      expect(navigation.goBack).not.toHaveBeenCalled();
      expect(dispatched(AUTH_SAGA_ACTIONS.LOGIN_REQUEST)).toEqual([]);

      await submit();
      expect(dispatched(AUTH_SAGA_ACTIONS.REGISTER_REQUEST)).toHaveLength(2);
    });
  });
});
