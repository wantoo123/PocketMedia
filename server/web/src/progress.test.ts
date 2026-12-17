import { beforeEach, describe, expect, it } from "vitest";

import { clearProgress, resumePosition, saveProgress } from "./progress";

class MemoryStorage {
  private map = new Map<string, string>();
  get length(): number {
    return this.map.size;
  }
  clear(): void {
    this.map.clear();
  }
  getItem(key: string): string | null {
    return this.map.get(key) ?? null;
  }
  key(index: number): string | null {
    return Array.from(this.map.keys())[index] ?? null;
  }
  removeItem(key: string): void {
    this.map.delete(key);
  }
  setItem(key: string, value: string): void {
    this.map.set(key, value);
  }
}

const storage = new MemoryStorage();
Object.defineProperty(globalThis, "window", {
  value: { localStorage: storage },
  configurable: true,
});

describe("progress", () => {
  beforeEach(() => storage.clear());

  it("does not offer very short positions", () => {
    saveProgress("a", 5, 100);
    expect(resumePosition("a", 100)).toBeNull();
  });

  it("offers a mid-video position", () => {
    saveProgress("a", 50, 100);
    expect(resumePosition("a", 100)).toBe(50);
  });

  it("does not offer positions near the end", () => {
    saveProgress("a", 96, 100);
    expect(resumePosition("a", 100)).toBeNull();
  });

  it("uses the saved duration when metadata is not available", () => {
    saveProgress("a", 20, 100);
    expect(resumePosition("a", 0)).toBe(20);
  });

  it("ignores zero and invalid positions", () => {
    saveProgress("a", 0, 100);
    saveProgress("b", Number.NaN, 100);
    expect(resumePosition("a", 100)).toBeNull();
    expect(resumePosition("b", 100)).toBeNull();
  });

  it("clears an entry", () => {
    saveProgress("a", 50, 100);
    clearProgress("a");
    expect(resumePosition("a", 100)).toBeNull();
  });
});
