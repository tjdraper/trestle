#!/usr/bin/env python3
"""A small ACP agent to copy when writing a line (docs/writing-a-line.md).

It drives no harness. It repeats each prompt back, then asks permission to run a tool that only
pretends to run. A prompt containing "unknown" also sends an update no app knows, to show how one is
drawn. It needs only Python 3's standard library.
"""

import json
import queue
import sys
import threading
import time
import uuid
from pathlib import Path

STORE = Path(__file__).resolve().parent / "sessions"
MODES = [{"id": "ask", "name": "Ask"}, {"id": "trust", "name": "Trust"}]

write_lock = threading.Lock()
answers = {}
sessions = {}


def send(message):
    with write_lock:
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", **message}) + "\n")
        sys.stdout.flush()


def ask(method, params):
    request_id = str(uuid.uuid4())
    answers[request_id] = queue.Queue()
    send({"id": request_id, "method": method, "params": params})
    answer = answers[request_id].get()
    del answers[request_id]
    return answer


class Session:
    def __init__(self, session_id, saved):
        self.id = session_id
        self.saved = saved
        self.mode = "ask"
        self.cancelled = False

    def save(self):
        self.saved["updatedAt"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        STORE.mkdir(exist_ok=True)
        (STORE / (self.id + ".json")).write_text(json.dumps(self.saved))

    def show(self, update):
        send({"method": "session/update", "params": {"sessionId": self.id, "update": update}})

    def add(self, update):
        self.saved["updates"].append(update)
        self.show(update)

    def allowed(self, tool_call):
        if self.mode == "trust":
            return True
        answer = ask("session/request_permission", {
            "sessionId": self.id,
            "toolCall": tool_call,
            "options": [
                {"optionId": "allow", "name": "Allow", "kind": "allow_once"},
                {"optionId": "reject", "name": "Reject", "kind": "reject_once"},
            ],
        })
        return answer.get("outcome", {}).get("optionId") == "allow"

    def turn(self, prompt):
        text = "\n".join(block["text"] for block in prompt if block["type"] == "text")
        self.saved["title"] = self.saved["title"] or text[:60]
        # The runner shows a prompt as it's sent, so the agent only keeps it, for session/load.
        self.saved["updates"] += [{"sessionUpdate": "user_message_chunk", "content": block} for block in prompt]

        for word in ("You said: " + text).split(" "):
            if self.cancelled:
                return "cancelled"
            self.add({"sessionUpdate": "agent_message_chunk", "content": {"type": "text", "text": word + " "}})
            time.sleep(0.05)
        if "unknown" in text:
            self.add({"sessionUpdate": "_echo_weather", "forecast": "sunny"})

        call = {"toolCallId": str(uuid.uuid4()), "title": "Pretend to run a tool", "kind": "execute", "status": "pending"}
        self.add({"sessionUpdate": "tool_call", **call})
        allowed = self.allowed(call)
        self.add({
            "sessionUpdate": "tool_call_update",
            "toolCallId": call["toolCallId"],
            "status": "completed" if allowed else "failed",
            "content": [{"type": "content", "content": {"type": "text", "text": "Done." if allowed else "Not allowed."}}],
        })
        return "cancelled" if self.cancelled else "end_turn"

    def options(self):
        return {"modes": {"currentModeId": self.mode, "availableModes": MODES}}


def initialize(_):
    return {
        "protocolVersion": 1,
        "agentCapabilities": {"loadSession": True, "sessionCapabilities": {"list": {}, "close": {}}},
    }


def list_sessions(_):
    rows = []
    for path in STORE.glob("*.json"):
        saved = json.loads(path.read_text())
        rows.append({"sessionId": path.stem, **{key: saved[key] for key in ("cwd", "title", "updatedAt")}})
    return {"sessions": rows}


def new_session(params):
    session = Session(str(uuid.uuid4()), {"cwd": params["cwd"], "title": "", "updates": []})
    session.save()
    sessions[session.id] = session
    return {"sessionId": session.id, **session.options()}


def load_session(params):
    path = next(p for p in STORE.glob("*.json") if p.stem == params["sessionId"])
    session = sessions[path.stem] = Session(path.stem, json.loads(path.read_text()))
    for update in session.saved["updates"]:
        session.show(update)
    return session.options()


def prompt(params):
    session = sessions[params["sessionId"]]
    session.cancelled = False
    try:
        return {"stopReason": session.turn(params["prompt"])}
    finally:
        session.save()


def set_mode(params):
    sessions[params["sessionId"]].mode = params["modeId"]
    return {}


def close_session(params):
    sessions.pop(params["sessionId"], None)
    return {}


METHODS = {
    "initialize": initialize,
    "session/list": list_sessions,
    "session/new": new_session,
    "session/load": load_session,
    "session/prompt": prompt,
    "session/set_mode": set_mode,
    "session/close": close_session,
}


def respond(message):
    method = METHODS.get(message["method"])
    if method is None:
        send({"id": message["id"], "error": {"code": -32601, "message": "Method not found"}})
        return
    try:
        send({"id": message["id"], "result": method(message.get("params") or {})})
    except Exception as error:
        send({"id": message["id"], "error": {"code": -32603, "message": repr(error)}})


def main():
    for line in sys.stdin:
        message = json.loads(line)
        if "method" not in message:
            answers[message["id"]].put(message.get("result") or {})
        elif message["method"] == "session/cancel":
            sessions[message["params"]["sessionId"]].cancelled = True
        elif "id" in message:
            # On its own thread, so a cancel or an answer is read while a turn runs.
            threading.Thread(target=respond, args=(message,), daemon=True).start()


if __name__ == "__main__":
    main()
