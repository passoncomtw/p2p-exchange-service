import { createAction } from '@reduxjs/toolkit';

/** 登入後啟用推播並註冊本裝置的 token */
export const setupPushRequest = createAction('push/setupPushRequest');
