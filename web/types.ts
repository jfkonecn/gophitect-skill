// Browser-facing views of the JSON contracts. Go remains the runtime validator.
// Extension properties are unknown rather than any, and remain in edited JSON.
export interface Extensible {
  [key: string]: unknown;
}

export interface Quantity extends Extensible {
  value: number | null;
  unit: string;
  status: 'known' | 'estimated' | 'unknown';
}

export interface Port extends Extensible {
  id: string;
  type: string;
  description?: string;
  required?: boolean;
}

export interface ModelReference extends Extensible {
  id: string;
  version: string;
  parameters: Record<string, Quantity>;
}

interface CodeReference extends Extensible {
  name: string;
  status: 'existing' | 'new' | 'unknown';
}

interface Implementation extends Extensible {
  file: CodeReference;
  class?: CodeReference;
  function?: CodeReference;
  note?: string;
}

export interface TestCase extends Extensible {
  name: string;
  file: CodeReference;
  function: CodeReference;
  setup?: string;
  action: string;
  expected: string;
}

interface TestPlan extends Extensible {
  setup?: string;
  cases: TestCase[];
}

export interface Operation extends Extensible {
  preconditions?: string;
  verification?: string;
  rollback?: string;
  id: string;
  type: string;
  description: string;
  inputs: Port[];
  outputs: Port[];
  constraints?: string[];
  errors?: string[];
  side_effects?: string[];
  algorithm?: string;
  tests?: TestPlan;
  implementation_details?: string;
  implementation?: Implementation[];
  model?: ModelReference;
  memory_model?: ModelReference;
}

export interface Endpoint extends Extensible {
  operation: string;
  port: string;
}

export interface Connection extends Extensible {
  id: string;
  from: Endpoint;
  to: Endpoint;
  description?: string;
  condition?: { outcome: string; description?: string };
  delivery?: string;
  ordering?: string;
  ownership?: string;
  buffer?: { capacity: number | null; unit: string };
  tests?: TestPlan;
  implementation_details?: string;
  implementation?: Implementation[];
  model?: ModelReference;
  memory_model?: ModelReference;
}

export interface Pipeline extends Extensible {
  kind?: 'pipeline' | 'migration';
  from_plan?: string;
  to_plan?: string;
  version: string;
  id: string;
  name: string;
  description?: string;
  inputs: Port[];
  outputs: Port[];
  operations: Operation[];
  connections: Connection[];
  requirements?: {
    functional?: string[];
    performance?: Record<string, Quantity>;
  };
  invariants?: string[];
  assumptions?: string[];
  questions?: string[];
}

export type ItemKind = 'operations' | 'connections';
export interface Selection { kind: ItemKind; id: string }

export interface Issue {
  severity: 'error' | 'warning';
  path: string;
  message: string;
}

export interface Prediction {
  memory_bytes?: number;
  model: string;
  parameters: Record<string, Quantity>;
  value: number | null;
  unit: string;
  applicability: string;
  validation_status: string;
  missing: string[] | null;
  warnings: string[] | null;
  error?: string;
}

export interface Report {
  entries: {
    id: string;
    kind: ItemKind;
    prediction?: Prediction;
    memory?: Prediction;
    missing?: string;
  }[];
  warnings: string[];
}

export interface State {
  plans?: {file:string; migration:boolean}[];
  plan?: string;
  models: { output_unit: string; id: string; version: string; description: string; validation_status: string; parameters: Record<string, { unit: string; description: string; minimum?: number; validated_maximum?: number }> }[];
  spec: Pipeline;
  analysis: Report;
  issues: Issue[];
  revision: string;
  token: string;
  live: boolean;
}

export interface APIError {
  error?: string;
  issues?: Issue[];
}
