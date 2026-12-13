import server from './index'

export const fundCollectionApi = {
  trigger: () => server.post('/backend/fund-collection/trigger').then((r) => r.data.data),
  list: (params) => server.get('/backend/fund-collection', { params }).then((r) => r.data.data),
  get: (id) => server.get(`/backend/fund-collection/${id}`).then((r) => r.data.data),
}
