export interface HatchRequest {
  action: string;
  domain?: string;
  port?: number;
  dir?: string;
  https?: boolean;
  state?: string;
}

export interface ProjectStatus {
  domain: string;
  port: number;
  dir: string;
  alive: boolean;
  https: boolean;
  state: string;
  active: boolean;
}

export interface DaemonStatus {
  running: boolean;
  uptime: string;
  domain_count: number;
  active_count: number;
}

export interface HatchResponse {
  ok: boolean;
  message?: string;
  projects?: ProjectStatus[];
  status?: DaemonStatus;
}

export const Actions = {
  Ping: 'ping',
  Add: 'add',
  Remove: 'remove',
  List: 'list',
  Stop: 'stop',
  Status: 'status',
  SetState: 'set-state',
} as const;
