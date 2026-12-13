// Subset of Dagre's browser API used by the pipeline diagram.
interface Point { x: number; y: number }
export class Graph {
  constructor(options: { multigraph: boolean });
  setGraph(options: Record<string, string | number>): void;
  setNode(id: string, size: { width: number; height: number }): void;
  setEdge(v: string, w: string, label: { width: number; height: number; labelpos: string }, name: string): void;
  node(id: string): Point & { width: number; height: number };
  edge(v: string, w: string, name: string): Point & { points: Point[] };
  graph(): { width: number; height: number };
}
export function layout(graph: Graph): void;
