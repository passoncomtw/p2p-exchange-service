import * as React from 'react';

/** 距離期限的剩餘秒數；歸零時呼叫一次 onExpire */
export function useCountdown(deadline: string | number, onExpire?: () => void) {
  const remaining = () => Math.max(0, Math.floor((new Date(deadline).getTime() - Date.now()) / 1000));
  const [seconds, setSeconds] = React.useState(remaining);
  const expireRef = React.useRef(onExpire);
  expireRef.current = onExpire;

  React.useEffect(() => {
    setSeconds(remaining());
    if (remaining() === 0) return;
    const timer = setInterval(() => {
      const next = remaining();
      setSeconds(next);
      if (next === 0) {
        clearInterval(timer);
        expireRef.current?.();
      }
    }, 1000);
    return () => clearInterval(timer);
  }, [deadline]);

  return seconds;
}
