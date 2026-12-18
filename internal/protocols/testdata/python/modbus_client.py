"""pymodbus から Karakuri の Modbus TCP サーバーにつなぐ（interop_python_test.go が呼ぶ）。

引数: ホスト ポート。読んだ値を JSON で標準出力に出し、決まった値を書く。
2 ワード以上の値は、pymodbus の既定（word_order="big"。上位ワードが先）で読み書きする。
"""
import json
import sys

from pymodbus.client import ModbusTcpClient


def main():
    host, port = sys.argv[1], int(sys.argv[2])
    c = ModbusTcpClient(host, port=port, timeout=3, retries=0)
    if not c.connect():
        raise RuntimeError("つながらない")
    dt = c.DATATYPE

    def regs(address, count):
        r = c.read_holding_registers(address, count=count, device_id=1)
        if r.isError():
            raise RuntimeError(f"read_holding_registers({address}, {count}): {r}")
        return r.registers

    def write(address, values):
        r = c.write_registers(address, values, device_id=1)
        if r.isError():
            raise RuntimeError(f"write_registers({address}): {r}")

    def exception_code(r):
        return getattr(r, "exception_code", None) if r.isError() else None

    out = {
        "dint": c.convert_from_registers(regs(100, 2), dt.INT32),
        "real": c.convert_from_registers(regs(102, 2), dt.FLOAT32),
        "lint": c.convert_from_registers(regs(104, 4), dt.INT64),
        "lreal": c.convert_from_registers(regs(108, 4), dt.FLOAT64),
        "str": c.convert_from_registers(regs(112, 4), dt.STRING),
        # 境界: 最後のアドレス・最後を超える（1 回で読める個数を超える要求は、pymodbus が送る前に断る）
        "lastOk": len(regs(65535, 1)) == 1,
        "pastEnd": exception_code(c.read_holding_registers(65535, count=2, device_id=1)),
    }

    write(100, c.convert_to_registers(-5, dt.INT32))
    write(102, c.convert_to_registers(-0.75, dt.FLOAT32))
    write(104, c.convert_to_registers(2**63 - 1, dt.INT64))
    write(108, c.convert_to_registers(-2.5e-3, dt.FLOAT64))
    write(112, c.convert_to_registers("PLC-SIM!", dt.STRING))
    c.close()
    print(json.dumps(out))


main()
