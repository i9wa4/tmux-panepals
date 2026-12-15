"""Check archived mail against one tool result in the model's Responses input.

Call observe() from the mock model's HTTP request handler. The archive digest is
provenance; only equality with the content in that request proves presentation.
"""
import hashlib
import json
import pathlib


def _digest(value):
    return hashlib.sha256(value).hexdigest()


def _tool_output(request, call_id):
    items = request.get("input", [])
    if not isinstance(items, list):
        return None, "invalid model input"
    matches = [item for item in items if isinstance(item, dict)
               and item.get("type") == "function_call_output"
               and item.get("call_id") == call_id]
    if len(matches) != 1:
        return None, "missing or ambiguous tool result"
    output = matches[0].get("output")
    if not isinstance(output, str):
        return None, "tool result is not text"
    if output.startswith("Chunk ID: "):
        parts = output.split("\n", 5)
        if (len(parts) != 6 or not parts[1].startswith("Wall time: ")
                or not parts[2].startswith("Process exited with code ")
                or not parts[3].startswith("Original token count: ")
                or parts[4] != "Output:"):
            return None, "unrecognized Codex tool wrapper"
        if parts[2] != "Process exited with code 0":
            return None, "tool command failed"
        body = parts[5]
        if body.startswith("Warning: truncated output "):
            return None, "tool result is truncated"
        return body, None
    try:
        wrapper = json.loads(output)
    except json.JSONDecodeError:
        return output, None
    if not isinstance(wrapper, dict) or not isinstance(wrapper.get("output"), str):
        return None, "unrecognized tool wrapper"
    if wrapper.get("exit_code") != 0:
        return None, "tool command failed"
    return wrapper["output"], None


def observe(request, archive, call_id, delivery):
    """Return an explicit result for a read result or a pop result with markdown.

    `delivery` is `read` for cat/Read output, or `pop` when pop returns a
    `markdown` field alongside the exact archive path. Neither mode infers
    completeness from the file hash, tool success, or matching edges.
    """
    archive = pathlib.Path(archive)
    expected = archive.read_bytes()
    result = {"status": "incomplete", "delivery": delivery,
              "archive": str(archive), "archive_sha256": _digest(expected),
              "archive_bytes": len(expected),
              "call_id": call_id}
    presented, error = _tool_output(request, call_id)
    if error:
        result["reason"] = error
        return result
    if delivery == "pop":
        try:
            payload = json.loads(presented)
        except json.JSONDecodeError:
            payload = None
        if not isinstance(payload, dict) or payload.get("markdown_absolute_path") != str(archive) or not isinstance(payload.get("markdown"), str):
            result["reason"] = "pop result lacks exact archive path or markdown"
            return result
        presented = payload["markdown"]
    elif delivery != "read":
        result["reason"] = "unknown delivery mode"
        return result
    actual = presented.encode("utf-8")
    result["presented_sha256"] = _digest(actual)
    result["presented_bytes"] = len(actual)
    if actual == expected:
        result["status"] = "complete"
    else:
        result["reason"] = "presented content differs from archive"
        result["first_difference"] = next((index for index, (left, right) in enumerate(zip(expected, actual)) if left != right), min(len(expected), len(actual)))
    return result
