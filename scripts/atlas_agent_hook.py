#!/usr/bin/env python3
"""Advisory lifecycle guards, not a security sandbox."""
import json
import re
import shlex
import subprocess
import sys

PATTERNS = (
    r"\bgit\s+reset\b[^\n;]*--hard\b",
    r"\bgit\s+clean\b[^\n;]*\s-[a-zA-Z]*f",
    r"\bsudo\s",
    r"\bsystemctl\s+(?:start|stop|restart|enable|disable)\b",
)

def risky_push(command):
    """Check simple literal pushes. Git's pre-push hook sees resolved refs."""
    for match in re.finditer(r"\bgit\s+push\b([^\n;&|]*)", command):
        try:
            args = shlex.split(match.group(1))
        except ValueError:
            return True
        for arg in args:
            if arg.startswith(("--force", "--delete", "--mirror", "--prune", "+", ":")):
                return True
            if re.fullmatch(r"-[A-Za-z]*[fd][A-Za-z]*", arg):
                return True
            if arg.rsplit(":", 1)[-1] in ("main", "refs/heads/main"):
                return True
    return False


def denied(command):
    return risky_push(command) or any(re.search(pattern, command) for pattern in PATTERNS)

def status():
    result = subprocess.run(["git", "status", "--short"], capture_output=True,
                            text=True, timeout=5, check=True)
    return result.stdout

def output(event, message):
    print(json.dumps({"hookSpecificOutput": {"hookEventName": event,
                      "additionalContext": message}}))

def main():
    mode = sys.argv[1]
    event = json.load(sys.stdin)
    if mode == "pre":
        command = event.get("tool_input", {}).get("command", "")
        if isinstance(command, str) and denied(command):
            print("Atlas: destructive or privileged command blocked; use a safe alternative or request owner action.", file=sys.stderr)
            return 2
    elif mode == "start":
        output("SessionStart", "Read AGENTS.md; establish baseline before editing. Git status:\n" + status()[:2000])
    elif mode == "post":
        if status():
            output("PostToolUse", "Review scoped diff; run targeted tests after edits and full verification before submission.")
    elif mode == "stop":
        if not event.get("stop_hook_active") and status():
            print(json.dumps({"decision": "block", "reason": "Check scoped diff and verification results; report tests actually run and remaining blockers. Then finish without unrelated edits."}))
    return 0

if __name__ == "__main__":
    sys.exit(main())
