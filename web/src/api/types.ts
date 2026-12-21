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
