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
