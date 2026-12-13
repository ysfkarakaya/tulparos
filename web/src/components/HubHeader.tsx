import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive, ArrowLeft, Blocks, Code2, Database, ExternalLink, FolderOpen, GitFork, Globe,
  LayoutDashboard, Lock, Mail, Network, ShieldCheck, Trash2, Wrench,
} from 'lucide-react';
import type { DomainItem } from '../types';
import { RowActions } from './RowActions';
import { ConfirmModal, Select } from './UI';
import '../styles/hub.css';

const sections = [
  ['overview', LayoutDashboard, 'workspace.overview'],
  ['files', FolderOpen, 'ide.files'],
  ['web', Code2, 'workspace.web'],
  ['dns', Network, 'hub.tabDns'],
  ['subdomains', Globe, 'hub.tabSubdomains'],
  ['mail', Mail, 'hub.tabMail'],
  ['databases', Database, 'hub.tabDb'],
  ['apps', Blocks, 'hub.tabApps'],
  ['backups', Archive, 'hub.tabBackupsCron'],
  ['logs', ShieldCheck, 'workspace.logs'],
] as const;

export type DomainHubTabId = typeof sections[number][0];
const children = {
  ssh: 'files', sftp: 'files', deploy: 'apps', git: 'apps', records: 'dns', tunnel: 'dns',
  crons: 'backups', plugins: 'backups', services: 'mail', settings: 'web',
} as const satisfies Record<string, DomainHubTabId>;
export type HubRoute = DomainHubTabId | keyof typeof children;

export function hubSection(route?: string): DomainHubTabId {
  if (route && Object.hasOwn(children, route)) return children[route as keyof typeof children];
  return sections.find(([id]) => id === route)?.[0] ?? 'overview';
}

interface Props {
  domain: DomainItem;
  domains: DomainItem[];
  tab: DomainHubTabId;
  onClose: () => void;
  onSwitch: (domain: DomainItem) => void;
  onTab: (tab: HubRoute) => void;
  onClone: () => void;
  onDelete: () => void;
  onMaintenance: () => Promise<void>;
}

export function HubHeader({ domain, domains, tab, onClose, onSwitch, onTab, onClone, onDelete, onMaintenance }: Props) {
  const { t } = useTranslation();
  const [confirm, setConfirm] = useState(false);
  const [saving, setSaving] = useState(false);
  const maintenance = domain.maintenance_mode;
  const action = t(maintenance ? 'workspace.resume' : 'workspace.pause');
  const site = (domain.ssl_enabled ? 'https://' : 'http://') + domain.name;
  return (
    <section className="card hub-header">
      <div className="hub-heading">
        <div className="hub-identity">
          <button type="button" className="btn btn-icon" onClick={onClose} aria-label={t('nav.domains')} title={t('nav.domains')}>
            <ArrowLeft size={16} />
          </button>
          <div className="hub-name" title={domain.name}>
            {domains.length > 1 ? (
              <Select value={domain.id} className="hub-switch" onChange={(value) => {
                const target = domains.find(d => d.id === value);
                if (target) onSwitch(target);
              }} options={domains.map(d => ({ value: d.id, label: d.name }))} />
            ) : <h1>{domain.name}</h1>}
            <div className="hub-meta">
              <span className={'badge ' + (maintenance ? 'badge-spark' : domain.status === 'active' ? 'badge-ok' : '')}>
                <span className={'dot ' + (maintenance ? 'dot-warn' : domain.status === 'active' ? 'dot-ok' : 'dot-stopped')} />
                {maintenance ? t('hub.maintStatus') : domain.status === 'active' ? t('workspace.active') : domain.status}
              </span>
              <span>{domain.runtime_type.toUpperCase()} {domain.runtime_version}</span>
              <span><Lock size={12} /> {domain.ssl_enabled ? 'HTTPS' : t('workspace.sslOff')}</span>
            </div>
          </div>
        </div>
        <div className="hub-actions">
          <button type="button" className="btn" onClick={() => onTab('files')}><FolderOpen size={15} />{t('hub.subFiles')}</button>
          <a className="btn btn-primary" href={site} target="_blank" rel="noreferrer">{t('common.visitSite')}<ExternalLink size={14} /></a>
          <RowActions name={domain.name}>
            <button type="button" className="btn" onClick={onClone}><GitFork size={15} />{t('workspace.clone')}</button>
            <button type="button" className="btn" onClick={() => setConfirm(true)}><Wrench size={15} />{action}</button>
            <button type="button" className="btn btn-danger-ghost" onClick={onDelete}><Trash2 size={15} />{t('common.delete')}</button>
          </RowActions>
        </div>
      </div>
      <nav aria-label={t('workspace.sections')} className="hub-nav tabs">
        {sections.map(([id, Icon, label]) => (
          <button type="button" key={id} className={'tab-btn' + (tab === id ? ' active' : '')}
            aria-current={tab === id ? 'page' : undefined} onClick={() => onTab(id)}>
            <Icon size={17} />{t(label)}
          </button>
        ))}
      </nav>
      <div className="hub-compact">
        <Select value={tab} onChange={value => onTab(hubSection(value))}
          options={sections.map(([value, , label]) => ({ value, label: t(label) }))} />
      </div>
      <ConfirmModal open={confirm} title={action} confirmLabel={action} busy={saving}
        message={t(maintenance ? 'workspace.resumeHint' : 'workspace.pauseHint', { name: domain.name })}
        onCancel={() => setConfirm(false)} onConfirm={async () => {
          setSaving(true);
          try { await onMaintenance(); } finally { setConfirm(false); setSaving(false); }
        }} />
    </section>
  );
}
