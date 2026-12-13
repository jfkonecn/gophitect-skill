import { enumeratePaths, pathStats, type Route, type Estimates } from './paths';
import { Graph, layout } from './vendor/dagre.js';
import type {
  APIError, ModelReference, Connection, ItemKind, Operation, Pipeline, Selection, State,
} from './types';

// Each selector has a concrete element type, including our native components.
interface Elements {
  '#paths': HTMLElement;
  '#all-paths': HTMLButtonElement;
  '#path-rows': HTMLTableSectionElement;
  '#path-count': HTMLSpanElement;
  '#path-cycle': HTMLParagraphElement;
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
  '#reset-layout': HTMLButtonElement;
  '#show-estimates': HTMLInputElement;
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

class PathPanel {
  private selected?: Route;
  private rows: Array<{route: Route; button: HTMLButtonElement; cells: HTMLTableCellElement[]}> = [];
  private estimates = new Map<string, Estimates>();
  private topology = '';
  private continuation = el('button', 'Load more paths');

  constructor() {
    $('#all-paths').onclick = () => this.select();
    $('#paths').append(this.continuation);
  }

  load(connections: Connection[], topology: string): void {
    if (this.topology === topology) {
      this.highlight();
      return;
    }
    this.topology = topology;
    this.rows = [];
    this.select();
    $('#path-rows').replaceChildren();
    const status = {cycles:false};
    const iterator = enumeratePaths(connections, status);
    const loadBatch = () => {
      let done = false;
      for (let i=0; i<100; i++) {
        const next = iterator.next();
        if (next.done) { done = true; break; }
        const route = next.value;
        if (!route) break;
        const row = el('tr');
        const cell = el('td');
        const button = el('button', (this.rows.length + 1) + ' · ' + route.name);
        button.setAttribute('aria-pressed','false');
        button.onclick = () => {
          this.select(this.selected === route ? undefined : route);
          if (this.selected) $('dtp-diagram').scrollIntoView({block:'center'});
        };
        const detail = el('details');
        detail.append(el('summary', (route.edges.length-1) + ' operations · ' + route.edges.length + ' transfers'),
          el('p', route.steps.join(' → ')));
        cell.append(button,detail);
        const cells = [el('td'),el('td'),el('td')];
        row.append(cell,...cells);
        $('#path-rows').append(row);
        this.rows.push({route,button,cells});
      }
      this.continuation.hidden = done;
      $('#path-count').textContent = done && !this.rows.length ? 'No complete input-to-output paths' :
        this.rows.length + (done ? this.rows.length === 1 ? ' path' : ' paths' : ' paths shown · search incomplete');
      $('#path-cycle').textContent = status.cycles ? 'Loops detected. Paths that revisit an operation are excluded.' : '';
      this.update(this.estimates);
    };
    this.continuation.onclick = loadBatch;
    loadBatch();
  }

  update(estimates: Map<string, Estimates>): void {
    this.estimates = estimates;
    for (const {route,cells} of this.rows) {
      const stats = pathStats(route.steps, estimates);
      const missing = (ids: string[]) => 'Unknown · missing ' + ids.join(', ');
      const time = stats.missingTime.length ? missing(stats.missingTime) :
        Number.isFinite(stats.time) ? Number(stats.time.toPrecision(7)) + ' ms' : 'Out of range';
      const slow = stats.missingTime.length ? 'Unknown' : stats.slowestID + ' · ' + compact(stats.slowest,'time');
      const memory = stats.missingMemory.length ? missing(stats.missingMemory) :
        stats.largestID + ' · ' + compact(stats.memory,'memory');
      cells.forEach((cell,i) => { cell.textContent = [time,slow,memory][i] ?? ''; });
    }
  }

  private select(route?: Route): void {
    this.selected = route;
    for (const row of this.rows) row.button.setAttribute('aria-pressed',String(row.route === route));
    $('#all-paths').disabled = !route;
    this.highlight();
  }

  private highlight(): void {
    const ids = new Set(this.selected?.steps);
    ids.add('$in');
    ids.add('$out');
    $('dtp-diagram').querySelectorAll<SVGElement>('[data-id]').forEach(group => {
      group.classList.toggle('off-path', !!this.selected && !ids.has(group.dataset.id ?? ''));
    });
  }
}
const paths = new PathPanel();


let draftEstimates: {id: string; values: Estimates} | undefined;

function estimate(ref: ModelReference | undefined, resource: keyof Estimates): number | undefined {
  if (!ref || ref.version !== '1.0') return;
  const param = (key: string) => ref.parameters?.[key]?.value ?? NaN;
  const n = param('n');
  if (ref.id === 'first-order' && resource === 'time') return param('k') * n;
  const scale = param('scale');
  const x = n / scale;
  let work: number;
  switch (ref.id) {
    case 'clock-memory':
    case resource + '-linear': work = n; break;
    case resource + '-quadratic': work = scale * x ** 2; break;
    case resource + '-logarithmic': work = scale * (Math.log(1 + x) / Math.log(2)); break;
    case resource + '-exponential': work = scale * (2 ** x - 1); break;
    default: return;
  }
  if (resource === 'memory') return Math.ceil(param('fixed_bytes') + work * param('memory_factor'));
  const cycles = param('fixed_cycles') + work * param('cycles_per_byte');
  return cycles / (param('clock') * 1e6) + param('wait');
}

function compact(value: number | undefined, resource: keyof Estimates): string {
  if (value == null || !Number.isFinite(value)) return resource === 'time' ? '— ms' : '— B';
  let amount = value;
  let unit = 'ms';
  if (resource === 'memory') {
    unit = 'B';
    for (const next of ['KiB', 'MiB', 'GiB', 'TiB']) {
      if (amount < 1024) break;
      amount /= 1024;
      unit = next;
    }
  } else if (value >= 1000) {
    amount /= 1000;
    unit = 's';
  } else if (value > 0 && value < 1) {
    amount *= value < 0.001 ? 1e6 : 1000;
    unit = value < 0.001 ? 'ns' : 'µs';
  }
  return Number(amount.toPrecision(3)) + ' ' + unit;
}

type Point = { x: number; y: number };

class Diagram extends HTMLElement {
  private metrics = new Map<string, { label: SVGTextElement; values: Estimates }>();

  refreshEstimates(): void {
    const estimates = new Map<string, Estimates>();
    for (const [id, metric] of this.metrics) {
      const values = draftEstimates?.id === id ? draftEstimates.values : metric.values;
      estimates.set(id, values);
      metric.label.textContent = compact(values.time, 'time') + ' · ' + compact(values.memory, 'memory');
    }
    paths.update(estimates);
  }

  private offsets = new Map<string, Point>();
  private topology = '';

  resetLayout(): void {
    this.offsets.clear();
    this.document = doc;
    this.scrollTo(0, 0);
    highlight();
  }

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
    this.metrics.clear();
    const entries = new Map(report.entries.map(entry => [entry.id, entry]));
    const addMetric = (item: Operation | Connection, x: number, y: number) => {
      const entry = entries.get(item.id);
      const label = make('text', { class: 'metric', x, y });
      const time = entry?.prediction;
      const memory = entry?.memory;
      this.metrics.set(item.id, {label, values: {
        time: time ? (time.unit === 'ms' ? time.value ?? undefined : undefined) : estimate(item.model, 'time'),
        memory: memory ? memory.value ?? undefined : time?.memory_bytes ??
          estimate(item.memory_model ?? (item.model?.id === 'clock-memory' ? item.model : undefined), 'memory'),
      }});
      return label;
    };
    const nodes = [
      { id: '$in', type: 'INPUT', description: 'External inputs' },
      ...data.operations,
      { id: '$out', type: 'OUTPUT', description: 'External outputs' },
    ];
    const graph = new Graph({ multigraph: true });
    graph.setGraph({ rankdir: 'TB', nodesep: 22, ranksep: 48, marginx: 18, marginy: 18 });
    const ids = new Set(nodes.map(node => node.id));
    const width = 168, height = 78;
    for (const node of nodes) graph.setNode('v:' + node.id, { width, height });
    const links = data.connections.flatMap(connection => {
      const from = connection.from.operation === '$pipeline' ? '$in' : connection.from.operation;
      const to = connection.to.operation === '$pipeline' ? '$out' : connection.to.operation;
      if (!ids.has(from) || !ids.has(to)) return [];
      const label = connection.from.port;
      graph.setEdge('v:' + from, 'v:' + to, {
        width: Math.max(134, label.length * 7 + 16), height: 38, labelpos: 'c',
      }, connection.id);
      return [{ connection, from, to, label }];
    });
    const topology = JSON.stringify([Array.from(ids), links.map(l => [l.connection.id, l.from, l.to, l.label, l.connection.to.port])]);
    if (this.topology !== topology) this.offsets.clear();
    this.topology = topology;
    const offset = (id: string) => this.offsets.get(id) ?? {x:0, y:0};
    const place = (group: SVGGElement, id: string) => {
      const delta = offset(id);
      group.setAttribute('transform', `translate(${delta.x} ${delta.y})`);
    };
    const incident = new Map<string, Array<() => void>>();
    for (const id of ids) incident.set(id, []);
    layout(graph);
    const size = graph.graph();
    svg.setAttribute('viewBox', `0 0 ${size.width} ${size.height}`);
    svg.style.minWidth = Math.round(size.width * 0.84) + 'px';
    svg.style.maxWidth = Math.round(size.width * 1.25) + 'px';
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
      if (suppressClick) return;
      this.dispatchEvent(new CustomEvent<Selection>('select-item', {
        detail: { kind, id }, bubbles: true,
      }));
    };
    const labels = make('g', {});
    for (const { connection, from, to, label } of links) {
      const edge = graph.edge('v:' + from, 'v:' + to, connection.id);
      const path = make('polyline', {
        class: 'edge', 'data-id': connection.id, 'marker-end': 'url(#arrow)',
      });
      svg.append(path);
      const group = make('g', {
        class: 'link', role: 'button', tabindex: 0, 'data-id': connection.id,
        'aria-label': `Connection ${connection.id}: ${connection.from.port} to ${connection.to.port}`,
      });
      const metric = addMetric(connection, 0, 0);
      const hit = make('polyline', { class: 'hit' });
      const caption = make('text', { class: 'edge-label' }, label);
      group.append(make('title', {}, `${connection.id}: ${connection.from.port} → ${connection.to.port}`), hit, caption, metric);
      const update = () => {
        const a = offset(from), b = offset(to);
        // Blend endpoint movements along the original Dagre route, including
        // its bends for parallel links and loops. Never accumulate rounding.
        const points = edge.points.map((p, i) => {
          const t = i / (edge.points.length - 1);
          return {x: p.x + a.x * (1-t) + b.x*t, y: p.y + a.y * (1-t) + b.y*t};
        });
        const attach = (id: string, delta: Point, end: number, next: number) => {
          const node = graph.node('v:' + id);
          const adjacent = points[next];
          if (!adjacent) return;
          const x = node.x + delta.x, y = node.y + delta.y;
          const dx = adjacent.x - x, dy = adjacent.y - y;
          const k = Math.max(Math.abs(dx)/(width/2), Math.abs(dy)/(height/2));
          if (k > 0) points[end] = {x:x + dx/k, y:y + dy/k};
        };
        if (a.x !== b.x || a.y !== b.y) {
          attach(from, a, 0, 1);
          attach(to, b, points.length-1, points.length-2);
        }
        const route = points.map(p => `${p.x},${p.y}`).join(' ');
        path.setAttribute('points', route);
        hit.setAttribute('points', route);
        caption.setAttribute('x', String(edge.x + (a.x + b.x)/2));
        caption.setAttribute('y', String(edge.y - 3 + (a.y + b.y)/2));
        metric.setAttribute('x', String(edge.x + (a.x + b.x)/2));
        metric.setAttribute('y', String(edge.y + 12 + (a.y + b.y)/2));
      };
      for (const id of new Set([from, to])) incident.get(id)?.push(update);
      update();
      group.onclick = () => select('connections', connection.id);
      group.onkeydown = event => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          suppressClick = false;
          select('connections', connection.id);
        }
      };
      labels.append(group);
    }
    svg.append(labels);
    const operations = new Map(data.operations.map(op => [op.id, op]));
    for (const node of nodes) {
      const operation = operations.get(node.id);
      const position = graph.node('v:' + node.id);
      if (!position) continue;
      const group = make('g', {
        class: 'node', 'data-id': node.id, tabindex: 0, role: 'button',
        'aria-label': `${node.type}: ${node.id}`,
      });
      group.append(
        make('rect', { x: position.x - width / 2, y: position.y - height / 2, width, height, rx: 7 }),
        make('text', { x: position.x, y: position.y - (operation ? 19 : 8), class: 'kind' }, node.type),
        make('text', { x: position.x, y: position.y + (operation ? 1 : 13) },
          node.id === '$in' ? 'External inputs' : node.id === '$out' ? 'External outputs' : node.id.length > 19 ? node.id.slice(0, 18) + '…' : node.id),
        make('title', {}, node.description),
      );
      if (operation) group.append(addMetric(operation, position.x, position.y + 22));
      group.onclick = () => select('operations', node.id);
      group.onkeydown = event => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          suppressClick = false;
          select('operations', node.id);
        }
      };
      place(group, node.id);
      svg.append(group);
    }
    this.append(svg);
    paths.load(links.map(link => link.connection), topology);
    this.refreshEstimates();
    let drag: {
      pointer: number; startX: number; startY: number; left: number; top: number;
      node: SVGGElement | null; initial: Point; moved: boolean;
    } | undefined;
    let suppressClick = false;
    this.onpointerdown = event => {
      if (event.button !== 0 || !event.isPrimary || drag) return;
      suppressClick = false;
      if (!(event.target instanceof Element)) return;
      const node = event.target.closest<SVGGElement>('.node');
      drag = {
        pointer: event.pointerId, startX: event.clientX, startY: event.clientY,
        left: this.scrollLeft, top: this.scrollTop, node, moved: false,
        initial: offset(node?.dataset.id ?? ''),
      };
    };
    this.onpointermove = event => {
      if (!drag || event.pointerId !== drag.pointer) return;
      const dx = event.clientX - drag.startX;
      const dy = event.clientY - drag.startY;
      if (!drag.moved) {
        if (Math.hypot(dx, dy) < 4) return;
        this.setPointerCapture(event.pointerId);
        drag.moved = true;
        suppressClick = true;
        this.classList.add('dragging');
      }
      const id = drag.node?.dataset.id;
      if (!id || !drag.node) {
        this.scrollTo(drag.left - dx, drag.top - dy);
        return;
      }
      const matrix = svg.getScreenCTM();
      if (!matrix) return;
      const origin = graph.node('v:' + id);
      const x = Math.max(width/2 + 3, Math.min(size.width - width/2 - 3,
        origin.x + drag.initial.x + dx / matrix.a));
      const y = Math.max(height/2 + 3, Math.min(size.height - height/2 - 3,
        origin.y + drag.initial.y + dy / matrix.d));
      this.offsets.set(id, { x: x - origin.x, y: y - origin.y });
      place(drag.node, id);
      for (const update of incident.get(id) ?? []) update();
    };
    const finish = (event: PointerEvent) => {
      if (event.pointerId !== drag?.pointer) return;
      drag = undefined;
      this.classList.remove('dragging');
    };
    this.onpointerup = finish;
    this.onpointercancel = finish;
    this.onlostpointercapture = finish;
    this.onpointerleave = event => {
      if (!drag?.moved) finish(event);
    };

  }
}
customElements.define('dtp-diagram', Diagram);
$('#show-estimates').onchange = () => {
  $('dtp-diagram').classList.toggle('hide-estimates', !$('#show-estimates').checked);
};
$('#reset-layout').onclick = () => $('dtp-diagram').resetLayout();

let selected: Selection | undefined;

function highlight(): void {
  for (const group of Array.from(document.querySelectorAll<SVGGElement>('dtp-diagram g[data-id]'))) {
    group.classList.toggle('selected', group.dataset.id === selected?.id);
  }
}

const curves = {
  linear: 'First order · linear',
  quadratic: 'Second order · quadratic',
  logarithmic: 'Logarithmic',
  exponential: 'Exponential',
};

function calculator(item: Operation | Connection): HTMLElement {
  const panel = el('section', undefined, 'calculator');
  const values: Estimates = {};
  draftEstimates = {id: item.id, values};
  const apply = el('button', boot.live ? 'Apply & recalculate' : 'Apply to preview');
  const reset = el('button', 'Reset inputs');
  const legacy = item.model?.id === 'clock-memory' && item.model.version === '1.0';
  const pending = new Map<'model' | 'memory_model', ModelReference | undefined>();
  const invalid = new Set<string>();

  function section(field: 'model' | 'memory_model', resource: 'time' | 'memory'): void {
    const title = resource === 'time' ? 'Clock time' : 'Working memory';
    const current = legacy ? item.model : item[field];
    const initial = legacy ? resource + '-linear@1.0' :
      current ? current.id + '@' + current.version : '';
    const choice = el('select');
    choice.setAttribute('aria-label', title + ' model');
    choice.add(new Option('No model', ''));
    const options = new Map<string, string>();
    for (const [curve, label] of Object.entries(curves)) {
      const key = resource + '-' + curve + '@1.0';
      choice.add(new Option(label, key));
      options.set(key, curve);
    }
    for (const m of boot.models || []) {
      const key = m.id + '@' + m.version;
      if (options.has(key) || key === 'clock-memory@1.0' ||
          (resource === 'memory') !== (m.output_unit === 'byte')) continue;
      choice.add(new Option(key, key));
    }
    choice.value = initial;
    const fields = el('div');
    panel.append(el('h3', title), choice, fields);
    const draft = new Map<string, string>();
    function configure(): void {
      fields.replaceChildren();
      invalid.delete(field);
      const model = boot.models?.find(m => m.id + '@' + m.version === choice.value);
      if (!model) {
        pending.set(field, undefined);
        values[resource] = undefined;
        $('dtp-diagram').refreshEstimates();
        apply.disabled = invalid.size > 0;
        return;
      }
      const curve = options.get(choice.value);
      const controls = el('div', undefined, 'inputs');
      const inputs = Object.entries(model.parameters).map(([name, meta]) => {
        const q = current?.parameters?.[name];
        const original = q?.unit === meta.unit ? q : undefined;
        const input = el('input');
        input.type = 'number';
        input.step = 'any';
        if (meta.minimum != null) input.min = String(meta.minimum);
        const key = name + ':' + meta.unit;
        input.value = draft.get(key) ?? String(original ? original.value ?? '' :
          curve && name === 'scale' ? 256 : '');
        input.placeholder = 'Unknown';
        const label = el('label', name + ' · ' + meta.unit);
        label.title = meta.description;
        label.append(input);
        controls.append(label);
        return {name, input, meta, original, key};
      });
      const result = el('output');
      const note = el('small');
      fields.append(result, el('p', model.description), controls, note);
      const preview = (): void => {
        const parameters = Object.fromEntries(inputs.map(({name,input,meta,original,key}) => {
          draft.set(key,input.value);
          return [name, original?.value === input.valueAsNumber ? original :
            {value:input.valueAsNumber,unit:meta.unit,status:'estimated' as const}];
        }));
        const same = initial === choice.value && !legacy;
        pending.set(field, { ...(same ? current : {}), id:model.id, version:model.version, parameters });
        values[resource] = undefined;
        let bad = inputs.some(({input}) => !input.validity.valid || input.value === '');
        const outside = inputs.some(({input,meta}) =>
          meta.validated_maximum != null && input.valueAsNumber > meta.validated_maximum);
        note.textContent = model.validation_status + (outside ? ' · Outside model range' : ' · Applicability unconfirmed');
        if (bad) {
          result.value = 'Enter valid values for all inputs';
        } else if (curve || choice.value === 'first-order@1.0') {
          const value = estimate(pending.get(field), resource) ?? NaN;
          values[resource] = value;
          bad = !Number.isFinite(value);
          result.value = bad ? 'Result out of range' : resource === 'memory' ?
            value + ' bytes' : Number(value.toPrecision(10)) + ' ms';
        } else {
          const entry = report.entries.find(e => e.id === item.id);
          const prediction = field === 'model' ? entry?.prediction : entry?.memory;
          const unchanged = same && inputs.every(({input,original}) => original?.value === input.valueAsNumber);
          if (unchanged && prediction?.unit === model.output_unit &&
              (resource === 'memory' || prediction.unit === 'ms')) values[resource] = prediction.value ?? undefined;
          result.value = unchanged && prediction?.value != null ? prediction.value + ' ' + prediction.unit :
            boot.live ? 'Apply to calculate in Go' : 'Use dtp serve to calculate this model';
          bad = !boot.live && !unchanged;
        }
        $('dtp-diagram').refreshEstimates();
        if (bad) invalid.add(field);
        else invalid.delete(field);
        apply.disabled = invalid.size > 0;
      };
      for (const {input} of inputs) input.oninput = preview;
      preview();
    }
    choice.onchange = configure;
    configure();
  }

  section('model', 'time');
  section('memory_model', 'memory');
  panel.append(apply, reset);
  reset.onclick = () => panel.replaceWith(calculator(item));
  apply.onclick = () => {
    if ($('#editor').value !== pretty(doc)) {
      status('Apply your pending JSON edits first.', true);
      return;
    }
    for (const [field, ref] of pending) {
      if (ref) item[field] = ref;
      else delete item[field];
    }
    markDirty();
    draw();
    if (boot.live) $('#analyze').click();
    else status('Applied locally. Use dtp serve to save.');
  };
  return panel;
}

class Inspector extends HTMLElement {
  connectedCallback(): void {
    this.append(el('h2', 'Inspector'), el('p',
      'Select an operation or connection to inspect its contract, transport semantics and performance estimate.'));
  }

  inspect(kind: ItemKind, id: string): void {
    this.replaceChildren();
    draftEstimates = undefined;
    $('dtp-diagram').refreshEstimates();
    selected = { kind, id };
    highlight();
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
    this.append(calculator(item), el('p', description));
    const details = el('details');
    details.append(el('summary', 'Properties · JSON'), area);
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
    details.append(apply);
    this.append(details);
    const prediction = report.entries.find(entry => entry.kind === kind && entry.id === id);
    const performance = el('details');
    this.append(performance);
    performance.append(el('summary', 'Analysis details'), el('pre', pretty(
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
  if (selected && !selected.id.startsWith('$') && !doc[selected.kind].some(item => item.id === selected?.id)) selected = undefined;
  if (!selected) {
    const kind = doc.operations.some(op => op.model || op.memory_model) ? 'operations' : 'connections';
    const first = doc[kind].find(item => item.model || item.memory_model);
    if (first) selected = { kind, id: first.id };
  }
  if (selected) $('dtp-inspector').inspect(selected.kind, selected.id);
  else $('dtp-inspector').replaceChildren(el('p', 'Select a node or connection to explore equations.'));

  $('#validation').replaceChildren(...(issues.length
    ? issues.map(issue => el('div', `${issue.severity.toUpperCase()} · ${issue.path}: ${issue.message}`, `issue ${issue.severity}`))
    : [el('p', 'No reported issues', 'good')]));
  $('#predictions').replaceChildren(
    ...report.warnings.map(warning => el('p', warning, 'warning')),
    ...report.entries.map(entry => {
      const estimates = [entry.prediction, entry.memory].flatMap(p => {
        if (!p) return [];
        const value = p.value == null ? 'Unknown' : Number(p.value.toPrecision(10)) + ' ' + p.unit;
        const memory = p.memory_bytes == null ? '' : ' · ' + p.memory_bytes + ' bytes';
        return [value + memory + ' · ' + p.model + ' · ' + p.validation_status,
          p.error, p.missing?.length ? 'Missing: ' + p.missing.join(', ') : '', ...(p.warnings || [])];
      });
      const text = [entry.id, entry.missing, ...estimates].filter(Boolean).join('\n');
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
  status('Bundled equation previews run locally. Use dtp serve for other models and saving.');
}
draw();
