const KEY = "pm.progress.v1";

export interface ProgressEntry {
  position: number;
  duration: number;
  updatedAt: number;
}

type Store = Record<string, ProgressEntry>;

function readStore(): Store {
  try {
    const raw = window.localStorage.getItem(KEY);
    if (!raw) {
      return {};
    }
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return {};
    }
    const store: Store = {};
    for (const [id, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (!value || typeof value !== "object") {
        continue;
      }
      const entry = value as Partial<ProgressEntry>;
      if (
        typeof entry.position === "number" &&
        Number.isFinite(entry.position) &&
        typeof entry.duration === "number" &&
        Number.isFinite(entry.duration) &&
        typeof entry.updatedAt === "number"
      ) {
        store[id] = {
          position: entry.position,
          duration: entry.duration,
          updatedAt: entry.updatedAt,
        };
      }
    }
    return store;
  } catch {
    return {};
  }
}

function writeStore(store: Store): void {
  try {
    window.localStorage.setItem(KEY, JSON.stringify(store));
  } catch {
    // Storage disabled or full; progress is a convenience only.
  }
}

/** Returns a position worth resuming, or null. */
export function resumePosition(
  id: string,
  actualDuration: number,
): number | null {
  const entry = readStore()[id];
  if (!entry) {
    return null;
  }
  const duration =
    Number.isFinite(actualDuration) && actualDuration > 0
      ? actualDuration
      : entry.duration;
  if (entry.position < 10) {
    return null;
  }
  if (duration > 0 && entry.position / duration > 0.95) {
    return null;
  }
  if (duration > 0 && entry.position >= duration - 3) {
    return null;
  }
  return entry.position;
}

export function saveProgress(
  id: string,
  position: number,
  duration: number,
): void {
  if (!Number.isFinite(position) || position <= 0) {
    return;
  }
  const store = readStore();
  store[id] = {
    position,
    duration: Number.isFinite(duration) && duration > 0 ? duration : 0,
    updatedAt: Math.floor(Date.now() / 1000),
  };
  writeStore(store);
}

export function clearProgress(id: string): void {
  const store = readStore();
  if (id in store) {
    delete store[id];
    writeStore(store);
  }
}
