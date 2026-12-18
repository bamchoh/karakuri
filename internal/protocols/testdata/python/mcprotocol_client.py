"""pymcprotocol（3E フレーム・バイナリ）から Karakuri の SLMP サーバーにつなぐ（interop_python_test.go が呼ぶ）。

引数: ホスト ポート。読んだ値を JSON で標準出力に出し、決まった値を書く。
DINT は、このライブラリのダブルワードの読み書き（randomread / randomwrite。下位ワードが先）で読み書きする。
ほかは、ワード単位の一括読み出しのワードを、MELSEC の並び（下位ワードが先・ワードの中は下位バイトが先）でバイトにして読む。
"""
import json
import struct
import sys

import pymcprotocol
from pymcprotocol.mcprotocolerror import MCProtocolError


def main():
    host, port = sys.argv[1], int(sys.argv[2])
    c = pymcprotocol.Type3E()
    c.setaccessopt(commtype="binary")
    c.connect(host, port)

    _, dwords = c.randomread(word_devices=[], dword_devices=["D100"])
    words = c.batchread_wordunits("D100", 16)
    b = struct.pack("<16h", *words)

    def error_code(f):
        try:
            f()
            return None
        except MCProtocolError as e:
            return str(e)

    out = {
        "dint": dwords[0],
        "real": struct.unpack_from("<f", b, 4)[0],
        "lint": struct.unpack_from("<q", b, 8)[0],
        "lreal": struct.unpack_from("<d", b, 16)[0],
        "str": b[24:32].decode("ascii"),
        # 境界: D の最後の番号（16777215）・最後を超える
        "lastOk": error_code(lambda: c.batchread_wordunits("D16777215", 1)),
        "pastEnd": error_code(lambda: c.batchread_wordunits("D16777215", 2)),
    }

    c.randomwrite(word_devices=[], word_values=[], dword_devices=["D100"], dword_values=[-5])
    rest = struct.pack("<f", -0.75) + struct.pack("<q", 2**63 - 1) + struct.pack("<d", -2.5e-3) + b"PLC-SIM!"
    c.batchwrite_wordunits("D102", list(struct.unpack("<14h", rest)))
    c.close()
    print(json.dumps(out))


main()
