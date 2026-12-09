// Loopback transport for the fixed native approval exercise. Real inference
// with the same Eve provider is separately qualified in the model cluster.
import {createServer} from 'node:http';
import {readFile} from 'node:fs/promises';
const token = (await readFile(process.env.PARADISE_MODEL_TOKEN_FILE, 'utf8')).trim();
const prefix = '/v1/projects/alpha/model/v1';
createServer(async (request, response) => {
  if (request.headers.authorization !== 'Bearer ' + token) return response.writeHead(403).end();
  if (request.url === prefix + '/models') return response.writeHead(200).end('{"data":[]}');
  if (request.method !== 'POST' || request.url !== prefix + '/chat/completions') return response.writeHead(404).end();
  let body = '';
  for await (const chunk of request) {
    body += chunk;
    if (body.length > 65536) return response.writeHead(413).end();
  }
  const messages = JSON.parse(body).messages;
  const content = messages.some(m => m.role === 'user' && m.content.startsWith('Approved document tool result: '))
    ? 'Document processed.' : 'DOCUMENT_DIGEST';
  response.writeHead(200, {'Content-Type':'application/json'}).end(JSON.stringify({
    id:'known-call',object:'chat.completion',created:1,model:'document',
    choices:[{index:0,message:{role:'assistant',content},finish_reason:'stop'}],
    usage:{prompt_tokens:11,completion_tokens:3,total_tokens:14},
  }));
}).listen(19361, '127.0.0.1');
