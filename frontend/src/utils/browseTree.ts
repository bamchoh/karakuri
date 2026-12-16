// アドレスの参照（ClientBrowseDialog）のツリーを、キーボードで動くための計算

export interface TreeEntry {
  address: string;
  hasChildren: boolean;
}

// 1 つの親について読み込んだ子と状態（キーは親のアドレス。いちばん上は ""）
export interface TreeBranch<E extends TreeEntry> {
  open: boolean;
  entries: E[] | null; // まだ読んでいなければ null
}

export interface TreeRow<E extends TreeEntry> {
  entry: E;
  depth: number; // いちばん上の子が 0
  parent: string; // 親のアドレス（いちばん上の子は ""）
}

// いま画面に出ている行を、上から順に並べる（開いている親の子だけ）
export function visibleTreeRows<E extends TreeEntry>(
  branches: Record<string, TreeBranch<E> | undefined>,
  root = "",
): TreeRow<E>[] {
  const rows: TreeRow<E>[] = [];
  const walk = (parent: string, depth: number) => {
    const b = branches[parent];
    if (!b || !b.open || !b.entries) return;
    for (const entry of b.entries) {
      rows.push({ entry, depth, parent });
      walk(entry.address, depth + 1);
    }
  };
  walk(root, 0);
  return rows;
}

// キーを押したときにすること（ツリーの決まりどおり）
// - ↑ / ↓: 上・下の行へ。Home / End: 最初・最後の行へ
// - →: 閉じた親なら開く。開いた親なら最初の子へ
// - ←: 開いた親なら閉じる。そうでなければ親へ
export type TreeAction =
  | { type: "move"; to: string }
  | { type: "open"; address: string }
  | { type: "close"; address: string };

export function treeKeyAction<E extends TreeEntry>(
  rows: TreeRow<E>[],
  branches: Record<string, TreeBranch<E> | undefined>,
  cursor: string | null,
  key: string,
): TreeAction | null {
  if (rows.length === 0) return null;
  const at = rows.findIndex((r) => r.entry.address === cursor);
  if (at < 0) {
    // まだどの行にもいない: どのキーでも最初の行へ
    return [
      "ArrowDown",
      "ArrowUp",
      "Home",
      "End",
      "ArrowRight",
      "ArrowLeft",
    ].includes(key)
      ? {
          type: "move",
          to: rows[key === "End" ? rows.length - 1 : 0].entry.address,
        }
      : null;
  }
  const row = rows[at];
  const open = !!branches[row.entry.address]?.open;
  switch (key) {
    case "ArrowDown":
      return at < rows.length - 1
        ? { type: "move", to: rows[at + 1].entry.address }
        : null;
    case "ArrowUp":
      return at > 0 ? { type: "move", to: rows[at - 1].entry.address } : null;
    case "Home":
      return { type: "move", to: rows[0].entry.address };
    case "End":
      return { type: "move", to: rows[rows.length - 1].entry.address };
    case "ArrowRight":
      if (!row.entry.hasChildren) return null;
      if (!open) return { type: "open", address: row.entry.address };
      // 開いていて子が読めていれば、最初の子へ
      return rows[at + 1]?.parent === row.entry.address
        ? { type: "move", to: rows[at + 1].entry.address }
        : null;
    case "ArrowLeft":
      if (row.entry.hasChildren && open)
        return { type: "close", address: row.entry.address };
      return row.parent !== "" ? { type: "move", to: row.parent } : null;
  }
  return null;
}
