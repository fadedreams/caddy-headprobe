import sys, time
from http.server import ThreadingHTTPServer, BaseHTTPRequestHandler

port, delay = int(sys.argv[1]), float(sys.argv[2])

class H(BaseHTTPRequestHandler):
    def do_GET(self):
        time.sleep(delay)
        body = f"{port}\n".encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    def log_message(self, *a):
        pass

ThreadingHTTPServer(("127.0.0.1", port), H).serve_forever()
