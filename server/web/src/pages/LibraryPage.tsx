import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { ApiError, api } from "../api";
import { Thumb } from "../Thumb";
import {
  buildFolderTree,
  contextItems,
  directItems,
  extLabel,
  findFolder,
  formatBytes,
  formatDate,
  listQuery,
  parseSort,
  sortItems,
} from "../format";
import type { FolderNode } from "../format";
import type { Library, LibraryItem } from "../types";

function errorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "network_error") {
      return "无法连接电脑上的 PocketMedia，请确认程序仍在运行，并且手机和电脑在同一 Wi-Fi。";
    }
    if (err.status === 401) {
      return "访问已失效，请在电脑上重新扫码。";
    }
    return `加载失败（${err.code}）`;
  }
  return "加载失败，请稍后重试。";
}

export function LibraryPage() {
  const [params, setParams] = useSearchParams();
  const [query, setQuery] = useState(() => params.get("q") ?? "");
  const [sort, setSort] = useState(() => parseSort(params.get("sort")));
  const [folder, setFolder] = useState(() => params.get("dir") ?? "");

  const [library, setLibrary] = useState<Library | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async (force: boolean) => {
    setLoading(true);
    try {
      const next = await api.library(force);
      setLibrary(next);
      setError("");
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        return;
      }
      setError(errorText(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load(false);
  }, [load]);

  useEffect(() => {
    const next = new URLSearchParams();
    if (query) {
      next.set("q", query);
    }
    if (sort !== "name") {
      next.set("sort", sort);
    }
    if (folder) {
      next.set("dir", folder);
    }
    if (next.toString() !== params.toString()) {
      setParams(next, { replace: true });
    }
  }, [query, sort, folder, params, setParams]);

  const tree = useMemo(
    () => buildFolderTree(library?.items ?? []),
    [library],
  );
  const currentFolder = useMemo(
    () => findFolder(tree, folder),
    [tree, folder],
  );

  // A stale dir (folder renamed or removed) falls back to the root.
  useEffect(() => {
    if (library && folder && !currentFolder) {
      setFolder("");
    }
  }, [library, folder, currentFolder]);

  const activeFolder = currentFolder ? folder : "";
  const searching = query.trim() !== "";
  const childFolders = currentFolder ? currentFolder.children : tree.children;
  const videos = useMemo(() => {
    if (!library) {
      return [];
    }
    if (searching) {
      return contextItems(library.items, query, sort, activeFolder);
    }
    return sortItems(directItems(library.items, activeFolder), sort);
  }, [library, searching, query, sort, activeFolder]);

  const activeQuery = listQuery(query, sort, activeFolder);
  const scopeLabel = activeFolder || "全部视频";
  const parentFolder = activeFolder.includes("/")
    ? activeFolder.slice(0, activeFolder.lastIndexOf("/"))
    : "";

  const openFolder = (path: string) => {
    setFolder(path);
    setQuery("");
    window.scrollTo({ top: 0 });
  };

  return (
    <div className="page library-page">
      <header className="topbar">
        <div className="brand">
          <img className="brand-mark" src="/favicon.svg" alt="" width="40" height="40" />
          <div className="brand-text">
            <h1>PocketMedia</h1>
            <p>
              {library ? `${library.count} 个视频 · ${formatBytes(library.totalBytes)}` : "局域网视频库"}
            </p>
          </div>
        </div>
        <button
          type="button"
          className={`icon-button ${loading ? "spin" : ""}`}
          onClick={() => void load(true)}
          disabled={loading}
          aria-label="刷新视频库"
          title="刷新视频库"
        >
          <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
            <path d="M20 12a8 8 0 1 1-2.34-5.66" />
            <path d="M20 4v5h-5" />
          </svg>
        </button>
      </header>

      {library ? (
        <Breadcrumbs folder={activeFolder} onNavigate={openFolder} />
      ) : null}

      <div className="controls">
        <div className="searchbox">
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
            <circle cx="11" cy="11" r="7" />
            <path d="m20 20-3.8-3.8" />
          </svg>
          <input
            type="search"
            inputMode="search"
            value={query}
            placeholder={activeFolder ? "搜索当前文件夹及子文件夹" : "搜索文件名或文件夹"}
            aria-label="搜索视频"
            onChange={(event) => setQuery(event.target.value)}
          />
          {query ? (
            <button
              type="button"
              className="search-clear"
              onClick={() => setQuery("")}
              aria-label="清除搜索"
            >
              <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                <path d="m6 6 12 12M18 6 6 18" />
              </svg>
            </button>
          ) : null}
        </div>
        <label className="sort-wrap">
          <span className="sr-only">排序</span>
          <select
            value={sort}
            onChange={(event) => setSort(parseSort(event.target.value))}
            aria-label="排序方式"
          >
            <option value="name">名称排序</option>
            <option value="mtime">最近修改</option>
            <option value="size">文件大小</option>
          </select>
        </label>
      </div>

      {error ? (
        <div className="state-card inline-state">
          <h2>无法加载视频库</h2>
          <p>{error}</p>
          <button type="button" className="primary-button" onClick={() => void load(true)}>
            重试
          </button>
        </div>
      ) : null}

      {!error && loading && !library ? (
        <div className="loading-block">
          <span className="spinner" aria-hidden="true" />
          <span>正在读取视频库…</span>
        </div>
      ) : null}

      {!error && library ? (
        <>
          <div className="list-summary">
            {searching ? (
              <>
                <span>搜索到 {videos.length} 个视频</span>
                <span>范围：{scopeLabel}</span>
              </>
            ) : (
              <>
                <span>
                  {childFolders.length} 个文件夹 · {videos.length} 个视频
                </span>
                <span>扫描于 {formatDate(library.scannedAt)}</span>
              </>
            )}
          </div>

          {library.count === 0 ? (
            <div className="state-card inline-state">
              <h2>视频库还是空的</h2>
              <p>
                把视频放进电脑上的 <code>{library.rootName}/</code> 文件夹，再回到电脑上点“重新扫描”。
              </p>
            </div>
          ) : searching ? (
            videos.length === 0 ? (
              <div className="state-card inline-state">
                <h2>没有匹配的视频</h2>
                <p>当前搜索范围：{scopeLabel}。换个关键词，或改在全部视频中搜索。</p>
                <div className="state-actions">
                  <button
                    type="button"
                    className="secondary-button"
                    onClick={() => setQuery("")}
                  >
                    清除搜索
                  </button>
                  {activeFolder ? (
                    <button
                      type="button"
                      className="secondary-button"
                      onClick={() => {
                        setFolder("");
                        window.scrollTo({ top: 0 });
                      }}
                    >
                      在全部视频中搜索
                    </button>
                  ) : null}
                </div>
              </div>
            ) : (
              <MediaList items={videos} suffix={activeQuery} />
            )
          ) : (
            <>
              {childFolders.length > 0 ? (
                <>
                  <h2 className="section-label">文件夹</h2>
                  <FolderGrid folders={childFolders} onOpen={openFolder} />
                </>
              ) : null}

              {videos.length > 0 ? (
                <>
                  {childFolders.length > 0 ? (
                    <h2 className="section-label">视频</h2>
                  ) : null}
                  <MediaList items={videos} suffix={activeQuery} />
                </>
              ) : null}

              {activeFolder && childFolders.length > 0 && videos.length === 0 ? (
                <p className="level-hint">当前文件夹没有直接视频，请进入子文件夹。</p>
              ) : null}

              {childFolders.length === 0 && videos.length === 0 ? (
                <div className="state-card inline-state">
                  <h2>{activeFolder ? "此文件夹没有视频" : "没有视频"}</h2>
                  <p>文件可能已被移动或删除，可以刷新视频库后重试。</p>
                  {activeFolder ? (
                    <button
                      type="button"
                      className="secondary-button"
                      onClick={() => openFolder(parentFolder)}
                    >
                      返回上一级
                    </button>
                  ) : null}
                </div>
              ) : null}
            </>
          )}
        </>
      ) : null}

      <footer className="page-footer">
        <span>局域网只读播放 · 无下载</span>
        <span>PocketMedia</span>
      </footer>
    </div>
  );
}

function Breadcrumbs({
  folder,
  onNavigate,
}: {
  folder: string;
  onNavigate: (path: string) => void;
}) {
  const segments = folder ? folder.split("/").filter(Boolean) : [];
  return (
    <nav className="breadcrumbs" aria-label="文件夹路径">
      {segments.length > 0 ? (
        <button
          type="button"
          className="crumb-up"
          onClick={() => onNavigate(segments.slice(0, -1).join("/"))}
          aria-label="返回上一级"
          title="返回上一级"
        >
          <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="m15 5-7 7 7 7" />
          </svg>
        </button>
      ) : null}
      {segments.length === 0 ? (
        <span className="crumb-current" aria-current="page">
          全部视频
        </span>
      ) : (
        <button type="button" className="crumb-button" onClick={() => onNavigate("")}>
          全部视频
        </button>
      )}
      {segments.map((segment, index) => {
        const path = segments.slice(0, index + 1).join("/");
        const last = index === segments.length - 1;
        return (
          <span className="crumb-item" key={path}>
            <span className="crumb-sep" aria-hidden="true">
              /
            </span>
            {last ? (
              <span className="crumb-current" aria-current="page">
                {segment}
              </span>
            ) : (
              <button type="button" className="crumb-button" onClick={() => onNavigate(path)}>
                {segment}
              </button>
            )}
          </span>
        );
      })}
    </nav>
  );
}

function FolderGrid({
  folders,
  onOpen,
}: {
  folders: FolderNode[];
  onOpen: (path: string) => void;
}) {
  return (
    <div className="folder-grid">
      {folders.map((entry) => (
        <button
          key={entry.path}
          type="button"
          className="folder-card"
          onClick={() => onOpen(entry.path)}
          aria-label={`进入文件夹 ${entry.path}，${entry.count} 个视频`}
        >
          <span className="folder-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor">
              <path d="M3 6.5A2.5 2.5 0 0 1 5.5 4h4.1c.6 0 1.2.25 1.65.7l1.2 1.2c.2.2.45.3.72.3h5.33A2.5 2.5 0 0 1 21 8.7v8.8a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.5z" />
            </svg>
          </span>
          <span className="folder-info">
            <span className="folder-name">{entry.name}</span>
            <span className="folder-count">{entry.count} 个视频</span>
          </span>
          <svg className="folder-chevron" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="m9 6 6 6-6 6" />
          </svg>
        </button>
      ))}
    </div>
  );
}

function MediaList({ items, suffix }: { items: LibraryItem[]; suffix: string }) {
  return (
    <ul className="media-list">
      {items.map((item) => (
        <li key={item.id}>
          <Link className="media-card" to={`/watch/${item.id}${suffix}`}>
            <Thumb item={item} />
            <div className="media-body">
              <div className="media-title">{item.name}</div>
              <div className="media-folder">{item.folder || "根目录"}</div>
              <div className="media-meta">
                <span>{formatBytes(item.size)}</span>
                <span>{formatDate(item.mtime)}</span>
              </div>
              <div className="badge-row">
                <span className="badge">{extLabel(item.ext)}</span>
                {item.playable === "remux" ? (
                  <span className="badge badge-prep">首次播放需准备</span>
                ) : null}
                {item.playable === "unsupported" ? (
                  <span className="badge badge-warn">仅电脑播放</span>
                ) : null}
              </div>
            </div>
          </Link>
        </li>
      ))}
    </ul>
  );
}
