// 一括マッピング編集の行のうち、開いたとき（プロトコルを選んだとき）から変わったもの。
// 保存は、変わった行だけにする（以前は全部の行を 1 つずつ保存し、OPC UA の起動中は
// 変数の数の 2 乗の時間がかかった。3000 個で 6.3 秒。#154 PCP6）

export interface BulkRowFields {
  variableId: string;
  memoryArea: string;
  addressStr: string;
  endianness: string;
  byteOrder: string;
  nodeEnabled: boolean;
  accessMode: string;
}

/** rows のうち、initial の同じ変数の行と比べて変わったもの（initial にない行も含める） */
export function changedBulkRows<T extends BulkRowFields>(
  rows: T[],
  initial: BulkRowFields[],
): T[] {
  const before = new Map(initial.map((r) => [r.variableId, r]));
  return rows.filter((row) => {
    const b = before.get(row.variableId);
    return (
      b === undefined ||
      b.memoryArea !== row.memoryArea ||
      b.addressStr.trim() !== row.addressStr.trim() ||
      b.endianness !== row.endianness ||
      b.byteOrder !== row.byteOrder ||
      b.nodeEnabled !== row.nodeEnabled ||
      b.accessMode !== row.accessMode
    );
  });
}
