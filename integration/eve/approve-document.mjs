import assert from 'node:assert/strict';
import { readFile, rename, writeFile } from 'node:fs/promises';
const origin='http://127.0.0.1:19362/eve/v1/session';
const token=(await readFile(process.env.PARADISE_MODEL_TOKEN_FILE,'utf8')).trim();
const binding=process.env.PARADISE_EVE_BINDING_FILE;
const signal=AbortSignal.timeout(85000);
async function post(path, data) {
  const response=await fetch(path,{method:'POST',headers:{Authorization:'Bearer '+token,'Content-Type':'application/json'},body:JSON.stringify(data),signal});
  assert.ok(response.ok, 'Native session request returned '+response.status);
  return response;
}
const {sessionId}=await (await post(origin,{})).json();
assert.ok(typeof sessionId==='string' && sessionId.length>0);
const assignment=JSON.parse(await readFile(binding,'utf8'));
await writeFile(binding+'.new',JSON.stringify({...assignment,eveSession:sessionId}),{mode:0o600});
await rename(binding+'.new',binding);
const url=origin+'/'+encodeURIComponent(sessionId);
await post(url,{message:'Read the assigned document.'});
const stream=await fetch(url+'/stream',{headers:{Authorization:'Bearer '+token},signal});
assert.equal(stream.status,200);
let buffer='', interaction, confirmed=false, settled=false;
const decoder=new TextDecoder();
for await (const chunk of stream.body) {
  buffer+=decoder.decode(chunk,{stream:true});
  assert.ok(buffer.length<2**20);
  let end;
  while ((end=buffer.indexOf('\n'))>=0) {
    const line=buffer.slice(0,end).trim();
    buffer=buffer.slice(end+1);
    if (!line) continue;
    for (const fact of JSON.parse(line).facts ?? []) {
      if (fact.type==='interaction.opened') interaction=fact.data.interactionId;
      if (fact.type==='turn.paused' && !confirmed) {
        assert.ok(interaction, 'Approval did not name its interaction');
        await post(url,{answers:[{interactionId:interaction,optionId:'approve'}]});
        confirmed=true;
      }
      if (fact.type==='turn.settled') {
        assert.ok(confirmed);
        assert.equal(fact.data.outcome,'completed');
        settled=true;
      }
    }
  }
  if (settled) break;
}
assert.ok(settled,'Native document turn did not settle');
console.log('Native Eve paused for approval and completed the approved document turn.');
