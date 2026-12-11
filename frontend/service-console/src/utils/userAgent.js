// 順序有意義：Edge、Opera 的字串也含 Chrome，Chrome 的字串也含 Safari
const BROWSERS = [['Edge', /Edg\//], ['Opera', /OPR\//], ['Firefox', /Firefox\//], ['Chrome', /Chrome\//], ['Safari', /Safari\//]]

// 認得的瀏覽器顯示名稱，其餘原樣顯示
export const browserName = (userAgent) => BROWSERS.find(([, pattern]) => pattern.test(userAgent ?? ''))?.[0] ?? userAgent
