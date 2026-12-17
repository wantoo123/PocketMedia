import { useEffect, useRef, useState } from "react";

import { thumbUrl } from "./api";
import { extLabel, gradientFor } from "./format";
import type { LibraryItem } from "./types";

interface Props {
  item: LibraryItem;
  eager?: boolean;
  className?: string;
}

/** Lazy thumbnail with a deterministic gradient fallback. */
export function Thumb({ item, eager = false, className = "" }: Props) {
  const ref = useRef<HTMLDivElement | null>(null);
  const [visible, setVisible] = useState(eager);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (visible) {
      return;
    }
    const el = ref.current;
    if (!el) {
      return;
    }
    if (typeof IntersectionObserver === "undefined") {
      setVisible(true);
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { rootMargin: "400px 0px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [visible]);

  useEffect(() => {
    setFailed(false);
    setVisible(eager);
  }, [item.id, eager]);

  return (
    <div
      ref={ref}
      className={`thumb ${className}`.trim()}
      style={{ background: gradientFor(item.id) }}
    >
      {visible && !failed ? (
        <img
          src={thumbUrl(item)}
          alt=""
          loading={eager ? "eager" : "lazy"}
          decoding="async"
          onError={() => setFailed(true)}
        />
      ) : (
        <div className="thumb-fallback" aria-hidden="true">
          <span className="thumb-ext">{extLabel(item.ext)}</span>
        </div>
      )}
      <span className="thumb-play" aria-hidden="true">
        <svg viewBox="0 0 24 24" width="16" height="16" fill="currentColor">
          <path d="M8 5.5v13l11-6.5z" />
        </svg>
      </span>
    </div>
  );
}
