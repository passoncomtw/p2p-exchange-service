import { combineReducers } from '@reduxjs/toolkit';
import authReducer from './slices/authSlices';
import walletReducer from './slices/walletSlice';
import notificationReducer from './slices/notificationSlice';

const rootReducer = combineReducers({
  auth: authReducer,
  wallet: walletReducer,
  notification: notificationReducer,
});

export default rootReducer;
