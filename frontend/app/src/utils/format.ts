const pad = (n: number) => String(n).padStart(2, '0');

export function formatShortTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getMonth() + 1}/${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export const formatCountdown = (seconds: number) =>
  `${pad(Math.floor(seconds / 60))}:${pad(seconds % 60)}`;
