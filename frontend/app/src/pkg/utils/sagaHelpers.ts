import logger from '../logger';

export interface SagaErrorResult {
  code: string;
  message: string;
  statusCode?: number;
}

/** 登入已失效的請求；使用者只需看到一次過期提示，由 logoutSaga 負責 */
export const SESSION_EXPIRED_CODE = 'SESSION_EXPIRED';

const CONNECTION_MESSAGES: Record<string, string> = {
  ECONNABORTED: '連線逾時，請稍後再試',
  ETIMEDOUT: '連線逾時，請稍後再試',
  ERR_NETWORK: '網路連線失敗，請檢查網路後再試',
};

/** 顯示給使用者的訊息：後端訊息優先，其餘一律用中文提示，不露出技術訊息 */
function toUserMessage(error: any, context?: string): string {
  return (
    error.response?.data?.message ||
    CONNECTION_MESSAGES[error.code] ||
    (context ? `${context}，請稍後再試` : '發生未知錯誤')
  );
}

export function handleSagaError(
  error: unknown,
  context?: string,
  extra?: Record<string, any>
): SagaErrorResult {
  const prefix = context ? `[${context}] ` : '';

  if (error instanceof Error) {
    const axiosError = error as any;
    const statusCode = axiosError.response?.status;
    const code = axiosError.sessionExpired
      ? SESSION_EXPIRED_CODE
      : axiosError.response?.data?.code || axiosError.code || 'UNKNOWN';

    logger.error(`${prefix}${error.message}`, { code, statusCode, ...extra });

    return { code, message: toUserMessage(axiosError, context), statusCode };
  }

  logger.error(`${prefix}未知錯誤`, { error, ...extra });
  return { code: 'UNKNOWN', message: '發生未知錯誤' };
}

export interface ApiResponse<T = any> {
  success: boolean;
  message: string;
  data: T;
  code: string;
}
