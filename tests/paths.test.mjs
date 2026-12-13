import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { enumeratePaths, pathStats } from '../web/paths.ts';

const example = JSON.parse(readFileSync(new URL('../examples/create-user.json', import.meta.url)));
test('all six outcomes include their own transfers after branches rejoin', () => {
  const status = {cycles:false};
  const paths = [...enumeratePaths(example.connections, status)];
  assert.equal(status.cycles, false);
  assert.deepEqual(paths.map(p => p.name.split(' → ').at(-1)).sort(),
    ['duplicate', 'failed', 'invalid', 'malformed', 'rejected', 'saved']);
  assert.ok(paths.every(p => p.steps[0] === 'request-in' && p.steps.at(-1) === 'response-out'));
  assert.deepEqual(paths.at(-1).steps, ['request-in', 'receive', 'receive-error',
    'bad-request', 'bad-request-response', 'respond', 'response-out']);
});

test('parallel edges stay distinct, repeated operations and dead ends are skipped', () => {
  const edge = (id, a, b) => ({id,from:{operation:a,port:id},to:{operation:b,port:id}});
  const status = {cycles:false};
  const paths = [...enumeratePaths([edge('in','$pipeline','a'), edge('loop','a','a'),
    edge('dead','a','b'),edge('x','a','$pipeline'),edge('y','a','$pipeline')],status)];
  assert.equal(status.cycles,true);
  assert.deepEqual(paths.map(p=>p.steps),[['in','a','x'],['in','a','y']]);
});

test('time includes transfers, memory uses the largest step, missing metrics stay independent', () => {
  const estimates = new Map([['op',{time:2,memory:10}],['link',{time:3,memory:5}]]);
  const steps = ['op','link'];
  const stats = pathStats(steps,estimates);
  assert.equal(stats.time,5);
  assert.equal(stats.slowestID,'link');
  assert.equal(stats.memory,10);
  assert.equal(stats.largestID,'op');
  estimates.set('op',{memory:0});
  assert.deepEqual(pathStats(steps,estimates).missingTime,['op']);
  assert.deepEqual(pathStats(steps,estimates).missingMemory,[]);
});
