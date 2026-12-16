// 一覧の行など、ボタンではない要素をキーボードで選べるようにする

// キーの種類だけを見る（React のイベントでも DOM のイベントでも渡せるように、必要なものだけ）
interface KeyLike {
  key: string;
  target: unknown;
  currentTarget: unknown;
  preventDefault: () => void;
}

// Enter か Space で onActivate を呼ぶ。行の中のボタン（開始・停止など）で押したキーは、行の選択にしない
export function activateOnKey(onActivate: () => void) {
  return (e: KeyLike) => {
    if (e.target !== e.currentTarget) return;
    if (e.key !== "Enter" && e.key !== " ") return;
    e.preventDefault();
    onActivate();
  };
}
