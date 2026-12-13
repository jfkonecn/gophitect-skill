import type { Connection } from './types';

export interface Route {
  edges: Connection[];
  steps: string[];
  name: string;
}

export type Estimates = { time?: number; memory?: number };

// Each stack frame owns its outgoing iterator. Only the active branch is
// marked visited, so merged routes and parallel connections stay distinct.
export function* enumeratePaths(connections: Connection[], status: {cycles: boolean}): Generator<Route | null> {
  const outgoing = new Map<string, Connection[]>();
  for (const edge of connections) {
    const source = edge.from.operation;
    if (!outgoing.has(source)) outgoing.set(source, []);
    outgoing.get(source)?.push(edge);
  }
  const edges: Connection[] = [];
  const active = new Set<string>();
  const stack = [(outgoing.get('$pipeline') ?? []).values()];
  let work = 0;
  while (stack.length) {
    // Yield control even on large branches that never reach an output.
    if (++work === 50000) {
      work = 0;
      yield null;
    }
    const next = stack[stack.length - 1]?.next();
    if (!next || next.done) {
      stack.pop();
      const previous = edges.pop();
      if (previous) active.delete(previous.to.operation);
      continue;
    }
    const edge = next.value;
    const target = edge.to.operation;
    if (target === '$pipeline') {
      const route = [...edges, edge];
      const branches = route.filter(e => (outgoing.get(e.from.operation)?.length ?? 0) > 1);
      yield {
        edges: route,
        steps: [...edges.flatMap(e => [e.id, e.to.operation]), edge.id],
        name: branches.map(e => e.from.port).join(' → ') || edge.to.port,
      };
    } else if (active.has(target)) {
      status.cycles = true;
    } else {
      edges.push(edge);
      active.add(target);
      stack.push((outgoing.get(target) ?? []).values());
    }
  }
}

export function pathStats(steps: string[], estimates: Map<string, Estimates>) {
  let time = 0;
  let slowest = -Infinity;
  let memory = -Infinity;
  let slowestID = '';
  let largestID = '';
  const missingTime: string[] = [];
  const missingMemory: string[] = [];
  for (const id of steps) {
    const step = estimates.get(id);
    const ms = step?.time;
    const bytes = step?.memory;
    if (ms == null || !Number.isFinite(ms)) missingTime.push(id);
    else {
      time += ms;
      if (ms > slowest) {
        slowest = ms;
        slowestID = id;
      }
    }
    if (bytes == null || !Number.isFinite(bytes)) missingMemory.push(id);
    else if (bytes > memory) {
      memory = bytes;
      largestID = id;
    }
  }
  return { time, slowest, slowestID, memory, largestID, missingTime, missingMemory };
}
