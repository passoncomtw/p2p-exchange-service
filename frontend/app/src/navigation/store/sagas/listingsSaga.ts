import { fork } from 'redux-saga/effects';
import { listingsApi } from '@/apis/listingsApi';
import type { TradeSide } from '@/interfaces/listing';
import { fetchListingRequest, fetchListingsRequest } from '../actions/listingActions';
import {
  fetchListingFailure,
  fetchListingsFailure,
  fetchListingsStart,
  fetchListingsSuccess,
  fetchListingStart,
  fetchListingSuccess,
} from '../slices/listingsSlice';
import { fetchResource, takeLatestBy } from './requestHelpers';

/** 使用者出售時要找商家的買單；未指定時後端回商家的賣單 */
const LISTING_TYPE_FILTER: Record<TradeSide, { type?: 'buy' }> = { buy: {}, sell: { type: 'buy' } };

function* fetchListingsSaga({ payload: { side, limit } }: ReturnType<typeof fetchListingsRequest>) {
  yield* fetchResource(
    {
      start: fetchListingsStart(side),
      // 後端不回總數，取滿 limit 代表可能還有更多
      success: (listings) => fetchListingsSuccess({ side, listings, hasMore: listings.length >= limit }),
      failure: (error) => fetchListingsFailure({ ...error, side }),
      context: '取得掛單失敗',
    },
    listingsApi.list,
    { ...LISTING_TYPE_FILTER[side], limit },
  );
}

function* fetchListingSaga({ payload: id }: ReturnType<typeof fetchListingRequest>) {
  yield* fetchResource(
    {
      start: fetchListingStart(id),
      success: fetchListingSuccess,
      failure: (error) => fetchListingFailure({ ...error, id }),
      context: '取得掛單失敗',
    },
    listingsApi.getById,
    id,
  );
}

export function* watchListingsSagas() {
  yield fork(
    takeLatestBy<ReturnType<typeof fetchListingsRequest>>,
    fetchListingsRequest.type,
    ({ payload }) => payload.side,
    fetchListingsSaga,
  );
  yield fork(
    takeLatestBy<ReturnType<typeof fetchListingRequest>>,
    fetchListingRequest.type,
    ({ payload: id }) => id,
    fetchListingSaga,
  );
}
