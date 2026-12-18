"""fins（Joseph Ryan 作）から Karakuri の FINS/UDP サーバーにつなぐ（interop_python_test.go が呼ぶ）。

引数: ホスト ポート。読んだ値を JSON で標準出力に出し、決まった値を書く。
2 ワード以上の値は、このライブラリの読み方（read / write の 'di' 'r' 'li' 'l'。下位ワードが先）で読み書きする。
文字列は、ワードの上位バイトが先の文字（このライブラリには文字列の型がないので、バイトの並びのまま読む）。
"""
import json
import sys

from fins.fins_common import FinsPLCMemoryAreas, FinsResponseFrame
from fins.udp import UDPFinsConnection

DM = FinsPLCMemoryAreas().DATA_MEMORY_WORD


def main():
    host, port = sys.argv[1], int(sys.argv[2])
    c = UDPFinsConnection()
    c.dest_node_add = 10
    c.srce_node_add = 34
    c.connect(host, port, bind_port=0)
    c.fins_socket.settimeout(3.0)

    def area_read(address, count):
        f = FinsResponseFrame()
        f.from_bytes(c.memory_area_read(DM, address.to_bytes(2, "big") + b"\x00", count))
        return f

    def area_write(address, data):
        f = FinsResponseFrame()
        f.from_bytes(c.memory_area_write(DM, address.to_bytes(2, "big") + b"\x00", data, len(data) // 2))
        if f.end_code != b"\x00\x00":
            raise RuntimeError(f"memory_area_write({address}): 終了コード {f.end_code.hex()}")

    s = area_read(112, 4)
    out = {
        "dint": c.read("d", 100, "di"),
        "real": c.read("d", 102, "r"),
        "lint": c.read("d", 104, "li"),
        "lreal": c.read("d", 108, "l"),
        "str": s.text.decode("ascii"),
        # 境界: 最後のアドレス・最後を超える（終了コードを 16 進で）
        "lastOk": area_read(65535, 1).end_code.hex(),
        "pastEnd": area_read(65535, 2).end_code.hex(),
    }

    def check(f, what):
        if f.end_code != b"\x00\x00":
            raise RuntimeError(f"{what}: 終了コード {f.end_code.hex()}")

    check(c.write(-5, "d", 100, "di"), "write(DINT)")
    check(c.write(-0.75, "d", 102, "r"), "write(REAL)")
    check(c.write(2**63 - 1, "d", 104, "li"), "write(LINT)")
    check(c.write(-2.5e-3, "d", 108, "l"), "write(LREAL)")
    area_write(112, b"PLC-SIM!")
    print(json.dumps(out))


main()
