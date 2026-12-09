const GLOBALLY_HANDLED_STATUSES = [401, 403]

// 401（登出）與 403（無權限、須改密碼）由 apis/index 的攔截器統一處理，畫面不需重複提示
export const isHandledGlobally = (error) => GLOBALLY_HANDLED_STATUSES.includes(error?.response?.status)

export const apiErrorMessage = (error, fallback) => error?.response?.data?.message || fallback
