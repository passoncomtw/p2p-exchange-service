import { configureStore, type Middleware, type UnknownAction } from '@reduxjs/toolkit';
import { act, render } from '@testing-library/react-native';
import * as React from 'react';
import { Alert } from 'react-native';
import { Provider } from 'react-redux';
import rootReducer from '@/navigation/store/rootReducer';
import { initialState, type RootState } from './fixtures';
import { route } from './navigationMock';

interface RenderOptions {
  state?: Partial<RootState>;
  params?: Record<string, unknown>;
}

/** 以真實 rootReducer 掛載畫面並記錄送出的 action；不啟動 saga，也不連線 */
export async function renderScreen(ui: React.ReactElement, { state, params }: RenderOptions = {}) {
  route.params = params;
  const actions: UnknownAction[] = [];
  const recordAction: Middleware = () => (next) => (action) => {
    actions.push(action as UnknownAction);
    return next(action);
  };
  const store = configureStore({
    reducer: rootReducer,
    preloadedState: { ...initialState, ...state },
    middleware: (getDefaultMiddleware) => getDefaultMiddleware().concat(recordAction),
  });
  await render(<Provider store={store}>{ui}</Provider>);

  return {
    /** 模擬 saga 回寫狀態 */
    update: (action: UnknownAction) =>
      act(async () => {
        store.dispatch(action);
      }),
    /** 指定類型的 action，依送出順序 */
    dispatched: (type: string) => actions.filter((action) => action.type === type),
  };
}

/** 攔截 Alert；press 相當於使用者按下最近一次對話框的按鈕 */
export function mockAlert() {
  const alert = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
  return {
    alert,
    press(label: string) {
      const buttons = alert.mock.lastCall?.[2] ?? [];
      const button = buttons.find(({ text }) => text === label);
      if (!button) throw new Error(`對話框沒有「${label}」按鈕`);
      button.onPress?.();
    },
  };
}
