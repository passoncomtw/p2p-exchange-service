import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import type { SagaErrorResult } from '@pkg/utils/sagaHelpers';
import type { ListingList, MarketListingItem, TradeSide } from '@/interfaces/listing';
import {
  emptyResource,
  toFailed,
  toLoaded,
  toLoading,
  type KeyedError,
  type Resource,
  type ResourceMap,
} from './resource';

interface ListingsState {
  /** 買賣方向分開存放，切換時不會顯示另一方向的掛單 */
  market: Record<TradeSide, Resource<ListingList>>;
  byId: ResourceMap<MarketListingItem>;
}

const initialState: ListingsState = {
  market: { buy: emptyResource(), sell: emptyResource() },
  byId: {},
};

const listingsSlice = createSlice({
  name: 'listings',
  initialState,
  reducers: {
    fetchListingsStart({ market }, { payload: side }: PayloadAction<TradeSide>) {
      market[side] = toLoading(market[side]);
    },
    fetchListingsSuccess({ market }, { payload }: PayloadAction<ListingList & { side: TradeSide }>) {
      const { side, ...list } = payload;
      market[side] = toLoaded(list);
    },
    fetchListingsFailure({ market }, { payload }: PayloadAction<SagaErrorResult & { side: TradeSide }>) {
      market[payload.side] = toFailed(market[payload.side], payload);
    },
    fetchListingStart({ byId }, { payload: id }: PayloadAction<number>) {
      byId[id] = toLoading(byId[id]);
    },
    fetchListingSuccess({ byId }, { payload }: PayloadAction<MarketListingItem>) {
      byId[payload.id] = toLoaded(payload);
    },
    fetchListingFailure({ byId }, { payload }: PayloadAction<KeyedError>) {
      byId[payload.id] = toFailed(byId[payload.id], payload);
    },
  },
});

export const {
  fetchListingsStart,
  fetchListingsSuccess,
  fetchListingsFailure,
  fetchListingStart,
  fetchListingSuccess,
  fetchListingFailure,
} = listingsSlice.actions;

export default listingsSlice.reducer;
