import { describe, expect, it } from "vitest";

import {
  buildFolderTree,
  compareNatural,
  contextItems,
  directItems,
  findFolder,
  formatBytes,
  formatDuration,
  isInSubtree,
  itemsInSubtree,
  listQuery,
  parseSort,
  sortItems,
} from "./format";
import type { LibraryItem } from "./types";

function item(partial: Partial<LibraryItem> & { id: string }): LibraryItem {
  return {
    name: partial.id + ".mp4",
    folder: "",
    size: 1,
    mtime: "2026-12-12T10:00:00+08:00",
    ext: "mp4",
    playable: "direct",
    hasThumb: false,
    ...partial,
  };
}

function treeItems(): LibraryItem[] {
  return [
    item({ id: "root", folder: "" }),
    item({ id: "movie", folder: "Movies" }),
    item({ id: "s2", folder: "Series/Season 2" }),
    item({ id: "s10", folder: "Series/Season 10" }),
    item({ id: "extras", folder: "Series/Extras" }),
  ];
}

describe("format", () => {
  it("sorts names naturally", () => {
    const names = ["第10集", "第2集", "第1集"];
    names.sort(compareNatural);
    expect(names).toEqual(["第1集", "第2集", "第10集"]);
  });

  it("formats bytes", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1024)).toBe("1.0 KiB");
    expect(formatBytes(1536)).toBe("1.5 KiB");
    expect(formatBytes(5 * 1024 * 1024 * 1024)).toBe("5.0 GiB");
  });

  it("formats durations", () => {
    expect(formatDuration(0)).toBe("00:00");
    expect(formatDuration(75)).toBe("01:15");
    expect(formatDuration(3725)).toBe("1:02:05");
  });

  it("parses sort keys", () => {
    expect(parseSort("mtime")).toBe("mtime");
    expect(parseSort("size")).toBe("size");
    expect(parseSort("bogus")).toBe("name");
    expect(parseSort(null)).toBe("name");
  });

  it("builds a folder hierarchy with recursive counts", () => {
    const tree = buildFolderTree(treeItems());
    expect(tree.count).toBe(5);
    expect(tree.children.map((node) => node.name)).toEqual(["Movies", "Series"]);
    const series = findFolder(tree, "Series");
    expect(series?.count).toBe(3);
    expect(series?.children.map((node) => node.name)).toEqual([
      "Extras",
      "Season 2",
      "Season 10",
    ]);
    expect(findFolder(tree, "")).toBe(tree);
    expect(findFolder(tree, "Missing")).toBeNull();
  });

  it("separates direct videos from subtree videos", () => {
    const items = treeItems();
    expect(directItems(items, "").map((i) => i.id)).toEqual(["root"]);
    expect(directItems(items, "Series")).toEqual([]);
    expect(itemsInSubtree(items, "Series").map((i) => i.id).sort()).toEqual([
      "extras",
      "s10",
      "s2",
    ]);
    expect(isInSubtree("Series/Season 2", "Series")).toBe(true);
    expect(isInSubtree("Series", "Series/Season 2")).toBe(false);
    expect(isInSubtree("Anything", "")).toBe(true);
  });

  it("shows direct videos in a folder, or subtree matches when searching", () => {
    const items = treeItems();
    expect(contextItems(items, "", "name", "").map((i) => i.id)).toEqual(["root"]);
    expect(contextItems(items, "", "name", "Series")).toEqual([]);
    expect(contextItems(items, "", "name", "Series/Season 2").map((i) => i.id)).toEqual(["s2"]);
    expect(contextItems(items, "season", "name", "").map((i) => i.id)).toEqual([
      "s2",
      "s10",
    ]);
    expect(contextItems(items, "extras", "name", "Series").map((i) => i.id)).toEqual([
      "extras",
    ]);
    expect(contextItems(items, "extras", "name", "Movies")).toEqual([]);
  });

  it("sorts by size and mtime", () => {
    const items = [
      item({ id: "a", size: 5, mtime: "2026-12-12T10:00:00+08:00" }),
      item({ id: "b", size: 9, mtime: "2026-12-11T10:00:00+08:00" }),
      item({ id: "c", size: 1, mtime: "2026-12-13T10:00:00+08:00" }),
    ];
    expect(sortItems(items, "size").map((i) => i.id)).toEqual(["b", "a", "c"]);
    expect(sortItems(items, "mtime").map((i) => i.id)).toEqual(["c", "a", "b"]);
  });

  it("builds a query string", () => {
    expect(listQuery("", "name", "")).toBe("");
    expect(listQuery("星际", "size", "电影")).toBe(
      "?q=%E6%98%9F%E9%99%85&sort=size&dir=%E7%94%B5%E5%BD%B1",
    );
  });
});
