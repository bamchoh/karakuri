import { useEffect, useState } from "react";
import { FocusTrap } from "./FocusTrap";

// 確かめるダイアログ（削除・変更を捨てる前）。ネイティブの confirm（「OK / キャンセル」）の代わりに使う（#154 U20）。
// ボタンは「キャンセル」と、する操作の名前（「削除」など）。開いたときのフォーカスは「キャンセル」（Enter で消してしまわないように）。
// 使い方: if (!(await askConfirm({ message: "…を削除しますか?", confirmLabel: "削除", danger: true }))) return;
// 画面に 1 つだけ置いた ConfirmHost（App.tsx）が出す

export interface ConfirmOptions {
  title?: string; // 見出し（既定は「確認」）
  message: string;
  confirmLabel: string; // する操作のボタンの文言
  danger?: boolean; // 取り消せない操作（ボタンを危険な操作の見た目にする）
  notice?: boolean; // 知らせるだけ（「キャンセル」を出さない。showMessage が使う）
}

type Pending = ConfirmOptions & { resolve: (ok: boolean) => void };

let show: ((p: Pending) => void) | null = null;

// askConfirm は、確かめるダイアログを出し、する操作のボタンを押したら true、やめたら false で解決する
export function askConfirm(opts: ConfirmOptions): Promise<boolean> {
  return new Promise((resolve) => {
    if (!show) {
      // ConfirmHost がない（起こらないはず）。操作はしない
      console.error("ConfirmHost がありません");
      resolve(false);
      return;
    }
    show({ ...opts, resolve });
  });
}

// showMessage は、知らせるだけのダイアログ（ネイティブの alert の代わり）を出し、閉じたら解決する。
// ダイアログの中の操作の失敗は、そのダイアログの中に出す。これは、出す場所のない失敗（プロジェクトを開く・保存）に使う
export async function showMessage(title: string, message: string) {
  await askConfirm({ title, message, confirmLabel: "閉じる", notice: true });
}

export function ConfirmHost() {
  const [pending, setPending] = useState<Pending | null>(null);

  useEffect(() => {
    show = (p) =>
      setPending((prev) => {
        prev?.resolve(false);
        return p;
      });
    return () => {
      show = null;
    };
  }, []);

  const answer = (ok: boolean) => {
    pending?.resolve(ok);
    setPending(null);
  };

  // Esc は「キャンセル」。下にあるダイアログ（構造体型管理など）まで閉じないよう、先に受け取って止める
  useEffect(() => {
    if (!pending) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.stopPropagation();
      e.preventDefault();
      pending.resolve(false);
      setPending(null);
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [pending]);

  if (!pending) return null;
  return (
    <FocusTrap className="dialog-overlay confirm-overlay">
      <div
        className="dialog confirm-dialog"
        role="alertdialog"
        aria-labelledby="confirm-dialog-title"
        aria-describedby="confirm-dialog-message"
      >
        <h3 id="confirm-dialog-title">{pending.title ?? "確認"}</h3>
        <div className="dialog-content">
          <p id="confirm-dialog-message" className="confirm-message">
            {pending.message}
          </p>
        </div>
        <div className="dialog-buttons">
          {!pending.notice && (
            <button className="btn-secondary" onClick={() => answer(false)}>
              キャンセル
            </button>
          )}
          <button
            className={pending.danger ? "btn-danger" : "btn-primary"}
            onClick={() => answer(true)}
          >
            {pending.confirmLabel}
          </button>
        </div>
      </div>
    </FocusTrap>
  );
}
