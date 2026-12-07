// 模擬回應：回傳複本，避免畫面直接改到模擬資料
export const respond = async (value) => structuredClone(value)
