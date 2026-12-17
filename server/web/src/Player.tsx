import Artplayer from "artplayer";
import { useEffect, useRef, useState } from "react";

import { api, thumbUrl } from "./api";
import { formatDuration } from "./format";
import { clearProgress, resumePosition, saveProgress } from "./progress";
import type { LibraryItem, Playback } from "./types";

interface Props {
  item: LibraryItem;
  playback: Playback;
}

export function Player({ item, playback }: Props) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const artRef = useRef<Artplayer | null>(null);
  const [failed, setFailed] = useState(false);
  const [resumeAt, setResumeAt] = useState<number | null>(null);
  const toastTimer = useRef<number | null>(null);

  useEffect(() => {
    const container = containerRef.current;
    const url = playback.url;
    if (!container || !url) {
      return;
    }
    setFailed(false);
    setResumeAt(null);
    if (toastTimer.current !== null) {
      window.clearTimeout(toastTimer.current);
      toastTimer.current = null;
    }

    let art: Artplayer;
    try {
      art = new Artplayer({
        container,
        url,
        type: playback.type ?? (item.ext === "webm" ? "webm" : "mp4"),
        poster: thumbUrl(item),
        lang: "zh-cn",
        theme: "#4D6BFE",
        playsInline: true,
        fullscreen: true,
        fullscreenWeb: true,
        setting: true,
        playbackRate: true,
        subtitleOffset: false,
        miniProgressBar: true,
        gesture: true,
        lock: true,
        fastForward: true,
        autoOrientation: true,
        airplay: false,
        pip: false,
        mutex: true,
        autoPlayback: false,
        autoMini: false,
        hotkey: true,
        volume: 1,
        moreVideoAttr: { preload: "metadata" },
      });
    } catch {
      setFailed(true);
      return;
    }
    artRef.current = art;

    // Fullscreen-safe ±15 s buttons inside ArtPlayer's layer stack, so they
    // remain visible in both native and web fullscreen.
    const skipIcon = (back: boolean) =>
      back
        ? '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 14 4 9l5-5"/><path d="M4 9h9a7 7 0 0 1 7 7"/></svg>'
        : '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 14 5-5-5-5"/><path d="M20 9h-9a7 7 0 0 0-7 7"/></svg>';
    const addSkipLayer = (direction: "back" | "forward") => {
      const label = direction === "back" ? "后退 15 秒" : "前进 15 秒";
      const style: Partial<CSSStyleDeclaration> = {
        position: "absolute",
        top: "50%",
        transform: "translateY(-50%)",
      };
      if (direction === "back") {
        style.left = "12px";
      } else {
        style.right = "12px";
      }
      art.layers.add({
        name: `pm-skip-${direction}`,
        index: direction === "back" ? 10 : 20,
        style,
        html: `<button type="button" class="pm-skip" aria-label="${label}" title="${label}">${skipIcon(direction === "back")}<span>15</span></button>`,
        mounted: (element) => {
          element.addEventListener("click", (event) => {
            event.preventDefault();
            event.stopPropagation();
            if (direction === "back") {
              art.backward = 15;
            } else {
              art.forward = 15;
            }
          });
        },
      });
    };
    addSkipLayer("back");
    addSkipLayer("forward");
    art.layers.show = true;

    let lastSaved = 0;
    let resumeApplied = false;
    let ended = false;

    const save = () => {
      if (ended) {
        return;
      }
      if (Number.isFinite(art.duration) && art.duration > 0 && art.currentTime > 0) {
        saveProgress(item.id, art.currentTime, art.duration);
        lastSaved = Date.now();
      }
    };

    const onTimeUpdate = () => {
      if (Date.now() - lastSaved >= 5000) {
        save();
      }
    };
    const onPause = () => save();

    const applyResume = () => {
      if (resumeApplied || ended) {
        return;
      }
      if (!Number.isFinite(art.duration) || art.duration <= 0) {
        return;
      }
      resumeApplied = true;
      const position = resumePosition(item.id, art.duration);
      if (position === null || position >= art.duration - 1) {
        return;
      }
      art.currentTime = position;
      setResumeAt(position);
      if (toastTimer.current !== null) {
        window.clearTimeout(toastTimer.current);
      }
      toastTimer.current = window.setTimeout(() => {
        setResumeAt(null);
        toastTimer.current = null;
      }, 8000);
    };

    const onEnded = () => {
      ended = true;
      clearProgress(item.id);
      setResumeAt(null);
    };
    const onError = () => {
      setFailed(true);
      // A session that expired while playing makes the video request 401;
      // the App then shows the "scan again" screen instead of only an error.
      void api
        .status()
        .then((status) => {
          if (!status.authorized) {
            window.dispatchEvent(new Event("pm:unauthorized"));
          }
        })
        .catch(() => {});
    };
    const onPageHide = () => save();
    const onVisibility = () => {
      if (document.visibilityState === "hidden") {
        save();
      }
    };

    art.on("video:timeupdate", onTimeUpdate);
    art.on("video:pause", onPause);
    art.on("video:ended", onEnded);
    art.on("video:error", onError);
    art.on("video:loadedmetadata", applyResume);
    window.addEventListener("pagehide", onPageHide);
    document.addEventListener("visibilitychange", onVisibility);
    const resumeProbe = window.setTimeout(applyResume, 800);

    return () => {
      window.clearTimeout(resumeProbe);
      if (toastTimer.current !== null) {
        window.clearTimeout(toastTimer.current);
        toastTimer.current = null;
      }
      window.removeEventListener("pagehide", onPageHide);
      document.removeEventListener("visibilitychange", onVisibility);
      save();
      artRef.current = null;
      art.destroy(false);
    };
  }, [item, playback.url, playback.type]);

  const restart = () => {
    clearProgress(item.id);
    const art = artRef.current;
    if (art) {
      art.currentTime = 0;
      void art.play().catch(() => {
        // Autoplay restrictions leave the player paused; the user can press play.
      });
    }
    setResumeAt(null);
    if (toastTimer.current !== null) {
      window.clearTimeout(toastTimer.current);
      toastTimer.current = null;
    }
  };

  return (
    <div className="player-shell">
      <div ref={containerRef} className="art-container" />
      {failed ? (
        <div className="player-error" role="alert">
          <div>
            <strong>无法播放</strong>
            <p>此视频可能使用了手机浏览器不支持的编码。请在电脑上打开原文件。</p>
            <p className="player-error-name">{item.name}</p>
          </div>
        </div>
      ) : null}
      {resumeAt !== null && !failed ? (
        <div className="player-toast" role="status">
          <span>已从 {formatDuration(resumeAt)} 继续播放</span>
          <button type="button" onClick={restart}>
            从头播放
          </button>
        </div>
      ) : null}
    </div>
  );
}
