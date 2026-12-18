"""asyncua から Karakuri の OPC UA サーバーにつなぐ（interop_python_test.go が呼ぶ）。

引数: エンドポイント URL・ユーザー名・パスワード・ポリシーの名前（カンマ区切り）。
ポリシーごとに、SignAndEncrypt とユーザー名でつないで公開変数を読み、
匿名と、違うパスワードでつなげないことを確かめる。最後のポリシーで決まった値を書く。
クライアントの証明書は、一時フォルダに自分で作る。
"""
import asyncio
import json
import sys
import tempfile
from pathlib import Path

from asyncua import Client, ua
from asyncua.crypto import security_policies as sp

POLICIES = {
    "Basic256Sha256": sp.SecurityPolicyBasic256Sha256,
    "Aes128_Sha256_RsaOaep": sp.SecurityPolicyAes128Sha256RsaOaep,
    "Aes256_Sha256_RsaPss": sp.SecurityPolicyAes256Sha256RsaPss,
}
NAMESPACE = "urn:karakuri:plc"
APP_URI = "urn:karakuri:interop:asyncua"


async def client_for(url, policy, cert, key, user=None, password=None):
    c = Client(url, timeout=5)
    c.application_uri = APP_URI
    if user is not None:
        c.set_user(user)
        c.set_password(password)
    await c.set_security(POLICIES[policy], cert, key, mode=ua.MessageSecurityMode.SignAndEncrypt)
    return c


async def refused(url, policy, cert, key, user=None, password=None):
    c = await client_for(url, policy, cert, key, user, password)
    try:
        await c.connect()
    except Exception as e:  # noqa: BLE001 断られたことを、型によらず受け取る
        return type(e).__name__
    await c.disconnect()
    return None


async def main():
    url, user, password, policies = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4].split(",")
    work = Path(tempfile.mkdtemp())
    probe = Client(url)
    probe.application_uri = APP_URI
    cert, key = await probe.setup_self_signed_certificate(work / "key.pem", work / "cert.der")

    out = {}
    for policy in policies:
        c = await client_for(url, policy, cert, key, user, password)
        async with c:
            ns = await c.get_namespace_index(NAMESPACE)

            async def read(name):
                return await c.get_node(f"ns={ns};s={name}").read_value()

            values = {
                "dint": await read("D"),
                "real": await read("R"),
                "lint": await read("L"),
                "lreal": await read("F"),
                "str": await read("S"),
            }
            if policy == policies[-1]:
                for name, value, vt in [
                    ("D", -5, ua.VariantType.Int32),
                    ("R", -0.75, ua.VariantType.Float),
                    ("L", 2**63 - 1, ua.VariantType.Int64),
                    ("F", -2.5e-3, ua.VariantType.Double),
                    ("S", "PLC-SIM!", ua.VariantType.String),
                ]:
                    await c.get_node(f"ns={ns};s={name}").write_value(ua.DataValue(ua.Variant(value, vt)))
        out[policy] = {
            "values": values,
            "anonymous": await refused(url, policy, cert, key),
            "wrongPassword": await refused(url, policy, cert, key, user, password + "x"),
        }
    print(json.dumps(out))


asyncio.run(main())
