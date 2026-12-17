interface Props {
  version?: string;
  message?: string;
  retrying: boolean;
  onRetry: () => void;
}

export function AuthExpired({ version, message, retrying, onRetry }: Props) {
  return (
    <div className="statepage">
      <div className="state-card">
        <div className="state-icon warn" aria-hidden="true">
          !
        </div>
        <h1>访问已失效</h1>
        <p>{message || "请在电脑上重新扫描二维码。"}</p>
        <p className="hint">
          二维码令牌在程序重启或“重新生成令牌”后会更新，旧链接会立即失效。
        </p>
        <button
          type="button"
          className="primary-button"
          onClick={onRetry}
          disabled={retrying}
        >
          {retrying ? "正在检查…" : "重新检查"}
        </button>
        <p className="state-footer">PocketMedia {version ? `v${version}` : ""}</p>
      </div>
    </div>
  );
}
