import type {
  APIError, Connection, ItemKind, Operation, Pipeline, Selection, State,
} from './types';

// Each selector has a concrete element type, including our native components.
interface Elements {
  '#bootstrap': HTMLScriptElement;
  '#status': HTMLSpanElement;
  '#name': HTMLHeadingElement;
  '#description': HTMLParagraphElement;
  '#external': HTMLPreElement;
  '#requirements': HTMLPreElement;
  '#editor': HTMLTextAreaElement;
  '#questions': HTMLUListElement;
  '#validation': HTMLDivElement;
  '#predictions': HTMLDivElement;
  '#apply': HTMLButtonElement;
  '#save': HTMLButtonElement;
  '#analyze': HTMLButtonElement;
  '#reload': HTMLButtonElement;
  '#mode': HTMLDivElement;
  'dtp-diagram': Diagram;
  'dtp-inspector': Inspector;
}

declare global {
  interface HTMLElementTagNameMap {
    'dtp-diagram': Diagram;
    'dtp-inspector': Inspector;
  }
  interface DocumentEventMap {
    'select-item': CustomEvent<Selection>;
  }
}

function $<K extends keyof Elements>(selector: K): Elements[K] {
  const element = document.querySelector<Elements[K]>(selector);
  if (!element) throw new Error(`Missing element: ${selector}`);
  return element;
}

// Bootstrap and successful API payloads are generated and validated by Go.
const boot = JSON.parse($('#bootstrap').textContent || '{}') as State;
let doc = boot.spec;
let report = boot.analysis;
let issues = boot.issues;
let revision = boot.revision;

const pretty = (value: unknown): string => JSON.stringify(value, null, 2) ?? '';
const errorMessage = (error: unknown): string =>
  error instanceof Error ? error.message : String(error);

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K, text?: string, cls?: string,
): HTMLElementTagNameMap[K] {
  const element = document.createElement(tag);
  if (text !== undefined) element.textContent = text;
  if (cls) element.className = cls;
  return element;
}

function status(message: string, bad = false): void {
  $('#status').textContent = message;
  $('#status').className = bad ? 'error' : '';
}

class Diagram extends HTMLElement {
  set document(data: Pipeline) {
    this.replaceChildren();
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    function make<K extends keyof SVGElementTagNameMap>(
      tag: K, attrs: Record<string, string | number>, text?: string,
    ): SVGElementTagNameMap[K] {
      const element = document.createElementNS(ns, tag);
      for (const [key, value] of Object.entries(attrs)) {
        element.setAttribute(key, String(value));
      }
      if (text !== undefined) element.textContent = text;
      return element;
    }
    const nodes = [
      { id: '$in', type: 'INPUT', description: 'External inputs' },
      ...data.operations,
      { id: '$out', type: 'OUTPUT', description: 'External outputs' },
    ];
    const pos = new Map(nodes.map((node, index) => [node.id, {
      x: 70 + (index % 2) * 300,
      y: 35 + Math.floor(index / 2) * 125,
    }]));
    svg.setAttribute('viewBox', `0 0 680 ${Math.ceil(nodes.length / 2) * 125 + 40}`);
    svg.setAttribute('role', 'group');
    svg.setAttribute('aria-label', 'Pipeline data flow');
    const defs = make('defs', {});
    const marker = make('marker', {
      id: 'arrow', viewBox: '0 0 10 10', refX: 9, refY: 5,
      markerWidth: 6, markerHeight: 6, orient: 'auto-start-reverse',
    });
    marker.append(make('path', { d: 'M 0 0 L 10 5 L 0 10 z', fill: '#74928e' }));
    defs.append(marker);
    svg.append(defs);

    const select = (kind: ItemKind, id: string): void => {
      this.dispatchEvent(new CustomEvent<Selection>('select-item', {
        detail: { kind, id }, bubbles: true,
      }));
    };
    for (const connection of data.connections) {
      const from = pos.get(connection.from.operation === '$pipeline' ? '$in' : connection.from.operation);
      const to = pos.get(connection.to.operation === '$pipeline' ? '$out' : connection.to.operation);
      if (!from || !to) continue;
      const path = make('path', {
        d: `M ${from.x + 105} ${from.y + 64} C ${from.x + 105} ${from.y + 100},${to.x + 105} ${to.y - 35},${to.x + 105} ${to.y}`,
        class: 'edge', 'marker-end': 'url(#arrow)', tabindex: 0, role: 'button',
        'aria-label': `Connection ${connection.id}: ${connection.from.operation}.${connection.from.port} to ${connection.to.operation}.${connection.to.port}`,
      });
      path.append(make('title', {}, `${connection.id}: ${connection.from.port} → ${connection.to.port}`));
      path.onclick = () => select('connections', connection.id);
      path.onkeydown = event => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          select('connections', connection.id);
        }
      };
      svg.append(path, make('text', {
        x: (from.x + to.x) / 2 + 110,
        y: (from.y + to.y) / 2 + 44,
        class: 'edge-label',
      }, connection.id));
    }
    for (const node of nodes) {
      const position = pos.get(node.id);
      if (!position) continue;
      const group = make('g', {
        class: 'node', tabindex: 0, role: 'button',
        'aria-label': `${node.type}: ${node.id}`,
      });
      group.append(
        make('rect', { x: position.x, y: position.y, width: 210, height: 64, rx: 6 }),
        make('text', { x: position.x + 12, y: position.y + 20, class: 'kind' }, node.type),
        make('text', { x: position.x + 12, y: position.y + 43 },
          node.id === '$in' ? 'External inputs' : node.id === '$out' ? 'External outputs' : node.id),
        make('title', {}, node.description),
      );
      group.onclick = () => select('operations', node.id);
      group.onkeydown = event => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          select('operations', node.id);
        }
      };
      svg.append(group);
    }
    this.append(svg);
  }
}
customElements.define('dtp-diagram', Diagram);

class Inspector extends HTMLElement {
  connectedCallback(): void {
    this.append(el('h2', 'Inspector'), el('p',
      'Select an operation or connection to inspect its contract, transport semantics and performance estimate.'));
  }

  inspect(kind: ItemKind, id: string): void {
    this.replaceChildren();
    const item = doc[kind].find(entry => entry.id === id);
    this.append(el('h2', id));
    if (!item) {
      this.append(el('pre', pretty(id === '$in' ? doc.inputs : doc.outputs)));
      return;
    }
    const connection = kind === 'connections' ? doc.connections.find(entry => entry.id === id) : undefined;
    const description = item.description || (connection
      ? `${connection.from.operation}.${connection.from.port} → ${connection.to.operation}.${connection.to.port}`
      : '');
    const area = el('textarea');
    area.value = pretty(item);
    area.setAttribute('aria-label', `${id} properties`);
    this.append(el('p', description), el('label', 'Properties · JSON'), area);
    const apply = el('button', 'Apply properties');
    apply.onclick = () => {
      try {
        // Validate the shape used by the UI before applying a local preview.
        // Full schema and semantic validation still occurs on the Go server.
        const changed: unknown = JSON.parse(area.value);
        const candidate = {
          ...doc,
          [kind]: doc[kind].map(entry => entry === item ? changed : entry),
        };
        const next = previewPipeline(candidate);
        const changedID = (changed as Operation | Connection).id;
        doc = next;
        markDirty();
        draw();
        this.inspect(kind, changedID);
        status('Changes applied locally. Validate & save to persist.');
      } catch (error) {
        status(errorMessage(error), true);
      }
    };
    this.append(apply);
    const prediction = report.entries.find(entry => entry.kind === kind && entry.id === id);
    this.append(el('h2', 'Performance'), el('pre', pretty(
      prediction || { missing: 'Recalculate after editing' },
    )));
    for (const issue of issues.filter(issue => issue.path.includes(id))) {
      this.append(el('p', issue.message, issue.severity));
    }
  }
}
customElements.define('dtp-inspector', Inspector);
document.addEventListener('select-item', event => {
  $('dtp-inspector').inspect(event.detail.kind, event.detail.id);
});

function markDirty(): void {
  report = { entries: [], warnings: ['Specification changed; recalculate estimates.'] };
  issues = [];
}

function draw(): void {
  $('#name').textContent = doc.name;
  $('#description').textContent = doc.description || '';
  $('#external').textContent = pretty({ inputs: doc.inputs, outputs: doc.outputs });
  $('#requirements').textContent = pretty(doc.requirements?.performance || {});
  $('#editor').value = pretty(doc);
  $('#questions').replaceChildren(...(doc.questions || []).map(question => el('li', question)));
  $('dtp-diagram').document = doc;
  $('#validation').replaceChildren(...(issues.length
    ? issues.map(issue => el('div', `${issue.severity.toUpperCase()} · ${issue.path}: ${issue.message}`, `issue ${issue.severity}`))
    : [el('p', 'No reported issues', 'good')]));
  $('#predictions').replaceChildren(
    ...report.warnings.map(warning => el('p', warning, 'warning')),
    ...report.entries.map(entry => {
      const prediction = entry.prediction;
      const text = prediction
        ? `${entry.id} · ${prediction.value === null ? 'Unknown' : prediction.value + ' ' + prediction.unit} · ${prediction.model} · ${prediction.validation_status}\n${prediction.error || ''}\n${prediction.missing?.length ? 'Missing: ' + prediction.missing.join(', ') : ''}\n${(prediction.warnings || []).join('\n')}`
        : `${entry.id} · ${entry.missing}`;
      return el('pre', text, 'prediction');
    }),
  );
}

async function api(
  path: '/api/spec' | '/api/analyze', body: { spec: Pipeline; revision?: string },
): Promise<State> {
  const response = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-DTP-Token': boot.token },
    body: JSON.stringify(body),
  });
  const data: unknown = await response.json();
  if (!response.ok) {
    const failure = data as APIError;
    if (failure.issues) {
      issues = failure.issues;
      draw();
    }
    throw new Error(failure.error || response.statusText);
  }
  return data as State;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function previewPipeline(value: unknown): Pipeline {
  if (!isRecord(value) || typeof value.name !== 'string' ||
      !Array.isArray(value.operations) || !Array.isArray(value.connections)) {
    throw new Error('Expected a pipeline with a name, operations array and connections array');
  }
  for (const operation of value.operations) {
    if (!isRecord(operation) || typeof operation.id !== 'string' ||
        typeof operation.type !== 'string' || typeof operation.description !== 'string') {
      throw new Error('Operations require string id, type and description fields');
    }
  }
  for (const connection of value.connections) {
    if (!isRecord(connection) || typeof connection.id !== 'string' ||
        !isRecord(connection.from) || !isRecord(connection.to) ||
        typeof connection.from.operation !== 'string' || typeof connection.from.port !== 'string' ||
        typeof connection.to.operation !== 'string' || typeof connection.to.port !== 'string' ||
        (connection.description !== undefined && typeof connection.description !== 'string')) {
      throw new Error('Connections require id and explicit from/to operation and port strings');
    }
  }
  if (value.questions !== undefined &&
      (!Array.isArray(value.questions) || !value.questions.every(question => typeof question === 'string'))) {
    throw new Error('questions must be an array of strings');
  }
  // This only checks fields consumed by the preview, not full domain validity.
  return value as unknown as Pipeline;
}

function readEditor(): void {
  const candidate: unknown = JSON.parse($('#editor').value);
  doc = previewPipeline(candidate);
}

$('#apply').onclick = () => {
  try {
    readEditor();
    markDirty();
    draw();
    status('Local preview updated. Validate & save to persist.');
  } catch (error) {
    status(errorMessage(error), true);
  }
};
$('#save').onclick = async () => {
  try {
    readEditor();
    const data = await api('/api/spec', { spec: doc, revision });
    revision = data.revision;
    issues = data.issues;
    report = data.analysis;
    doc = data.spec;
    draw();
    status('Saved atomically.');
  } catch (error) {
    status(errorMessage(error), true);
  }
};
$('#analyze').onclick = async () => {
  try {
    readEditor();
    const data = await api('/api/analyze', { spec: doc });
    issues = data.issues;
    report = data.analysis;
    draw();
    status('Calculated by Go. Changes are not saved.');
  } catch (error) {
    status(errorMessage(error), true);
  }
};
$('#reload').onclick = () => location.reload();
$('#mode').textContent = boot.live ? 'LOCAL / EDITABLE' : 'STANDALONE / SNAPSHOT';
if (!boot.live) {
  $('#save').disabled = true;
  $('#analyze').disabled = true;
  $('#reload').disabled = true;
  status('Snapshot: local preview edits only. Use dtp serve to save or recalculate.');
}
draw();
