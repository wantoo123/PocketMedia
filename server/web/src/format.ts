import type { LibraryItem } from "./types";

export type SortKey = "name" | "mtime" | "size";

export interface FolderNode {
  /** Slash-separated path from the library root, "" for the root. */
  path: string;
  /** The last path segment, "" for the root. */
  name: string;
  /** Number of videos in this folder and all of its descendants. */
  count: number;
  children: FolderNode[];
}

const collator = new Intl.Collator("zh-CN", {
  numeric: true,
  sensitivity: "base",
});

export function compareNatural(a: string, b: string): number {
  const result = collator.compare(a, b);
  if (result !== 0) {
    return result;
  }
  return a < b ? -1 : a > b ? 1 : 0;
}

export function parseSort(value: string | null): SortKey {
  return value === "mtime" || value === "size" ? value : "name";
}

/** True when folder is path itself or below it. "" is the whole library. */
export function isInSubtree(folder: string, path: string): boolean {
  if (path === "") {
    return true;
  }
  return folder === path || folder.startsWith(path + "/");
}

export function itemsInSubtree(
  items: LibraryItem[],
  path: string,
): LibraryItem[] {
  return items.filter((item) => isInSubtree(item.folder, path));
}

/** Videos whose own folder is exactly path (not in subfolders). */
export function directItems(items: LibraryItem[], path: string): LibraryItem[] {
  return items.filter((item) => item.folder === path);
}

export function matchesQuery(item: LibraryItem, query: string): boolean {
  const needle = query.trim().toLowerCase();
  if (!needle) {
    return true;
  }
  return (
    item.name.toLowerCase().includes(needle) ||
    item.folder.toLowerCase().includes(needle)
  );
}

/**
 * The videos a folder view shows: with a query, matches in the whole subtree;
 * without one, only videos directly in that folder. Search is scoped to the
 * folder the user is browsing.
 */
export function contextItems(
  items: LibraryItem[],
  query: string,
  sort: SortKey,
  folder: string,
): LibraryItem[] {
  const needle = query.trim().toLowerCase();
  if (needle) {
    const inScope = itemsInSubtree(items, folder).filter(
      (item) =>
        item.name.toLowerCase().includes(needle) ||
        item.folder.toLowerCase().includes(needle),
    );
    return sortItems(inScope, sort);
  }
  return sortItems(directItems(items, folder), sort);
}

export function sortItems(items: LibraryItem[], sort: SortKey): LibraryItem[] {
  const copy = [...items];
  copy.sort((a, b) => {
    switch (sort) {
      case "mtime": {
        const diff = Date.parse(b.mtime) - Date.parse(a.mtime);
        return diff !== 0 ? diff : compareNatural(a.name, b.name);
      }
      case "size": {
        const diff = b.size - a.size;
        return diff !== 0 ? diff : compareNatural(a.name, b.name);
      }
      default:
        return compareNatural(a.name, b.name);
    }
  });
  return copy;
}

/** Builds the folder hierarchy implied by every item's folder path. */
export function buildFolderTree(items: LibraryItem[]): FolderNode {
  const root: FolderNode = {
    path: "",
    name: "",
    count: items.length,
    children: [],
  };
  const byPath = new Map<string, FolderNode>([["", root]]);
  for (const item of items) {
    if (!item.folder) {
      continue;
    }
    const segments = item.folder.split("/").filter(Boolean);
    let prefix = "";
    for (const segment of segments) {
      const path = prefix ? `${prefix}/${segment}` : segment;
      let node = byPath.get(path);
      if (!node) {
        node = { path, name: segment, count: 0, children: [] };
        byPath.set(path, node);
        const parent = byPath.get(prefix) ?? root;
        parent.children.push(node);
      }
      node.count++;
      prefix = path;
    }
  }
  const sortChildren = (node: FolderNode) => {
    node.children.sort((a, b) => compareNatural(a.name, b.name));
    for (const child of node.children) {
      sortChildren(child);
    }
  };
  sortChildren(root);
  return root;
}

export function findFolder(
  root: FolderNode,
  path: string,
): FolderNode | null {
  if (!path) {
    return root;
  }
  let current: FolderNode | undefined = root;
  for (const segment of path.split("/")) {
    current = current.children.find((child) => child.name === segment);
    if (!current) {
      return null;
    }
  }
  return current;
}

export function listQuery(query: string, sort: SortKey, folder: string): string {
  const params = new URLSearchParams();
  if (query) {
    params.set("q", query);
  }
  if (sort !== "name") {
    params.set("sort", sort);
  }
  if (folder) {
    params.set("dir", folder);
  }
  const value = params.toString();
  return value ? `?${value}` : "";
}

export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) {
    return "—";
  }
  if (n < 1024) {
    return `${Math.round(n)} B`;
  }
  const units = ["KiB", "MiB", "GiB", "TiB"];
  let value = n / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value >= 100 ? value.toFixed(0) : value.toFixed(1)} ${units[unit]}`;
}

export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) {
    return "00:00";
  }
  const total = Math.floor(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const two = (v: number) => String(v).padStart(2, "0");
  return h > 0 ? `${h}:${two(m)}:${two(s)}` : `${two(m)}:${two(s)}`;
}

export function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return "—";
  }
  return d.toLocaleString("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function extLabel(ext: string): string {
  return (ext || "?").toUpperCase();
}

export function gradientFor(id: string): string {
  let hue = 0;
  for (let i = 0; i < Math.min(id.length, 8); i++) {
    hue = (hue * 31 + id.charCodeAt(i)) % 360;
  }
  return `linear-gradient(135deg, hsl(${hue} 42% 26%), hsl(${(hue + 48) % 360} 55% 12%))`;
}
