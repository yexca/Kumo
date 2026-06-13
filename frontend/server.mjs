import { createReadStream, existsSync, statSync } from 'node:fs';
import { createServer, request as httpRequest } from 'node:http';
import { extname, join, normalize } from 'node:path';

const port = Number(process.env.FRONTEND_PORT || 7651);
const backend = new URL(process.env.BACKEND_URL || 'http://backend:8080');
const root = join(process.cwd(), 'dist');

const types = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.ico': 'image/x-icon'
};

createServer((req, res) => {
  if (req.url.startsWith('/api/') || req.url.startsWith('/i/')) {
    proxy(req, res);
    return;
  }
  serve(req, res);
}).listen(port, '0.0.0.0', () => {
  console.log(`frontend listening on ${port}`);
});

function proxy(req, res) {
  const target = new URL(req.url, backend);
  const upstream = httpRequest(
    target,
    {
      method: req.method,
      headers: {
        ...req.headers,
        host: backend.host,
        'x-forwarded-host': req.headers.host || '',
        'x-forwarded-proto': 'http'
      }
    },
    (upstreamRes) => {
      res.writeHead(upstreamRes.statusCode || 502, upstreamRes.headers);
      upstreamRes.pipe(res);
    }
  );
  upstream.on('error', () => {
    res.writeHead(502, { 'content-type': 'application/json' });
    res.end(JSON.stringify({ error: { code: 'bad_gateway', message: 'Backend is not available.' } }));
  });
  req.pipe(upstream);
}

function serve(req, res) {
  const rawPath = decodeURIComponent(new URL(req.url, 'http://localhost').pathname);
  const candidate = normalize(join(root, rawPath));
  const filePath = candidate.startsWith(root) && existsSync(candidate) && statSync(candidate).isFile()
    ? candidate
    : join(root, 'index.html');
  res.writeHead(200, {
    'content-type': types[extname(filePath)] || 'application/octet-stream',
    'x-content-type-options': 'nosniff',
    'referrer-policy': 'same-origin',
    'x-frame-options': 'DENY',
    'content-security-policy': "default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'"
  });
  createReadStream(filePath).pipe(res);
}
