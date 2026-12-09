import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
const text=await readFile(process.argv[2],'utf8');
const marker='{"schema":"paradise.eve-observation/v1"';
const rows=text.split('\n').filter(line=>line.includes(marker)).map(line=>JSON.parse(line.slice(line.indexOf(marker))));
for (const operation of ['invoke_agent','execute_tool','chat']) {
  assert.ok(rows.some(row=>row.operation===operation && row.outcome==='completed'),'No completed '+operation+' measurement');
}
for (const row of rows) {
  assert.ok(Object.keys(row).every(key=>['schema','operation','outcome','durationMs','inputTokens','outputTokens'].includes(key)));
  assert.ok(Number.isFinite(row.durationMs) && row.durationMs>=0);
  if (row.operation==='chat') assert.deepEqual([row.inputTokens,row.outputTokens],[11,3]);
}
