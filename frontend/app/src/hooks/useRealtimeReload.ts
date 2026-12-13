import * as React from 'react';
import { useFocusEffect } from '@react-navigation/native';
import { subscribeRealtimeEvents, type RealtimeEvent } from './realtimeEvents';

/**
 * 畫面在焦點上時，收到指定事件就重新載入；不在焦點的畫面回到焦點時本來就會重讀。
 * events 須為模組層級常數。
 */
export function useRealtimeReload(reload: () => void, events: readonly RealtimeEvent[]): void {
  useFocusEffect(
    React.useCallback(
      () =>
        subscribeRealtimeEvents((event) => {
          if (events.includes(event)) reload();
        }),
      [reload, events],
    ),
  );
}
