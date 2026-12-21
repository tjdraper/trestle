#!/usr/bin/env python3
"""A scratch ACP agent that only asks forms outside any session, as an MCP server's login would.

It answers initialize, lists no sessions, and starts none. A few seconds after it starts, it asks
for a page to be opened, and each time a form is answered or cancelled, it waits a little and asks
the next, turn about a page to open and a question. It needs only Python 3's standard library.
"""

import json
import sys
import threading
import time

ASK_AFTER_SECONDS = 5
NEXT_AFTER_SECONDS = 20

write_lock = threading.Lock()
answered = threading.Event()
waiting = {}


def send(message):
    with write_lock:
        sys.stdout.write(json.dumps(message) + "\n")
        sys.stdout.flush()


def log(text):
    sys.stderr.write("form-asker: " + text + "\n")
    sys.stderr.flush()


def form(number):
    if number % 2 == 1:
        return {
            "mode": "url",
            "elicitationId": "scratch-login-%d" % number,
            "url": "https://example.com/?scratch-login=%d" % number,
            "message": "Log in to the scratch MCP server.",
        }
    return {
        "mode": "form",
        "message": "Which color should the scratch server use?",
        "requestedSchema": {
            "type": "object",
            "properties": {"color": {"type": "string", "title": "Color", "enum": ["Red", "Green", "Blue"]}},
            "required": ["color"],
        },
    }


def ask_forever():
    number = 0
    time.sleep(ASK_AFTER_SECONDS)
    while True:
        number += 1
        request_id = "ask-%d" % number
        params = form(number)
        waiting[request_id] = params
        answered.clear()
        log("asking form %d (%s)" % (number, params["mode"]))
        send({"jsonrpc": "2.0", "id": request_id, "method": "elicitation/create", "params": params})
        answered.wait()
        time.sleep(NEXT_AFTER_SECONDS)


def answer(request_id, result=None, error=None):
    message = {"jsonrpc": "2.0", "id": request_id}
    if error is None:
        message["result"] = result
    else:
        message["error"] = error
    send(message)


def handle_request(message):
    method = message.get("method")
    if method == "initialize":
        answer(message["id"], {"protocolVersion": 1, "agentCapabilities": {"loadSession": False}, "authMethods": []})
        threading.Thread(target=ask_forever, daemon=True).start()
    elif method == "session/list":
        answer(message["id"], {"sessions": []})
    elif method == "session/new":
        answer(message["id"], error={"code": -32603, "message": "This scratch line only asks forms."})
    else:
        answer(message["id"], error={"code": -32601, "message": "Method not found"})


def handle_response(message):
    asked = waiting.pop(message.get("id"), None)
    if asked is None:
        return
    response = message.get("result") or {}
    log("form answered: %s" % response.get("action", "an error"))
    if asked["mode"] == "url" and response.get("action") == "accept":
        # As an MCP server's login would, once the person finished in the browser.
        time.sleep(2)
        send({"jsonrpc": "2.0", "method": "elicitation/complete", "params": {"elicitationId": asked["elicitationId"]}})
    answered.set()


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        message = json.loads(line)
        if "method" in message and "id" in message:
            handle_request(message)
        elif "method" not in message:
            handle_response(message)


if __name__ == "__main__":
    main()
