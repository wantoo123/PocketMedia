import { useCallback, useEffect, useState } from "react";
import { Navigate, Route, Routes } from "react-router-dom";

import { ApiError, api } from "./api";
import { AuthExpired } from "./pages/AuthExpired";
import { LibraryPage } from "./pages/LibraryPage";
import { WatchPage } from "./pages/WatchPage";

type AuthState =
  | { state: "loading" }
  | { state: "ok"; version: string }
  | { state: "denied"; version?: string; message?: string };

export default function App() {
  const [auth, setAuth] = useState<AuthState>({ state: "loading" });
  const [retrying, setRetrying] = useState(false);

  const check = useCallback(async () => {
    setRetrying(true);
    try {
      const status = await api.status();
      if (status.authorized) {
        setAuth({ state: "ok", version: status.version });
      } else {
        setAuth({ state: "denied", version: status.version });
      }
    } catch (err) {
      const message =
        err instanceof ApiError && err.code === "network_error"
          ? "无法连接电脑上的 PocketMedia，请确认程序仍在运行，并且手机和电脑在同一 Wi-Fi。"
          : "无法连接到电脑上的 PocketMedia。";
      setAuth({ state: "denied", message });
    } finally {
      setRetrying(false);
    }
  }, []);

  useEffect(() => {
    void check();
  }, [check]);

  useEffect(() => {
    const onUnauthorized = () => {
      setAuth((current) =>
        current.state === "denied" ? current : { state: "denied", version: current.state === "ok" ? current.version : undefined },
      );
    };
    window.addEventListener("pm:unauthorized", onUnauthorized);
    return () => window.removeEventListener("pm:unauthorized", onUnauthorized);
  }, []);

  useEffect(() => {
    const url = new URL(window.location.href);
    if (!url.searchParams.has("t")) {
      return;
    }
    url.searchParams.delete("t");
    const qs = url.searchParams.toString();
    window.history.replaceState(null, "", url.pathname + (qs ? `?${qs}` : "") + url.hash);
  }, []);

  if (auth.state === "loading") {
    return (
      <div className="statepage">
        <div className="state-card">
          <img className="splash-mark" src="/favicon.svg" alt="" width="72" height="72" />
          <h1>PocketMedia</h1>
          <div className="loading-inline">
            <span className="spinner" aria-hidden="true" />
            <span>正在连接…</span>
          </div>
        </div>
      </div>
    );
  }

  if (auth.state === "denied") {
    return (
      <AuthExpired
        version={auth.version}
        message={auth.message}
        retrying={retrying}
        onRetry={() => void check()}
      />
    );
  }

  return (
    <Routes>
      <Route path="/" element={<LibraryPage />} />
      <Route path="/watch/:id" element={<WatchPage />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
