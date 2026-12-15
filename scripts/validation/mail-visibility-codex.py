#!/usr/bin/env python3
"""Probe actual Codex tool-result delivery to a local mock Responses model.

The probe uses isolated files and a local mock model. Its inline-pop-shaped
case tests the delivery boundary, not the future choice of pop wire field.
"""
import hashlib
import json
import os
import pathlib
import shlex
import shutil
import subprocess
import tempfile

from codex_smoke_model import ModelFixture
from mail_visibility import observe


def run_case(codex, root, archive, delivery, omit_middle, over_cap=False):
    name = delivery + ("-over-cap" if over_cap else "-omitted" if omit_middle else "-intact")
    work = root / name
    work.mkdir()
    home = work / "home"
    config_home = home / ".codex"
    config_home.mkdir(parents=True)
    original = archive.read_text()
    presented = original
    if omit_middle:
        middle = original.index("COMMON_MIDDLE_START")
        end = original.index("COMMON_MIDDLE_END")
        presented = original[:middle] + original[end:]
    payload = presented if delivery == "read" else json.dumps({
        "markdown_absolute_path": str(archive), "markdown": presented})
    delivered = work / "tool-output.txt"
    delivered.write_text(payload)
    trace = []
    raw_results = []
    call_id = "smoke-builder-setup"
    def probe(request):
        for item in request.get("input", []):
            if isinstance(item, dict) and item.get("type") == "function_call_output" and item.get("call_id") == call_id:
                raw = item.get("output", "")
                raw_results.append({"bytes": len(raw), "prefix": raw[:200], "suffix": raw[-200:]})
        return observe(request, archive, call_id, delivery)

    model = ModelFixture("/unused", trace,
                         mail_probe=probe,
                         command="cat " + shlex.quote(str(delivered)), max_output_tokens=30000)
    try:
        (config_home / "config.toml").write_text(
            'model_provider = "mail_visibility"\nmodel = "gpt-6-luna"\n'
            '[model_providers.mail_visibility]\nname = "Mail visibility probe"\n'
            'wire_api = "responses"\nrequires_openai_auth = false\n'
            'base_url = ' + json.dumps(model.url) + '\n')
        env = dict(os.environ, HOME=str(home), CODEX_HOME=str(config_home),
                   XDG_STATE_HOME=str(work / "state"), XDG_CONFIG_HOME=str(work / "config"),
                   XDG_CACHE_HOME=str(work / "cache"), XDG_DATA_HOME=str(work / "data"))
        env.pop("CODEX_THREAD_ID", None)
        command = [codex, "exec", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only",
                   "-C", str(work), "SMOKE_ROLE=builder NONCE=abcd. Follow the mock model tool call, then finish."]
        process = subprocess.run(command, env=env, text=True, capture_output=True, timeout=90)
        observations = [row["mail_visibility"] for row in trace if "mail_visibility" in row]
        delivered_observations = [row for row in observations if row.get("reason") != "missing or ambiguous tool result"]
        result = {"case": name, "exit_code": process.returncode, "observations": observations,
                  "stderr_tail": process.stderr[-1000:], "raw_tool_results": raw_results}
        expected = "incomplete" if omit_middle or over_cap else "complete"
        if (process.returncode or len(delivered_observations) != 1
                or delivered_observations[0]["status"] != expected
                or (over_cap and delivered_observations[0].get("reason") != "tool result is truncated")):
            raise RuntimeError(json.dumps(result))
        proof = delivered_observations[0]
        return {"case": name, "status": expected, "reason": proof.get("reason"),
                "archive_bytes": proof["archive_bytes"], "presented_bytes": proof.get("presented_bytes"),
                "archive_sha256": proof["archive_sha256"],
                "presented_sha256": proof.get("presented_sha256")}
    finally:
        model.close()


def main():
    codex = shutil.which("codex")
    if not codex:
        raise RuntimeError("codex executable is required")
    with tempfile.TemporaryDirectory(prefix="pm-mail-visible-", dir="/tmp") as temporary:
        root = pathlib.Path(temporary).resolve()
        archive = root / "m-synthetic.md"
        common = "Common role, route and reply instruction.\n" * 150
        archive.write_text(
            "<!-- postman synthetic archive -->\n## Recipient Instructions\n"
            + common + "COMMON_MIDDLE_START\n" + common + "COMMON_MIDDLE_END\n"
            + common + "## Sender Message\nPlease carry the complete request.\nEOF_MARKER\n")
        results = [run_case(codex, root, archive, delivery, omitted)
                   for delivery in ("read", "pop") for omitted in (False, True)]
        over_cap_archive = root / "m-over-cap.md"
        over_cap_archive.write_text(archive.read_text() + common * 6)
        results.append(run_case(codex, root, over_cap_archive, "read", False, over_cap=True))
        print(json.dumps({"archive_sha256": hashlib.sha256(archive.read_bytes()).hexdigest(),
                          "results": results}, indent=2))


if __name__ == "__main__":
    main()
