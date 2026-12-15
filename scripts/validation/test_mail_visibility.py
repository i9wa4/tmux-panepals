"""Whole-mail evidence at the mock model's actual HTTP request boundary."""
import json
import pathlib
import tempfile
import unittest
import urllib.request

from codex_smoke_model import ModelFixture
from mail_visibility import observe


class MailVisibilityTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.archive = pathlib.Path(self.temp.name) / "m-test.md"
        self.mail = ("## Recipient Instructions\n### Common contract\n"
                     "Keep role, route, reply and permission rules.\n" * 500
                     + "## Sender Message\nPlease complete the whole request.\n"
                     + "EOF_MARKER\n")
        self.archive.write_text(self.mail)

    def request(self, delivered, delivery="read", duplicate=False, raw=False, missing=False, codex=False, warning=False, exit_code=0):
        trace = []
        model = ModelFixture("/unused", trace,
                             mail_probe=lambda data: observe(data, self.archive, "mail-read", delivery))
        self.addCleanup(model.close)
        output = delivered if raw else json.dumps({"output": delivered, "exit_code": exit_code})
        if codex:
            output = ("Chunk ID: abc123\nWall time: 0.001 seconds\nProcess exited with code "
                      + str(exit_code) + "\n"
                      "Original token count: 100\nOutput:\n"
                      + ("Warning: truncated output (original token count: 100)\n" if warning else "")
                      + delivered)
        item = {"type": "function_call_output", "call_id": "mail-read", "output": output}
        data = {"input": [{"type": "message", "content": "SMOKE_ROLE=builder NONCE=abcd"}, item],
                "tools": []}
        if missing:
            data["input"].pop()
        elif duplicate:
            data["input"].append(item)
        urllib.request.urlopen(urllib.request.Request(model.url + "/responses",
                               data=json.dumps(data).encode(),
                               headers={"Content-Type": "application/json"}), timeout=5).read()
        return trace[0]["mail_visibility"]

    def test_long_read_and_middle_omission(self):
        complete = self.request(self.mail)
        self.assertEqual(complete["status"], "complete")
        self.assertEqual(complete["archive_sha256"], complete["presented_sha256"])
        self.assertEqual(self.request(self.mail, raw=True)["status"], "complete")
        self.assertEqual(self.request(self.mail, codex=True)["status"], "complete")
        self.assertEqual(self.request(self.mail, codex=True, warning=True)["reason"], "tool result is truncated")
        start = self.mail.index("Keep role") + 100
        omitted = self.mail[:start] + self.mail[start + 200:start + 300] + self.mail[start + 400:]
        incomplete = self.request(omitted)
        self.assertEqual(incomplete["status"], "incomplete")
        self.assertEqual(incomplete["reason"], "presented content differs from archive")
        self.assertEqual(incomplete["presented_bytes"], len(omitted.encode()))
        self.assertEqual(incomplete["first_difference"], start)
        self.assertTrue(omitted.startswith(self.mail[:start]))
        self.assertTrue(omitted.endswith(self.mail[start + 400:]))

    def test_pop_inline_and_ambiguous_result(self):
        inline = json.dumps({"markdown_absolute_path": str(self.archive), "markdown": self.mail})
        self.assertEqual(self.request(inline, "pop")["status"], "complete")
        self.assertEqual(self.request(inline, "pop", duplicate=True)["reason"],
                         "missing or ambiguous tool result")
        clipped = self.mail.replace("Please complete the whole request.", "Please complete.")
        inline = json.dumps({"markdown_absolute_path": str(self.archive), "markdown": clipped})
        self.assertEqual(self.request(inline, "pop")["status"], "incomplete")

    def test_missing_and_failed_wrapper(self):
        self.assertEqual(self.request("", duplicate=True)["status"], "incomplete")
        self.assertEqual(self.request(self.mail, missing=True)["reason"], "missing or ambiguous tool result")
        self.assertEqual(self.request(json.dumps({"markdown": self.mail}), "pop")["status"], "incomplete")
        self.assertEqual(self.request(self.mail, exit_code=7)["reason"], "tool command failed")
        self.assertEqual(self.request(self.mail, codex=True, exit_code=7)["reason"], "tool command failed")
        self.assertEqual(self.request("Chunk ID: malformed", raw=True)["reason"], "unrecognized Codex tool wrapper")


if __name__ == "__main__":
    unittest.main()
