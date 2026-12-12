export interface HealthInfo {
  status: string;
  product: string;
  version: string;
  mode: string;
  dev: boolean;
  sandbox: boolean;
  needs_setup: boolean;
  os: string;
  arch: string;
  db_status: string;
  vault_status: string;
  uptime_seconds: number;
  zero_telemetry: boolean;
}

export interface Branding {
  brand_name?: string;
  accent_color?: string;
  ns1?: string;
  ns2?: string;
}

export interface QuotaUse {
  used_disk_mb: number;
  disk_mb: number;
  used_bandwidth_mb: number;
  bandwidth_mb: number;
  used_inodes: number;
  max_inodes: number;
  used_domains: number;
  max_domains: number;
  used_databases: number;
  max_databases: number;
  used_mailboxes: number;
  max_mailboxes: number;
  quota_policy: 'soft' | 'hard';
  warning_level: 'ok' | 'warn80' | 'warn95' | 'exceeded';
}

export interface User {
  id: string;
  username: string;
  email: string;
  role: 'admin' | 'reseller' | 'customer';
  parent_id?: string;
  status: 'active' | 'suspended';
  totp_enabled: boolean;
  locale: string;
  branding: Branding;
  package_id?: string;
  package_name?: string;
  quota?: QuotaUse;
  created_at: string;
}

export interface HostingPackage {
  id: string;
  owner_id: string;
  name: string;
  disk_mb: number;
  bandwidth_mb: number;
  max_inodes: number;
  quota_policy: 'soft' | 'hard';
  max_domains: number;
  max_subdomains: number;
  max_databases: number;
  max_mailboxes: number;
  hourly_mail_limit: number;
  max_ftp_accounts: number;
  max_cron_jobs: number;
  cpu_limit_pct: number;
  ram_limit_mb: number;
  allowed_runtimes: string[];
  created_at: string;
}

export interface APIKeyItem {
  id: string;
  name: string;
  key_prefix: string;
  scopes: string[];
  last_used_at?: string;
  created_at: string;
}

export interface WebhookItem {
  id: string;
  name: string;
  url: string;
  events: string[];
  enabled: boolean;
  last_status: number;
  created_at: string;
}

export interface TemplateItem {
  id: string;
  event_key: string;
  locale: string;
  subject: string;
  body: string;
  updated_at: string;
}

export interface SystemMetrics {
  hostname: string;
  local_ip: string;
  os: string;
  platform: string;
  arch: string;
  uptime_seconds: number;
  cpu_percent: number;
  cpu_cores: number;
  mem_used_bytes: number;
  mem_total_bytes: number;
  mem_percent: number;
  disk_used_bytes: number;
  disk_total_bytes: number;
  disk_percent: number;
  net_bytes_recv: number;
  net_bytes_sent: number;
  panel_ram_mb: number;
  goroutines: number;
}

export interface TelemetrySample {
  timestamp: string;
  cpu_percent: number;
  mem_percent: number;
  disk_percent: number;
  net_rx_kbps: number;
  net_tx_kbps: number;
  panel_ram_mb: number;
}

export interface ServiceStatus {
  name: string;
  display_name: string;
  category: string;
  status: string;
  port?: number;
  managed: boolean;
  simulated: boolean;
}

export interface OverviewData {
  security_score: number;
  security_checks: Array<{ id: string; label_key: string; ok: boolean; detail: string }>;
  services_running: number;
  services_total: number;
  hosting_summary: {
    simulated: boolean;
    domains: number;
    ssl_active: number;
    resellers: number;
    customers: number;
    mailboxes: number;
    databases: number;
    plugins_active: number;
  };
}

export interface AuditItem {
  id: number;
  actor: string;
  impersonated_by?: string;
  action: string;
  target: string;
  ip_address: string;
  created_at: string;
}

export interface LogLine {
  ts: string;
  level: string;
  msg: string;
}
