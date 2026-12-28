import * as React from 'react';
import { useFocusEffect } from '@react-navigation/native';

/** 畫面取得焦點時重新讀取；reload 須以 useCallback 固定。 */
export function useFocusReload(reload: () => void): void {
  useFocusEffect(
    React.useCallback(() => {
      reload();
    }, [reload]),
  );
}
