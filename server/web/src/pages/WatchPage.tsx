import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";

import { ApiError, api } from "../api";
import { Player } from "../Player";
import {
  contextItems,
  extLabel,
  formatBytes,
  formatDate,
  formatDuration,
  itemsInSubtree,
  listQuery,
  parseSort,
  sortItems,
} from "../format";
import type { Library, LibraryItem, Playback } from "../types";

type Phase =
  | "loading"
  | "idle"
  | "preparing"
  | "ready"
  | "unsupported"
  | "failed"
  | "error";

function describeError(err: unknown): string {
  if (err instanceof ApiError) {
    switch (err.code) {
      case "network_error":
        return "无法连接电脑上的 PocketMedia，请确认程序仍在运行，并且手机和电脑在同一 Wi-Fi。";
      case "media_not_found":
        return "视频不存在，可能已被移动或删除。请返回列表刷新。";
      case "stream_limit":
        return "同时播放的设备过多，请稍后再试。";
      case "session_expired":
        return "访问已失效，请在电脑上重新扫码。";
      default:
        return `请求失败（${err.code}）`;
    }
  }
  return "发生未知错误，请返回列表重试。";
}

function unsupportedReason(reason?: string): string {
  switch (reason) {
    case "codec_unsupported":
      return "视频编码（如 HEVC、AV1、AC-3）无法在手机浏览器直接播放。";
    case "container_unsupported":
      return "此容器格式（如 AVI、WMV、FLV）不在支持范围内。";
    case "probe_failed":
      return "无法读取视频编码信息，已停止处理。";
    case "no_ffmpeg":
      return "电脑端缺少 ffmpeg，无法把 MKV/TS 准备为 MP4。";
    case "remux_disabled":
      return "电脑端已关闭 MKV/TS 准备功能。";
    default:
      return "此格式无法在手机浏览器播放。";
  }
}

function failedReason(reason?: string): string {
  switch (reason) {
    case "disk_full":
      return "磁盘空间不足，无法准备播放缓存。请在电脑上清理空间后重试。";
    case "cache_too_small":
    case "cache_full":
      return "缓存空间不足，无法准备播放缓存。请在电脑上清理 data/cache 后重试。";
    case "timeout":
      return "准备超时，请在电脑上直接打开原文件。";
    case "output_too_large":
      return "生成的缓存异常过大，已停止处理。请在电脑上打开原文件。";
    case "cancelled":
      return "准备被中断。";
    default:
      return "准备播放缓存失败，请在电脑上打开原文件。";
  }
}

export function WatchPage() {
  const { id = "" } = useParams();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const query = params.get("q") ?? "";
  const sort = parseSort(params.get("sort"));
  const folder = params.get("dir") ?? "";
  const navQuery = listQuery(query, sort, folder);

  const [library, setLibrary] = useState<Library | null>(null);
  const [item, setItem] = useState<LibraryItem | null>(null);
  const [playback, setPlayback] = useState<Playback | null>(null);
  const [phase, setPhase] = useState<Phase>("loading");
  const [message, setMessage] = useState("");
  const preparedRef = useRef(false);

  const applyPlayback = useCallback((pb: Playback) => {
    setPlayback(pb);
    if (pb.mode === "direct") {
      setPhase("ready");
      return;
    }
    if (pb.mode === "unsupported") {
      setPhase("unsupported");
      return;
    }
    switch (pb.status) {
      case "ready":
        setPhase("ready");
        break;
      case "preparing":
        setPhase("preparing");
        break;
      case "failed":
        setPhase("failed");
        setMessage(failedReason(pb.reason));
        break;
      default:
        setPhase("idle");
        break;
    }
  }, []);

  const refreshPlayback = useCallback(async () => {
    const pb = await api.playback(id);
    applyPlayback(pb);
    return pb;
  }, [id, applyPlayback]);

  useEffect(() => {
    let cancelled = false;
    preparedRef.current = false;
    setPhase("loading");
    setItem(null);
    setLibrary(null);
    setPlayback(null);
    setMessage("");
    window.scrollTo({ top: 0 });
    void (async () => {
      try {
        const [lib, pb] = await Promise.all([api.library(), api.playback(id)]);
        if (cancelled) {
          return;
        }
        setLibrary(lib);
        const found = lib.items.find((candidate) => candidate.id === id) ?? null;
        setItem(found);
        if (!found) {
          setPhase("error");
          setMessage("视频不存在，可能已被移动或删除。请返回列表刷新。");
          return;
        }
        applyPlayback(pb);
      } catch (err) {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          return;
        }
        setPhase("error");
        setMessage(describeError(err));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [id, applyPlayback]);

  useEffect(() => {
    if (phase !== "idle" || preparedRef.current) {
      return;
    }
    preparedRef.current = true;
    let cancelled = false;
    void (async () => {
      try {
        const result = await api.prepare(id);
        if (cancelled) {
          return;
        }
        if (result.status === "ready") {
          await refreshPlayback();
        } else {
          setPhase("preparing");
        }
      } catch (err) {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 409) {
          try {
            await refreshPlayback();
          } catch (refreshErr) {
            if (refreshErr instanceof ApiError && refreshErr.status === 401) {
              return;
            }
            setPhase("failed");
            setMessage(failedReason(err.reason));
          }
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          return;
        }
        setPhase("error");
        setMessage(describeError(err));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [phase, id, refreshPlayback]);

  useEffect(() => {
    if (phase !== "preparing") {
      return;
    }
    let cancelled = false;
    let timer = 0;
    const tick = async () => {
      try {
        const pb = await api.playback(id);
        if (cancelled) {
          return;
        }
        applyPlayback(pb);
        if (pb.mode === "remux" && pb.status === "preparing") {
          timer = window.setTimeout(tick, 1000);
        }
      } catch (err) {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 404) {
          setPhase("error");
          setMessage("视频不存在，可能已被移动或删除。请返回列表刷新。");
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          return;
        }
        timer = window.setTimeout(tick, 2000);
      }
    };
    timer = window.setTimeout(tick, 700);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [phase, id, applyPlayback]);

  const ordered = useMemo(() => {
    if (!library) {
      return [];
    }
    // Without a search, the visible list is the folder's direct videos.
    // With one, it is every match below the current folder.
    const context = contextItems(library.items, query, sort, folder);
    if (context.some((candidate) => candidate.id === id)) {
      return context;
    }
    // A deep link or a filter mismatch: keep prev/next useful within the
    // folder subtree, then across the whole library.
    const subtree = sortItems(itemsInSubtree(library.items, folder), sort);
    if (subtree.some((candidate) => candidate.id === id)) {
      return subtree;
    }
    return sortItems(library.items, "name");
  }, [library, query, sort, folder, id]);

  const index = ordered.findIndex((candidate) => candidate.id === id);
  const prev = index > 0 ? ordered[index - 1] : null;
  const next = index >= 0 && index < ordered.length - 1 ? ordered[index + 1] : null;

  const go = (target: LibraryItem) => {
    navigate(`/watch/${target.id}${navQuery}`);
  };
  const goBack = () => {
    navigate(`/${navQuery}`);
  };

  if (phase === "loading" && !item) {
    return (
      <div className="statepage">
        <div className="state-card">
          <span className="spinner" aria-hidden="true" />
          <h1>正在打开视频…</h1>
        </div>
      </div>
    );
  }

  if (phase === "error" && !item) {
    return (
      <div className="statepage">
        <div className="state-card">
          <div className="state-icon" aria-hidden="true">
            !
          </div>
          <h1>无法打开视频</h1>
          <p>{message}</p>
          <button type="button" className="primary-button" onClick={goBack}>
            返回列表
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="watch-page">
      <header className="watchbar">
        <button type="button" className="icon-button" onClick={goBack} aria-label="返回视频列表">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="m15 5-7 7 7 7" />
          </svg>
        </button>
        <div className="watch-title">
          <strong>{item?.name ?? "视频"}</strong>
          <span>{item?.folder || (item ? "根目录" : "")}</span>
        </div>
        <button
          type="button"
          className="icon-button"
          disabled={!prev}
          onClick={() => prev && go(prev)}
          aria-label="上一个视频"
          title={prev ? `上一个：${prev.name}` : "已经是第一个"}
        >
          <svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor">
            <path d="M6 5h2v14H6zM19 5v14l-9-7z" />
          </svg>
        </button>
        <button
          type="button"
          className="icon-button"
          disabled={!next}
          onClick={() => next && go(next)}
          aria-label="下一个视频"
          title={next ? `下一个：${next.name}` : "已经是最后一个"}
        >
          <svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor">
            <path d="M16 5h2v14h-2zM5 5l9 7-9 7z" />
          </svg>
        </button>
      </header>

      <div className="watch-content">
        {phase === "ready" && item && playback?.url ? (
          <Player key={`${item.id}:${playback.url}`} item={item} playback={playback} />
        ) : null}

        {phase === "idle" || phase === "preparing" ? (
          <PreparingPanel item={item} playback={playback} />
        ) : null}

        {phase === "unsupported" && item ? (
          <NoticePanel
            title="此格式无法在手机浏览器播放"
            body={unsupportedReason(playback?.reason)}
            hint="请在电脑上打开原文件。PocketMedia 不提供下载。"
            item={item}
            onBack={goBack}
          />
        ) : null}

        {phase === "failed" && item ? (
          <NoticePanel
            title="无法准备播放"
            body={message || failedReason(playback?.reason)}
            hint="请在电脑上打开原文件，或清理缓存后重试。"
            item={item}
            onBack={goBack}
          />
        ) : null}

        {phase === "error" && item ? (
          <NoticePanel
            title="无法播放"
            body={message}
            hint="请返回列表刷新后重试。"
            item={item}
            onBack={goBack}
          />
        ) : null}

        {phase === "ready" && item && !playback?.url ? (
          <NoticePanel
            title="无法获取播放地址"
            body="播放信息不完整，请返回列表重试。"
            hint="如果问题持续，请在电脑上重新扫描二维码。"
            item={item}
            onBack={goBack}
          />
        ) : null}

        {item ? (
          <section className="watch-meta">
            <div className="meta-grid">
              <div>
                <span>文件夹</span>
                <strong>{item.folder || "根目录"}</strong>
              </div>
              <div>
                <span>大小</span>
                <strong>{formatBytes(item.size)}</strong>
              </div>
              <div>
                <span>格式</span>
                <strong>{extLabel(item.ext)}</strong>
              </div>
              <div>
                <span>修改时间</span>
                <strong>{formatDate(item.mtime)}</strong>
              </div>
            </div>
            <div className="watch-nav">
              <button
                type="button"
                className="secondary-button nav-button"
                disabled={!prev}
                onClick={() => prev && go(prev)}
              >
                <span className="nav-dir">上一个</span>
                <span className="nav-name">{prev ? prev.name : "已经是第一个"}</span>
              </button>
              <button
                type="button"
                className="secondary-button nav-button"
                disabled={!next}
                onClick={() => next && go(next)}
              >
                <span className="nav-dir">下一个</span>
                <span className="nav-name">{next ? next.name : "已经是最后一个"}</span>
              </button>
            </div>
          </section>
        ) : null}
      </div>
    </div>
  );
}

function PreparingPanel({
  item,
  playback,
}: {
  item: LibraryItem | null;
  playback: Playback | null;
}) {
  const progress = playback?.progress;
  const eta = playback?.etaSeconds;
  return (
    <section className="state-card panel-card" aria-live="polite">
      <span className="spinner" aria-hidden="true" />
      <h1>正在准备播放</h1>
      <p>画质不变，只是把容器转换为手机浏览器支持的 MP4。首次播放需要一点时间，完成后会缓存。</p>
      {typeof progress === "number" ? (
        <>
          <div className="progress-track" aria-hidden="true">
            <div className="progress-fill" style={{ width: `${Math.round(progress * 100)}%` }} />
          </div>
          <div className="progress-label">
            <span>{Math.round(progress * 100)}%</span>
            <span>
              {typeof eta === "number" && eta > 0
                ? `预计还需 ${formatDuration(eta)}`
                : "正在处理…"}
            </span>
          </div>
        </>
      ) : (
        <div className="progress-track indeterminate" aria-hidden="true">
          <div className="progress-slide" />
        </div>
      )}
      {item ? <p className="panel-file">{item.name}</p> : null}
    </section>
  );
}

function NoticePanel({
  title,
  body,
  hint,
  item,
  onBack,
}: {
  title: string;
  body: string;
  hint: string;
  item: LibraryItem;
  onBack: () => void;
}) {
  return (
    <section className="state-card panel-card">
      <div className="state-icon warn" aria-hidden="true">
        !
      </div>
      <h1>{title}</h1>
      <p>{body}</p>
      <div className="notice-file">
        <strong>{item.name}</strong>
        <span>{item.folder || "根目录"}</span>
      </div>
      <p className="hint">{hint}</p>
      <button type="button" className="primary-button" onClick={onBack}>
        返回列表
      </button>
    </section>
  );
}
