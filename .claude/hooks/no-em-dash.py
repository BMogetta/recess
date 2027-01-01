#!/usr/bin/env python3
"""Claude Code PreToolUse hook: refuse the em dash (U+2014) in new text.

Reads the hook JSON on stdin and checks only the text the tool call would
write: the Bash command, the Write content, the Edit new_string or each
MultiEdit new_string. Existing files are never scanned, so em dashes already
in the repo do not matter. Exit code 2 blocks the call and shows stderr to
the model; any other outcome lets it through.
"""

import json
import sys

EM_DASH = chr(0x2014)


def new_text(tool_name: str, tool_input: dict) -> list[str]:
    if tool_name == "Bash":
        return [tool_input.get("command", "")]
    if tool_name == "Write":
        return [tool_input.get("content", "")]
    if tool_name == "Edit":
        return [tool_input.get("new_string", "")]
    if tool_name == "MultiEdit":
        return [e.get("new_string", "") for e in tool_input.get("edits", [])]
    return []


def main() -> int:
    try:
        payload = json.load(sys.stdin)
    except json.JSONDecodeError:
        return 0
    texts = new_text(payload.get("tool_name", ""), payload.get("tool_input") or {})
    if any(isinstance(t, str) and EM_DASH in t for t in texts):
        print(
            "Blocked: the text contains an em dash (U+2014). Persisted text in "
            "this repo does not use it. Use a period, colon, comma, parentheses "
            "or a plain hyphen. In code, write the character only as an "
            "escape such as chr(0x2014) or \\u2014.",
            file=sys.stderr,
        )
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
