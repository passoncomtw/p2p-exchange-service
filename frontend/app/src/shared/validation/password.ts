const PASSWORD_RE = /^(?=.*[A-Za-z])(?=.*\d).{8,}$/;

/** 註冊密碼：至少 8 碼，需含英文與數字 */
export const isValidPassword = (password: string) => PASSWORD_RE.test(password);
