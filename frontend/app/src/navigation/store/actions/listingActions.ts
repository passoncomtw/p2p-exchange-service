import { createAction } from '@reduxjs/toolkit';
import type { TradeSide } from '@/interfaces/listing';

export const fetchListingsRequest = createAction<{ side: TradeSide; limit: number }>('listings/fetchListingsRequest');
export const fetchListingRequest = createAction<number>('listings/fetchListingRequest');
