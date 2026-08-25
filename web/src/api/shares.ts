import { del, get, patch, post } from './client';
import type {
  CloudRef,
  PublicShareListResponse,
  PublicShare,
  ShareCreateResponse,
  ShareListResponse,
  ShareRecord,
  ShareUnlockResponse,
} from '@/types';

export const listShares = () => get<ShareListResponse>('/shares');

export const createShare = (body: {
  title: string;
  object?: CloudRef;
  objectName?: string;
  objectSize?: number;
  objects?: Array<{
    object: CloudRef;
    objectName: string;
    objectSize: number;
  }>;
  password?: string;
  expiresAt?: string;
}) => post<ShareCreateResponse>('/shares', body);

export const updateShare = (
  id: string,
  body: { title: string; password?: string; expiresAt?: string; enabled?: boolean },
) => patch<ShareRecord>(`/shares/${encodeURIComponent(id)}`, body);

export const deleteShare = (id: string) =>
  del<void>(`/shares/${encodeURIComponent(id)}`);

export const rotateShareToken = (id: string) =>
  post<ShareCreateResponse>(`/shares/${encodeURIComponent(id)}/rotate-token`);

const publicPath = (token: string) => `/public/shares/${encodeURIComponent(token)}`;

export const fetchPublicShare = (token: string) =>
  get<PublicShare>(publicPath(token));

export const unlockPublicShare = (token: string, password: string) =>
  post<ShareUnlockResponse>(`${publicPath(token)}/unlock`, { password });

export const listPublicShareEntries = (
  token: string,
  path: string,
  ticket: string,
) =>
  get<PublicShareListResponse>(`${publicPath(token)}/entries`, {
    params: { path, ticket },
  });

export const fetchPublicShareContent = (
  token: string,
  path: string,
  ticket: string,
) => get<{ url: string }>(`${publicPath(token)}/content`, { params: { path, ticket } });
