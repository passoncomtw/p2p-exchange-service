// u 旗標讓長度以字元計，emoji 算 1 個字元，與後端一致
const PASSWORD_RE = /^(?=.*[A-Za-z])(?=.*\d).{8,}$/u;
const MAX_BYTES = 72;

/** 註冊密碼：至少 8 碼、不超過 72 bytes，需含英文與數字 */
export const isValidPassword = (password: string) =>
  PASSWORD_RE.test(password) && new TextEncoder().encode(password).length <= MAX_BYTES;
