export type Playable = "direct" | "remux" | "unsupported";
export type PlaybackMode = "direct" | "remux" | "unsupported";
export type PlaybackStatus = "ready" | "idle" | "preparing" | "failed";

export interface FolderCount {
  path: string;
  count: number;
}

export interface LibraryItem {
  id: string;
  name: string;
  folder: string;
  size: number;
  mtime: string;
  ext: string;
  playable: Playable;
  hasThumb: boolean;
}

export interface Library {
  scanId: number;
  scannedAt: string;
  rootName: string;
  count: number;
  totalBytes: number;
  folders: FolderCount[];
  items: LibraryItem[];
}

export interface Playback {
  mode: PlaybackMode;
  status: PlaybackStatus;
  progress?: number;
  etaSeconds?: number;
  url?: string;
  type?: "mp4" | "webm" | string;
  reason?: string;
}

export interface AuthStatus {
  authorized: boolean;
  version: string;
}

export interface PrepareResponse {
  status: "ready" | "preparing";
  mode?: "remux";
}
