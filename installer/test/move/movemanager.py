# A stand-in for Ableton's Move Manager (the Move's page on port 80), as much of it as the Pung Installer
# uses: the page's title, the six-digit code shown on the screen (here: written to /tmp/move-code), the
# token for the code, whether the Move's program runs, and a key added for ableton.
import http.server, json, os, random, subprocess
TOKEN = "tok-%06d" % random.randrange(10**6)
code = None
def running():
    return subprocess.run(["pidof", "MoveOriginal"], capture_output=True).returncode == 0
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, status, body, ctype="application/json", cookie=None):
        b = body.encode() if isinstance(body, str) else body
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        if cookie: self.send_header("Set-Cookie", cookie)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers(); self.wfile.write(b)
    def authed(self):
        return ("Ableton-Challenge-Response-Token=" + TOKEN) in (self.headers.get("Cookie") or "")
    def do_GET(self):
        if self.path == "/":
            return self.send(200, "<!doctype html><title>Move Manager</title>", "text/html")
        if self.path == "/api/v1/is-move-running":
            return self.send(200, json.dumps({"isMoveRunning": running()}))
        self.send(404, "{}")
    def do_POST(self):
        global code
        body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if self.path == "/api/v1/challenge":
            code = "%06d" % random.randrange(10**6)
            open("/tmp/move-code", "w").write(code)
            return self.send(200, "{}")
        if self.path == "/api/v1/challenge-response":
            if code and json.loads(body or b"{}").get("secret") == code:
                return self.send(200, "{}", cookie="Ableton-Challenge-Response-Token=%s; Path=/" % TOKEN)
            return self.send(401, '{"error":"wrong code"}')
        if self.path == "/api/v1/ssh":
            if not self.authed():
                return self.send(401, "{}")
            key = body.decode().strip()
            if len(key.split()) != 2:
                return self.send(400, "a raw key, no comment")
            with open("/home/ableton/.ssh/authorized_keys", "a") as f:
                f.write(key + "\n")
            return self.send(200, "{}")
        self.send(404, "{}")
http.server.ThreadingHTTPServer(("", 80), H).serve_forever()
