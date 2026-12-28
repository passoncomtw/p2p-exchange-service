import { combineReducers, type UnknownAction } from '@reduxjs/toolkit';
import authReducer, { logout } from './slices/authSlices';
import walletReducer from './slices/walletSlice';
import settingsReducer from './slices/settingsSlice';
import kycReducer from './slices/kycSlice';
import listingsReducer from './slices/listingsSlice';
import ordersReducer from './slices/ordersSlice';
import notificationReducer from './slices/notificationSlice';

const appReducer = combineReducers({
  auth: authReducer,
  settings: settingsReducer,
  kyc: kycReducer,
  listings: listingsReducer,
  orders: ordersReducer,
  wallet: walletReducer,
  notification: notificationReducer,
});

type AppState = ReturnType<typeof appReducer>;

/** 登出時所有 slice 回到初始狀態，避免換帳號後看到前一帳號的資料；尚未顯示的通知保留 */
const rootReducer = (state: AppState | undefined, action: UnknownAction): AppState => {
  if (state && logout.match(action)) {
    return { ...appReducer(undefined, action), notification: state.notification };
  }
  return appReducer(state, action);
};

export default rootReducer;
