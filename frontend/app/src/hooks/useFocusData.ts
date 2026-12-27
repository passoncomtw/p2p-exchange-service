import * as React from 'react';
import { useFocusEffect } from '@react-navigation/native';
import { useAppDispatch } from '@/navigation/store/hooks';
import { notifyApiFailure } from '@/navigation/store/actions/notifyApiFailure';

/** 畫面取得焦點時載入資料；失敗訊息送入通知佇列。loader 須以 useCallback 固定。 */
export function useFocusData<T>(loader: () => Promise<T>) {
  const dispatch = useAppDispatch();
  const [data, setData] = React.useState<T | null>(null);
  const [loading, setLoading] = React.useState(true);

  const latestLoad = React.useRef(0);

  const reload = React.useCallback(async () => {
    latestLoad.current += 1;
    const load = latestLoad.current;
    // 較舊的載入可能較晚回來，只採用最後一次的結果
    const isLatest = () => load === latestLoad.current;
    setLoading(true);
    try {
      const loaded = await loader();
      if (isLatest()) setData(loaded);
    } catch (error) {
      if (isLatest()) dispatch(notifyApiFailure(error, '資料載入失敗'));
    } finally {
      if (isLatest()) setLoading(false);
    }
  }, [loader, dispatch]);

  useFocusEffect(
    React.useCallback(() => {
      reload();
    }, [reload]),
  );

  return { data, loading, reload };
}
