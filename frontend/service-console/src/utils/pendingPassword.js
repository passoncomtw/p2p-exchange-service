// 強制改密碼頁依設計稿只有新密碼欄，後端仍要求目前密碼，故暫存剛登入用的密碼。
// 只放在模組變數：不寫入 store、localStorage、sessionStorage 或日誌，重新整理後即消失。
let pendingPassword = null

export const holdPassword = (password) => {
  pendingPassword = password
}

export const heldPassword = () => pendingPassword

export const dropPassword = () => {
  pendingPassword = null
}
