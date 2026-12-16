import { describe, expect, it } from "vitest";
import {
  TreeBranch,
  TreeEntry,
  treeKeyAction,
  visibleTreeRows,
} from "./browseTree";

const e = (address: string, hasChildren = false): TreeEntry => ({
  address,
  hasChildren,
});

// Objects の下に Folder（子 A・B）と C
function tree(folderOpen: boolean): Record<string, TreeBranch<TreeEntry>> {
  return {
    "": { open: true, entries: [e("Folder", true), e("C")] },
    Folder: { open: folderOpen, entries: [e("A"), e("B")] },
  };
}

describe("visibleTreeRows", () => {
  it("開いている親の子だけを、上から順に並べる", () => {
    expect(
      visibleTreeRows(tree(true)).map((r) => [
        r.entry.address,
        r.depth,
        r.parent,
      ]),
    ).toEqual([
      ["Folder", 0, ""],
      ["A", 1, "Folder"],
      ["B", 1, "Folder"],
      ["C", 0, ""],
    ]);
    expect(visibleTreeRows(tree(false)).map((r) => r.entry.address)).toEqual([
      "Folder",
      "C",
    ]);
  });

  it("まだ読んでいない親は、子を出さない", () => {
    const b = {
      "": { open: true, entries: [e("Folder", true)] },
      Folder: { open: true, entries: null },
    };
    expect(visibleTreeRows(b).map((r) => r.entry.address)).toEqual(["Folder"]);
  });
});

describe("treeKeyAction", () => {
  const act = (folderOpen: boolean, cursor: string | null, key: string) => {
    const b = tree(folderOpen);
    return treeKeyAction(visibleTreeRows(b), b, cursor, key);
  };

  it("上下は、出ている行の順に動く。端では動かない", () => {
    expect(act(true, "Folder", "ArrowDown")).toEqual({ type: "move", to: "A" });
    expect(act(true, "B", "ArrowDown")).toEqual({ type: "move", to: "C" });
    expect(act(false, "Folder", "ArrowDown")).toEqual({
      type: "move",
      to: "C",
    });
    expect(act(true, "C", "ArrowDown")).toBeNull();
    expect(act(true, "Folder", "ArrowUp")).toBeNull();
    expect(act(true, "C", "Home")).toEqual({ type: "move", to: "Folder" });
    expect(act(true, "Folder", "End")).toEqual({ type: "move", to: "C" });
  });

  it("右は、閉じた親を開き、開いた親なら最初の子へ", () => {
    expect(act(false, "Folder", "ArrowRight")).toEqual({
      type: "open",
      address: "Folder",
    });
    expect(act(true, "Folder", "ArrowRight")).toEqual({
      type: "move",
      to: "A",
    });
    expect(act(true, "C", "ArrowRight")).toBeNull();
  });

  it("左は、開いた親を閉じ、そうでなければ親へ", () => {
    expect(act(true, "Folder", "ArrowLeft")).toEqual({
      type: "close",
      address: "Folder",
    });
    expect(act(true, "A", "ArrowLeft")).toEqual({ type: "move", to: "Folder" });
    expect(act(true, "C", "ArrowLeft")).toBeNull();
  });

  it("まだどの行にもいなければ、最初の行へ", () => {
    expect(act(true, null, "ArrowDown")).toEqual({
      type: "move",
      to: "Folder",
    });
    expect(act(true, null, "End")).toEqual({ type: "move", to: "C" });
    expect(act(true, null, "a")).toBeNull();
  });
});
