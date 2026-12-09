"""Loopback-only test backend for the real project gateway and SDK conformance suite."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import time


class Model(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            return self.send_error(404)
        size = int(self.headers["Content-Length"])
        if not 0 < size < 32768:
            return self.send_error(400)
        request = json.loads(self.rfile.read(size))
        value = request["messages"][-1]["content"]
        if value == "fixture-disconnect":
            self.close_connection = True
            return
        if value == "fixture-delay":
            time.sleep(8)
        text = '{"value":42}' if value == "fixture-invalid" else json.dumps({"value": value})
        if value == "fixture-history" and not any(
            message == {"role": "assistant", "content": "retained-turn"} for message in request["messages"]
        ):
            text = "prior owner-bound message unavailable"
        reply = json.dumps({
            "id": "chatcmpl-fixture", "object": "chat.completion", "created": 1, "model": request["model"],
            "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": text}}],
            "usage": {"prompt_tokens": 2, "completion_tokens": 4, "total_tokens": 6}
        }).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(reply)))
        self.end_headers()
        self.wfile.write(reply)


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", 18083), Model).serve_forever()
