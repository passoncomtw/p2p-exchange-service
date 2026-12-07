const pad = (n: number) => String(n).padStart(2, '0');

export function formatShortTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getMonth() + 1}/${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export const formatCountdown = (seconds: number) =>
  `${pad(Math.floor(seconds / 60))}:${pad(seconds % 60)}`;

const PHONE_RE = /^(?:\+?886|0)?(9\d{8})$/;

/** 台灣手機號碼正規化為 09 開頭；非手機格式回傳 null */
export function normalizePhone(input: string): string | null {
  const match = PHONE_RE.exec(input.replace(/[\s-]/g, ''));
  return match ? `0${match[1]}` : null;
}

export const maskPhone = (phone: string) => `${phone.slice(0, 4)}***${phone.slice(-3)}`;
