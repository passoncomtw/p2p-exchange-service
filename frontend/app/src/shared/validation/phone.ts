const PHONE_RE = /^(?:\+?886|0)?(9\d{8})$/;

/** 台灣手機號碼正規化為 09 開頭；非手機格式回傳 null */
export function normalizePhone(input: string): string | null {
  const match = PHONE_RE.exec(input.replace(/[\s-]/g, ''));
  return match ? `0${match[1]}` : null;
}

const VISIBLE_HEAD = 4;
const VISIBLE_TAIL = 3;

/** 遮蔽手機號碼中間三碼，例如 0912345678 顯示為 0912***678；遮蔽後仍會露出全部內容的短帳號名則整個遮蔽 */
export const maskPhone = (phone: string) =>
  phone.length <= VISIBLE_HEAD + VISIBLE_TAIL
    ? '***'
    : `${phone.slice(0, VISIBLE_HEAD)}***${phone.slice(-VISIBLE_TAIL)}`;
