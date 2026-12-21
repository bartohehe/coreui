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
  corefileError?: string;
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
