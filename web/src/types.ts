export interface HealthInfo {
  status: string;
  product: string;
  version: string;
  mode: string;
  dev: boolean;
  sandbox: boolean;
  needs_setup: boolean;
  setup_token_required?: boolean;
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
  mem_app_bytes?: number;
  mem_balloon_bytes?: number;
  mem_balloon_src?: string;
  mem_balloon_estimated?: boolean;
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

export interface DomainPHPSettings {
  memory_limit: string;
  upload_max_filesize: string;
  post_max_size: string;
  max_execution_time: number;
  max_input_vars: number;
  display_errors: boolean;
  timezone: string;
  custom_directives?: string;
}

export interface DomainRedirectItem {
  id: string;
  domain_id: string;
  source_path: string;
  target_url: string;
  status_code: number;
  enabled: boolean;
  created_at: string;
}

export interface DomainItem {
  id: string;
  user_id: string;
  node_id: string;
  parent_domain_id?: string;
  name: string;
  type: 'primary' | 'addon' | 'subdomain' | 'alias' | 'redirect';
  document_root: string;
  custom_root_subpath?: string;
  runtime_type: 'static' | 'php' | 'node' | 'python' | 'proxy';
  runtime_version: string;
  proxy_target?: string;
  php_extensions: string[];
  php_settings?: DomainPHPSettings;
  ssl_enabled: boolean;
  force_https: boolean;
  maintenance_mode: boolean;
  maintenance_title?: string;
  maintenance_message?: string;
  blocked_ips_csv?: string;
  security_headers?: boolean;
  directory_listing?: boolean;
  is_preview?: boolean;
  preview_slug?: string;
  ip_address: string;
  status: string;
  created_at: string;
}

export interface PreviewConfig {
  enabled: boolean;
  base_domain: string;
  naming_mode: 'subdomain' | 'dashed';
  auto_noindex: boolean;
  wildcard_tunnel_synced: boolean;
  public_ip: string;
  sslip_enabled: boolean;
  default_demo_ttl_min: number;
}

export interface SitePreviewTunnelState {
  domain_id: string;
  domain_name: string;
  active: boolean;
  public_url?: string;
  target_url?: string;
  started_at?: string;
  expires_at?: string;
  ttl_minutes?: number;
  simulated?: boolean;
  last_error?: string;
}

export interface DomainProtectionItem {
  id: string;
  domain_id: string;
  path_prefix: string;
  username: string;
  realm: string;
  enabled: boolean;
  created_at: string;
}

export interface DomainLogItem {
  timestamp: string;
  host: string;
  method: string;
  path: string;
  status: number;
  duration_ms: number;
  client_ip: string;
  is_error: boolean;
  message?: string;
}

export interface FileEntry {
  name: string;
  path: string;
  is_dir: boolean;
  size: number;
  mode: string;
  mod_time: string;
}

export interface SSHKeyItem {
  id: string;
  domain_id?: string;
  name: string;
  key_type: 'user' | 'deploy';
  public_key: string;
  fingerprint: string;
  created_at: string;
}

export interface PluginSettingField {
  key: string;
  label: string;
  type: 'text' | 'password' | 'number' | 'boolean' | 'select';
  default?: unknown;
  placeholder?: string;
  options?: string[];
}

export interface PluginManifest {
  id: string;
  name: string;
  version: string;
  author: string;
  license?: string;
  description?: string;
  runtime: 'sandbox-js' | 'process-rpc';
  entry: string;
  permissions: string[];
  ui_slots?: Array<{ slot: string; id: string; title: string; description?: string; badge?: string }>;
  settings_schema?: PluginSettingField[];
}

export interface PluginRecord {
  id: string;
  name: string;
  version: string;
  author: string;
  runtime: 'sandbox-js' | 'process-rpc';
  status: 'installed' | 'active' | 'disabled' | 'error';
  manifest: PluginManifest;
  granted_permissions: string[];
  config: Record<string, unknown>;
  last_error?: string;
  logs?: string[];
  installed_at: string;
}

export interface MarketplaceItem {
  manifest: PluginManifest;
  official: boolean;
  category: string;
  installed: boolean;
}

export interface ActiveSlotItem {
  plugin_id: string;
  plugin_name: string;
  slot: string;
  id: string;
  title: string;
  description?: string;
  badge?: string;
  config: Record<string, unknown>;
}

export interface RuntimeVersion {
  id: string;
  engine: 'php' | 'node' | 'python';
  channel: string;
  installed_version: string;
  latest_version: string;
  status: 'installed' | 'available' | 'update_available';
  is_default: boolean;
  auto_update: boolean;
  eol_date: string;
  install_path: string;
  memory_limit: string;
  upload_max_filesize: string;
  max_execution_time: number;
  domains_using: number;
}
