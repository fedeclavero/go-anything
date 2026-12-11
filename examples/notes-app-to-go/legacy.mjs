import { createServer } from 'node:http';
import { readFileSync } from 'node:fs';

const page = readFileSync(new URL('./page.html', import.meta.url));
const script = readFileSync(new URL('./app.js', import.meta.url));
const notes = [];

function send(response, code, type, body) {
  response.writeHead(code, { 'Content-Type': type });
  response.end(body);
}

function json(response, code, value) {
  const encoded = JSON.stringify(value).replace(/\u2028/g, '\\u2028').replace(/\u2029/g, '\\u2029');
  send(response, code, 'application/json', encoded + '\n');
}

const server = createServer(async (request, response) => {
  const path = request.url.split('?')[0];
  if (request.method === 'GET') {
    if (path === '/') return send(response, 200, 'text/html; charset=utf-8', page);
    if (path === '/app.js') return send(response, 200, 'text/javascript; charset=utf-8', script);
    if (path === '/api/notes') return json(response, 200, notes);
  }
  if (request.method === 'POST' && path === '/api/notes') {
    const chunks = [];
    let length = 0;
    for await (const chunk of request) {
      length += chunk.length;
      if (length <= 160) chunks.push(chunk);
    }
    const body = Buffer.concat(chunks);
    const note = body.toString('utf8');
    if (!length || length > 160 || !Buffer.from(note).equals(body)) {
      return json(response, 400, { error: 'Expected a UTF-8 note of 1 to 160 bytes.' });
    }
    notes.push(note);
    return json(response, 201, { note });
  }
  return send(response, 404, 'text/plain; charset=utf-8', 'not found\n');
});

server.listen(0, '127.0.0.1', () => console.log(server.address().port));
