import { createServer } from 'node:http';

const server = createServer((request, response) => {
  if (request.url.split('?')[0] !== '/echo') {
    response.writeHead(404, { 'Content-Type': 'text/plain' });
    return response.end('not found\n');
  }
  if (request.method !== 'POST') {
    response.writeHead(405, { 'Content-Type': 'text/plain', Allow: 'POST' });
    return response.end('method not allowed\n');
  }
  response.writeHead(200, { 'Content-Type': 'application/octet-stream' });
  request.pipe(response);
});

server.listen(0, '127.0.0.1', () => console.log(server.address().port));
