// Shapes of the backend responses. Keep in step with internal/server.

export interface AddressRange {
  from: string;
  to: string;
}

export interface Subnet {
  name: string;
  cidr: string;
  dhcp: AddressRange | null;
  reserved: (AddressRange & { label: string })[];
}

export interface ZoneInfo {
  name: string;
  file: string;
  key: string;
  /** The Corefile names a file that the ConfigMap does not have. */
  missing: boolean;
}

export interface PanelConfig {
  version: string;
  fake: boolean;
  readOnly: boolean;
  cluster: string;
  namespace: string;
  configMap: string;
  deployment: string;
  /** Display name of the upstream, usually empty. */
  upstream: string;
  zones: ZoneInfo[];
  subnets: Subnet[];
  /** Entries of the hosts plugin. */
  hosts: { ip: string; names: string[] }[];
  /** Set when the zones could not be determined. */
  corefileProblem: CorefileProblem | null;
  /** null when nothing suggests that Argo CD manages the ConfigMap. */
  argoCD: ArgoCD | null;
}

export interface Pod {
  name: string;
  node: string;
  image: string;
  phase: string;
  /** Why the container does not run, e.g. "CrashLoopBackOff". */
  reason: string;
  /** The pod was asked to end. */
  stopping: boolean;
  ready: boolean;
  restarts: number;
  created: string;
}

export interface Status {
  pods: Pod[];
}

export type RecordType = 'A' | 'AAAA' | 'CNAME' | 'TXT' | 'MX' | 'SRV' | 'NS';

export interface ZoneRecord {
  /** Relative to the zone; "@" is the zone itself. */
  name: string;
  type: RecordType;
  value: string;
  /** null: the zone's default applies. */
  ttl: number | null;
}

export interface Zone {
  name: string;
  resourceVersion: string;
  serial: number;
  nextSerial: number;
  defaultTTL: number;
  records: ZoneRecord[];
  /** Records the panel keeps but does not edit. Names are absolute. */
  preserved: { name: string; type: string }[];
  /** What a save drops from the file. */
  losses: ('comments' | 'generate')[];
  /** Several zones use the same file, so it cannot be edited. */
  shared: boolean;
}

export type Problem =
  | 'name'
  | 'type'
  | 'value'
  | 'ttl'
  | 'cname_apex'
  | 'cname_exists'
  | 'other_records'
  | 'duplicate';

export interface ArgoCD {
  /** "likely": the label could also come from Helm. */
  certainty: 'certain' | 'likely';
  application: string;
}

/** Something that keeps CoreDNS from loading the Corefile. */
export interface CorefileProblem {
  code: 'syntax' | 'unclosed' | 'extra_brace' | 'import' | 'empty' | 'unknown' | 'duplicate';
  /** 0 when it concerns the whole file. */
  line: number;
  /** A plugin, an address, a file or the parser's message. */
  detail: string;
}

export interface Step {
  name: string;
  args: string;
  line: number;
  /** False when the standard CoreDNS build has no such plugin. */
  known: boolean;
  /** Never decides what the answer is. */
  supporting: boolean;
  /** Runs before a plugin that is written above it. */
  moved: boolean;
}

export interface CorefileAnalysis {
  /** The CoreDNS version the plugin order comes from. */
  pluginsVersion: string;
  /** Empty when the text cannot be parsed. */
  blocks: { label: string; line: number; zones: string[]; chain: Step[] }[];
  problems: CorefileProblem[];
  /** Whether the text has the reload plugin. */
  reload: boolean;
}

export interface Corefile {
  text: string;
  resourceVersion: string;
  analysis: CorefileAnalysis;
}

export type StepState = 'pass' | 'answer' | 'error' | 'unsure' | 'skip';

export interface TraceStep {
  plugin: string;
  args: string;
  line: number;
  state: StepState;
  /** Code that lib/trace.ts turns into a sentence. */
  reason: string;
  value?: string;
}

export type PredictionKind =
  | 'answer'
  | 'cname'
  | 'nodata'
  | 'nxdomain'
  | 'referral'
  | 'forward'
  | 'servfail'
  | 'refused'
  | 'unknown';

export interface Prediction {
  /** Plugin that writes the response; "" when none does. */
  by: string;
  kind: PredictionKind;
  /** "" when another server decides. */
  rcode: string;
  authoritative: boolean;
  certain: boolean;
  answer: string[];
  authority: string[];
  additional: string[];
  /** The answer goes on with records of another server. */
  partial: boolean;
  target?: string;
  /** Longest time the cache keeps the response, 0 without cache. */
  cache: number;
  /** TTL of a fresh response after the cache capped it, 0 when unknown. */
  freshTtl: number;
  /** Missing record that "Dodaj rekord" would add. */
  zone?: string;
  rel?: string;
}

export interface Analysis {
  name: string;
  type: string;
  block: { label: string; zone: string; line: number } | null;
  steps: TraceStep[];
  prediction: Prediction;
}

export interface DNSResponse {
  server: string;
  rcode: string;
  flags: string[];
  answer: string[];
  authority: string[];
  additional: string[];
  milliseconds: number;
  tcp: boolean;
}

export interface Comparison {
  same: boolean;
  rcode: { predicted: string; actual: string } | null;
  authoritative: { predicted: string; actual: string } | null;
  missing: string[];
  extra: string[];
  cache: 'none' | 'hit' | 'miss' | 'unknown';
  /** Seconds the cache has held the response, for "hit". */
  age: number;
}

export interface TraceResult {
  /** null when the saved Corefile is broken; corefile says why. */
  analysis: Analysis | null;
  corefile?: CorefileProblem;
  /** null when CoreDNS could not be asked; queryError says why. */
  response: DNSResponse | null;
  queryError?: 'no_server' | 'timeout' | 'unreachable';
  server: string;
  comparison: Comparison | null;
}

/** Where an answer came from. */
export type AnswerSource = 'local' | 'cache' | 'upstream';

/** One line of the CoreDNS query log. */
export interface LoggedQuery {
  id: number;
  time: string;
  pod: string;
  client: string;
  name: string;
  type: string;
  proto: string;
  rcode: string;
  authoritative: boolean;
  milliseconds: number;
  source: AnswerSource;
  /** The log does not name the upstream, so source is an estimate. */
  guessed: boolean;
  /** false for lines from before the panel was listening. */
  live: boolean;
}

export type FeedStatus = 'waiting' | 'ok' | 'off' | 'local' | 'forbidden' | 'failed' | 'no_pods';

/** One source of data: the query log or the metrics. */
export interface Feed {
  status: FeedStatus;
  /** Server blocks without the plugin. */
  missing: string[];
}

export interface TrafficState {
  problem: '' | 'corefile' | 'cluster';
  upstreams: string[];
  log: Feed;
  metrics: Feed;
  /** false when the log cannot tell which queries went to an upstream. */
  upstreamLogged: boolean;
  /** Per minute, from the metrics. null until there are two measurements. */
  rates: {
    requests: number;
    cacheHits: number | null;
    upstream: number;
    upstreamMs: number | null;
    rcodes: Record<string, number>;
  } | null;
  /** Counted from the log of the last minute. */
  minute: { queries: number; clients: number; cache: number; upstream: number };
}

/** A monitoring address from the saved Corefile. */
export interface Endpoint {
  plugin: 'health' | 'ready' | 'prometheus';
  addr: string;
  path: string;
  /** Only the pod itself can reach it, so there are no checks. */
  local: boolean;
  /** status 0: no answer. detail: what a pod says when it is not fine. */
  checks: { pod: string; status: number; detail: string }[];
}
