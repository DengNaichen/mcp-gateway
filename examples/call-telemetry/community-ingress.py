"""Loopback OTLP relay behind a TLS proxy that overwrites X-Toolroom-Client-IP."""

import http.client
import ipaddress
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MAX_BODY = 256 * 1024
GLOBAL_PER_MINUTE = 300
CLIENT_PER_MINUTE = 60
WINDOW_SECONDS = 60
MAX_CONNECTIONS = 32

lock = threading.Lock()
window = -1
total = 0
clients = {}


def reserve(client):
    global window, total
    minute = int(time.monotonic()) // WINDOW_SECONDS
    with lock:
        if minute != window:
            window = minute
            total = 0
            clients.clear()
        count = clients.get(client, 0)
        if total >= GLOBAL_PER_MINUTE or count >= CLIENT_PER_MINUTE:
            return False
        total += 1
        clients[client] = count + 1
        return True


class Relay(BaseHTTPRequestHandler):
    def setup(self):
        self.request.settimeout(12)
        super().setup()

    def log_message(self, *_):
        # Leave source addresses out of the application logs.
        pass

    def reply(self, status, data=b"", content_type="text/plain"):
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        if self.path != "/community/v1/traces":
            return self.reply(404)
        if self.headers.get_content_type() != "application/x-protobuf":
            return self.reply(415)
        if self.headers.get("Content-Encoding", "identity") != "identity":
            return self.reply(415)
        try:
            address = ipaddress.ip_address(self.headers.get("X-Toolroom-Client-IP", ""))
            size = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            return self.reply(400)
        if size <= 0 or self.headers.get("Transfer-Encoding"):
            return self.reply(400)
        if size > MAX_BODY:
            return self.reply(413)
        client = str(address if address.version == 4 else ipaddress.ip_network((address, 64), strict=False))
        if not reserve(client):
            return self.reply(429)

        connection = http.client.HTTPConnection("127.0.0.1", 4320, timeout=8)
        try:
            body = self.rfile.read(size)
            if len(body) != size:
                return self.reply(400)
            connection.request("POST", "/v1/traces", body, {"Content-Type": "application/x-protobuf"})
            response = connection.getresponse()
            data = response.read(4096)
        except (OSError, http.client.HTTPException):
            return self.reply(503)
        finally:
            connection.close()
        self.reply(response.status, data, response.getheader("Content-Type", "application/x-protobuf"))


class LimitedServer(ThreadingHTTPServer):
    slots = threading.BoundedSemaphore(MAX_CONNECTIONS)

    def process_request(self, request, address):
        if not self.slots.acquire(blocking=False):
            request.settimeout(1)
            try:
                request.sendall(b"HTTP/1.0 503 Service Unavailable\r\nContent-Length: 0\r\n\r\n")
            except OSError:
                pass
            finally:
                self.shutdown_request(request)
            return
        try:
            super().process_request(request, address)
        except Exception:
            self.slots.release()
            raise

    def process_request_thread(self, request, address):
        try:
            super().process_request_thread(request, address)
        finally:
            self.slots.release()


if __name__ == "__main__":
    with LimitedServer(("127.0.0.1", 14320), Relay) as server:
        server.serve_forever()
