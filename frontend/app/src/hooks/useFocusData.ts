import * as React from 'react';
import { useFocusEffect } from '@react-navigation/native';
import { useAppDispatch } from '@/navigation/store/hooks';
import { pushNotification } from '@/navigation/store/slices/notificationSlice';

/** 畫面取得焦點時載入資料；失敗訊息送入通知佇列。loader 須以 useCallback 固定。 */
export function useFocusData<T>(loader: () => Promise<T>) {
  const dispatch = useAppDispatch();
  const [data, setData] = React.useState<T | null>(null);
  const [loading, setLoading] = React.useState(true);

  const reload = React.useCallback(async () => {
    setLoading(true);
    try {
      setData(await loader());
    } catch (error: any) {
      const message = error?.response?.data?.message || '資料載入失敗，請稍後再試';
      dispatch(pushNotification({ type: 'error', message }));
    } finally {
      setLoading(false);
    }
  }, [loader, dispatch]);

  useFocusEffect(
    React.useCallback(() => {
      reload();
    }, [reload]),
  );

  return { data, loading, reload };
}
