import json
import unittest

from svcs_plugin import SVCSPlugin


class TestSVCSPluginSDK(unittest.TestCase):
    def setUp(self) -> None:
        self.plugin = SVCSPlugin("test-plugin")

        @self.plugin.method("semantic_lint")
        def semantic_lint(params: dict) -> dict:
            return {"symbol": params.get("symbol", ""), "issues": []}

    def test_valid_request(self) -> None:
        req = json.dumps({
            "jsonrpc": "2.0",
            "id": 1,
            "method": "semantic_lint",
            "params": {"symbol": "Compute"},
        })
        resp_raw = self.plugin.handle_line(req)
        self.assertIsNotNone(resp_raw)
        resp = json.loads(resp_raw)
        self.assertEqual(resp["id"], 1)
        self.assertEqual(resp["result"]["symbol"], "Compute")

    def test_unknown_method_returns_32601(self) -> None:
        req = json.dumps({
            "jsonrpc": "2.0",
            "id": 2,
            "method": "unknown_method",
        })
        resp = json.loads(self.plugin.handle_line(req))
        self.assertEqual(resp["error"]["code"], -32601)

    def test_parse_error_returns_32700(self) -> None:
        resp = json.loads(self.plugin.handle_line("{bad-json"))
        self.assertEqual(resp["error"]["code"], -32700)


if __name__ == "__main__":
    unittest.main()
