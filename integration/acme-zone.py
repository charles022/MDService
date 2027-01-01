"""Loopback-only Cloudflare TXT subset and authoritative DNS for Pebble."""
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
from pathlib import Path
import secrets
import ssl
import time
from urllib.parse import parse_qs, urlsplit
from urllib.request import urlopen

from dnslib import A, NS, QTYPE, RCODE, RR, SOA, TXT
from dnslib.server import BaseResolver, DNSLogger, DNSServer

zone = 'mdservice.test'
names = {'_acme-challenge.' + name + '.' + zone for name in ('files', 'media')}
zone_id = secrets.token_hex(16)
route = '/client/v4/zones/' + zone_id + '/dns_records'
token = Path('/test/token').read_text()
records = {}
created = deleted = 0


class DNS(BaseResolver):
    def __init__(self, stale=False):
        self.stale = stale

    def resolve(self, request, handler):
        result = request.reply()
        name = str(request.q.qname).lower().rstrip('.')
        answer = None
        match request.q.qtype:
            case QTYPE.SOA if name == zone:
                answer = SOA('localhost.', 'hostmaster.' + zone, (1, 60, 60, 60, 0))
            case QTYPE.NS if name == zone:
                answer = NS('localhost.')
            case QTYPE.A if name == 'localhost':
                answer = A('127.0.0.1')
            case QTYPE.TXT if name in names:
                if self.stale:
                    result.header.aa = 0
                    result.header.rcode = RCODE.NXDOMAIN
                    return result
                for data in records.copy().values():
                    if data['name'] == name:
                        answer = TXT(data['content'].strip('"'))
        if answer:
            result.add_answer(RR(request.q.qname, request.q.qtype, ttl=0, rdata=answer))
        return result


class Cloudflare(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, result):
        response = json.dumps(dict(success=True, result=result)).encode()
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(response)))
        self.end_headers()
        self.wfile.write(response)

    def allowed(self):
        if Path('/test/offline').exists():
            self.send_error(503)
            return False
        if self.headers.get('Authorization') == 'Bearer ' + token:
            return True
        self.send_error(403)
        return False

    def do_GET(self):
        if not self.allowed():
            return
        url = urlsplit(self.path)
        if url.path != '/client/v4/zones' or parse_qs(url.query).get('name') != [zone]:
            return self.send_error(404)
        self.reply([dict(name=zone, id=zone_id, status='active')])

    def do_POST(self):
        global created
        if not self.allowed():
            return
        if self.path != route:
            return self.send_error(404)
        payload = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        if payload.get('name') not in names or payload.get('type') != 'TXT' or payload.get('ttl', 0) < 120:
            return self.send_error(400)
        key = secrets.token_hex(16)
        records[key] = dict(payload, id=key)
        created += 1
        save_counts()
        self.reply(records[key])

    def do_DELETE(self):
        global deleted
        if not self.allowed():
            return
        key = self.path.removeprefix(route + '/')
        if key not in records:
            return self.send_error(404)
        del records[key]
        deleted += 1
        save_counts()
        self.reply(dict(id=key))


def save_counts():
    Path('/test/counts').write_text(json.dumps([created, deleted, len(records)]))


# Never import Pebble's generated root into the host's trust store.
context = ssl.create_default_context(cafile='/test/endpoint.crt')
for attempt in range(60):
    try:
        with urlopen('https://127.0.0.1:15000/roots/0', context=context, timeout=2) as response:
            Path('/test/issuer.pem').write_bytes(response.read())
        break
    except OSError:
        time.sleep(0.25)
else:
    raise SystemExit('ACME test server unavailable.')

for tcp in (True, False):
    DNSServer(DNS(), address='127.0.0.1', tcp=tcp, logger=DNSLogger(log='error')).start_thread()
    # The recursive resolver still caches NXDOMAIN after the authority has the new TXT.
    DNSServer(DNS(stale=True), address='127.0.0.2', tcp=tcp, logger=DNSLogger(log='error')).start_thread()
server = HTTPServer(('127.0.0.1', 8080), Cloudflare)
save_counts()
server.serve_forever()
