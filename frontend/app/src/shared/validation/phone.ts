const PHONE_RE = /^(?:\+?886|0)?(9\d{8})$/;

/** 台灣手機號碼正規化為 09 開頭；非手機格式回傳 null */
export function normalizePhone(input: string): string | null {
  const match = PHONE_RE.exec(input.replace(/[\s-]/g, ''));
  return match ? `0${match[1]}` : null;
}

/** 遮蔽手機號碼中間三碼，例如 0912345678 顯示為 0912***678 */
export const maskPhone = (phone: string) => `${phone.slice(0, 4)}***${phone.slice(-3)}`;
