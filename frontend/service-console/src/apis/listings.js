import server from './index'

export const listingsApi = {
  list: (params) => server.get('/backend/listings', { params }).then((r) => r.data.data),
}
