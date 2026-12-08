import { respond } from 'src/apis/mock/client'

// 後端沒有新台幣結算的 API
export const profileApi = {
  settlement: () => respond({
    pending: '32450',
    settledThisMonth: '2421350',
    nextPayDate: '[結算日]',
    list: [
      { id: 'S20261016-01', period: '10/14 – 10/16', count: 38, amount: '1245600', payDate: '[撥款日]', status: 'pending' },
      { id: 'S20261013-01', period: '10/11 – 10/13', count: 41, amount: '1318900', payDate: '10/14', status: 'paid' },
      { id: 'S20261010-01', period: '10/08 – 10/10', count: 35, amount: '1102450', payDate: '10/11', status: 'paid' },
    ],
  }),
}
