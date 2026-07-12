const http = require('http');

const server = http.createServer((req, res) => {
  const isApi = req.url.startsWith('/api');
  const port = isApi ? 8765 : 8780;

  const options = {
    hostname: '127.0.0.1',
    port,
    path: req.url,
    method: req.method,
    headers: { ...req.headers },
  };
  delete options.headers.host;

  const proxyReq = http.request(options, (proxyRes) => {
    res.writeHead(proxyRes.statusCode, proxyRes.headers);
    proxyRes.pipe(res);
  });

  proxyReq.on('error', (err) => {
    console.error('Proxy error:', err.message);
    res.writeHead(502);
    res.end('Bad Gateway');
  });

  req.pipe(proxyReq);
});

server.listen(9000, () => {
  console.log('Proxy ready on :9000 (web→8780, api→8765)');
});