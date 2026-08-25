export interface ShareRecord {
  id: string;
  url?: string;
  title: string;
  objectName: string;
  isDir: boolean;
  size: number;
  hasPassword: boolean;
  password?: string;
  expiresAt?: string;
  enabled: boolean;
  accessCount: number;
  lastAccessAt?: string;
  createdAt: string;
  updatedAt: string;
  objects?: ShareObject[];
}

export interface ShareObject {
  name: string;
  isDir: boolean;
  size: number;
}

export interface ShareListResponse {
  items: ShareRecord[];
}

export interface ShareCreateResponse {
  share: ShareRecord;
  url: string;
}

export interface PublicShare {
  title: string;
  objectName: string;
  isDir: boolean;
  size: number;
  hasPassword: boolean;
  expiresAt?: string;
  isCollection: boolean;
  objectCount: number;
}

export interface PublicShareEntry {
  id: string;
  name: string;
  path: string;
  size: number;
  isDir: boolean;
  updatedAt?: string;
}

export interface PublicShareListResponse {
  share: PublicShare;
  path: string;
  items: PublicShareEntry[];
}

export interface ShareUnlockResponse {
  ticket: string;
  expiresAt: string;
}
