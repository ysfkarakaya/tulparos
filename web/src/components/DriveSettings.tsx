import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Check,
  Cloud,
  Copy,
  Download,
  ExternalLink,
  FolderPlus,
  Loader2,
  RefreshCw,
  Upload,
} from 'lucide-react';
import { Modal, Select } from './UI';

interface DriveCopy {
  CheckedAt?: string;
  CheckState?: string;
  File: string;
  Name: string;
  Date: string;
  Folder: string;
  Backup: string;
  Bytes: number;
}
interface Status {
  connected: boolean;
  email: string;
  expires: string;
  folder: string;
  folderName: string;
  since: string;
  filter: string;
  copies: DriveCopy[];
  lastError: string;
}
interface Archive {
  id: string;
  snapshot_id: string;
  domain_name: string;
  engine: string;
  scope: string;
  size_mb: number;
}
interface Folder {
  id: string;
  name: string;
}
const redirect = location.origin + '/api/v1/drive/callback';
async function request(action: string, body: object = {}) {
  const res = await fetch('/api/v1/drive/' + action, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || 'failed');
  return data;
}
export function DriveSettings({ close }: { close: () => void }) {
  const { t } = useTranslation();
  const [status, setStatus] = useState<Status>();
  const [archives, setArchives] = useState<Archive[]>([]);
  const [domains, setDomains] = useState<Folder[]>([]);
  const [folders, setFolders] = useState<Folder[]>([]);
  const [filter, setFilter] = useState('');
  const [tab, setTab] = useState<'account' | 'sync' | 'copies'>('account');
  const [clientID, setID] = useState('');
  const [secret, setSecret] = useState('');
  const [refresh, setRefresh] = useState('');
  const [manual, setManual] = useState(false);
  const [name, setName] = useState('TulparOS');
  const [folder, setFolder] = useState('');
  const [backup, setBackup] = useState('');
  const [busy, setBusy] = useState('');
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [quota, setQuota] = useState('');
  const [search, setSearch] = useState('');
  const [copied, setCopied] = useState(false);
  const errText = (code: string) => t('drive.errors.' + code, { defaultValue: t('drive.errors.failed') });
  async function load() {
    const data: Status = await request('status');
    setStatus(data);
    setFilter(data.filter);
    setFolder(data.folder);
    if (!data.connected) {
      setTab('account');
      return;
    }
    const [bk, dom] = await Promise.all([fetch('/api/v1/backups'), fetch('/api/v1/domains')]);
    if (!bk.ok || !dom.ok) throw new Error('failed');
    setArchives(((await bk.json()).backups || []).filter((x: Archive) => x.engine === 'zip-local'));
    setDomains((await dom.json()).domains || []);
  }
  useEffect(() => {
    const outcome = new URLSearchParams(location.search).get('drive');
    if (outcome && outcome !== 'connected') setError(errText(outcome));
    const timer = window.setTimeout(() => {
      void load().catch((e) => setError(errText(e.message)));
    }, 0);
    return () => window.clearTimeout(timer);
  }, []);
  async function run(action: string, body: object = {}) {
    if (busy) return;
    setBusy(action);
    setError('');
    setNotice('');
    try {
      const data = await request(action, body);
      if (action === 'authorize') {
        location.assign(data.url);
        return;
      }
      if (action === 'folders') {
        setFolders(data.folders);
        if (!data.folders.length) setNotice(t('drive.noFolders'));
        return;
      }
      if (action === 'disconnect' || action === 'revoke' || action === 'manual') {
        setID('');
        setSecret('');
        setRefresh('');
        setQuota('');
        setFolders([]);
        setBackup('');
        setArchives([]);
        setDomains([]);
      }
      if (data.quota)
        setQuota(
          [data.quota.usage, data.quota.limit]
            .filter(Boolean)
            .map((x) => (Number(x) / 2 ** 30).toFixed(2) + ' GB')
            .join(' / '),
        );
      if (action === 'upload' || action === 'folder') setBackup('');
      await load();
      if (action === 'check') return;
      setNotice(t(action === 'recover' ? 'drive.recovered' : 'drive.done'));
    } catch (e) {
      setError(errText(e instanceof Error ? e.message : 'failed'));
    } finally {
      setBusy('');
    }
  }
  const connected = status?.connected;
  const available = archives.filter(
    (a) => !status?.copies.some((x) => x.Backup === a.id && x.Folder === status.folder),
  );
  return (
    <Modal
      open
      onClose={() => {
        if (!busy) close();
      }}
      title="Google Drive"
      icon={<Cloud size={18} />}
      size="lg"
      subtitle={connected ? status.email : t('drive.subtitle')}
      footer={
        <>
          <span role="status" style={{ marginRight: 'auto', color: 'var(--text-secondary)' }}>
            {busy ? (
              <>
                <Loader2 className="t-spin" size={14} /> {t('drive.wait')}
              </>
            ) : (
              notice
            )}
          </span>
          <button type="button" className="btn" disabled={!!busy} onClick={close}>
            {t('common.close')}
          </button>
        </>
      }
    >
      <fieldset className="drive-panel" disabled={!!busy}>
        {connected && (
          <div className="tabs">
            {(['account', 'sync', 'copies'] as const).map((k) => (
              <button
                key={k}
                className={'tab-btn ' + (tab === k ? 'active' : '')}
                onClick={() => {
                  setTab(k);
                  setNotice('');
                  setError('');
                }}
              >
                {t('drive.' + k)}
              </button>
            ))}
          </div>
        )}
        {(error || status?.lastError) && (
          <div className="auth-error" role="alert">
            {error || errText(status?.lastError || '')}
          </div>
        )}
        {!status && !error && <span>{t('drive.wait')}</span>}
        {status && !connected && (
          <>
            <section>
              <strong>1. Google Cloud Console</strong>
              <div>{t('drive.instructions')}</div>
              <div className="drive-row">
                <a
                  href="https://console.cloud.google.com/apis/library/drive.googleapis.com"
                  target="_blank"
                  rel="noreferrer"
                >
                  Drive API <ExternalLink size={12} />
                </a>
                <a href="https://console.cloud.google.com/auth/audience" target="_blank" rel="noreferrer">
                  {t('drive.audience')} <ExternalLink size={12} />
                </a>
                <a href="https://console.cloud.google.com/auth/clients" target="_blank" rel="noreferrer">
                  OAuth Client <ExternalLink size={12} />
                </a>
              </div>
              <label className="field">
                {t('drive.redirect')}
                <div className="drive-row">
                  <input
                    className="input mono"
                    value={redirect}
                    readOnly
                    onFocus={(e) => e.target.select()}
                  />
                  <button
                    type="button"
                    className="btn"
                    onClick={async () => {
                      try {
                        await navigator.clipboard.writeText(redirect);
                        setCopied(true);
                      } catch {
                        setError(t('drive.copyManual'));
                      }
                    }}
                  >
                    {copied ? <Check size={14} /> : <Copy size={14} />}
                    {t('drive.copy')}
                  </button>
                </div>
              </label>
            </section>
            <strong>2. {t('drive.connectTitle')}</strong>
            <label className="field">
              Client ID
              <input
                className="input"
                autoComplete="off"
                placeholder="…apps.googleusercontent.com"
                value={clientID}
                onChange={(e) => setID(e.target.value.trim())}
              />
            </label>
            <label className="field">
              Client Secret
              <input
                type="password"
                className="input"
                autoComplete="new-password"
                value={secret}
                onChange={(e) => setSecret(e.target.value.trim())}
              />
            </label>
            <label>
              <input type="checkbox" checked={manual} onChange={(e) => setManual(e.target.checked)} />{' '}
              {t('drive.manual')}
            </label>
            {manual && (
              <label className="field">
                Refresh Token
                <input
                  className="input"
                  autoComplete="new-password"
                  type="password"
                  value={refresh}
                  onChange={(e) => setRefresh(e.target.value.trim())}
                />
              </label>
            )}
            <small>{t('drive.privacy')}</small>
            <button
              type="button"
              className="btn btn-primary"
              disabled={!clientID || !secret || (manual && !refresh)}
              onClick={() =>
                run(manual ? 'manual' : 'authorize', {
                  clientID,
                  secret,
                  refresh: manual ? refresh : '',
                  redirect,
                })
              }
            >
              <Cloud size={15} />
              {t(manual ? 'drive.validate' : 'drive.connect')}
            </button>
          </>
        )}
        {status && connected && tab === 'account' && (
          <>
            <section>
              <div className="drive-row">
                <span className="badge badge-ok">
                  <Check size={13} /> {t('drive.connected')}
                </span>
                <strong>{status.email}</strong>
              </div>
              <div>
                {t('drive.expiry')} {new Date(status.expires).toLocaleString()}
              </div>
              <small>{t('drive.renewal')}</small>
              {quota && (
                <div>
                  {t('drive.quota')} {quota}
                </div>
              )}
              <div className="drive-row">
                <button className="btn" onClick={() => run('test')}>
                  {t('drive.test')}
                </button>
                <button className="btn" onClick={() => run('refresh')}>
                  <RefreshCw size={14} />
                  {t('drive.renew')}
                </button>
              </div>
            </section>
            <button className="btn btn-primary" onClick={() => setTab('sync')}>
              {t('drive.sync')} →
            </button>
            <small>{t('drive.removeInfo')}</small>
            <div className="drive-row">
              {['disconnect', 'revoke'].map((a) => (
                <button
                  key={a}
                  className="btn btn-danger-ghost"
                  onClick={() => {
                    if (window.confirm(t('drive.' + a) + '?')) void run(a);
                  }}
                >
                  {t('drive.' + a)}
                </button>
              ))}
            </div>
          </>
        )}
        {status && connected && tab === 'sync' && (
          <>
            <section>
              <strong>
                {t('drive.destination')} · {status.folderName || '—'}
              </strong>
              <small>{t('drive.folderInfo')}</small>
              <div className="drive-row">
                <input
                  aria-label={t('drive.destination')}
                  className="input"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
                <button className="btn" disabled={!name.trim()} onClick={() => run('folder', { name })}>
                  <FolderPlus size={14} />
                  {t('drive.create')}
                </button>
                <button className="btn" onClick={() => run('folders')}>
                  {t('drive.list')}
                </button>
              </div>
              {!!folders.length && (
                <div className="drive-row">
                  <Select
                    className="drive-select"
                    value={folder}
                    onChange={setFolder}
                    disabled={!!busy}
                    placeholder={t('drive.list')}
                    options={folders.map((f) => ({ value: f.id, label: f.name + ' · ' + f.id.slice(-6) }))}
                  />
                  <button className="btn" disabled={!folder} onClick={() => run('folder', { folder })}>
                    {t('packages.save')}
                  </button>
                </div>
              )}
            </section>
            <section>
              <strong>
                {t('drive.auto')} · {status.since ? t('drive.on') : t('drive.off')}
              </strong>
              <small>{t('drive.autoInfo')}</small>
              <div className="drive-row">
                <Select
                  className="drive-select"
                  value={filter}
                  onChange={setFilter}
                  disabled={!!busy || !!status.since}
                  options={[
                    { value: '', label: t('drive.all') },
                    ...domains.map((d) => ({ value: d.id, label: d.name })),
                  ]}
                />
                <button
                  className="btn"
                  disabled={!status.folder}
                  onClick={() => run('auto', { auto: !status.since, filter })}
                >
                  {t(status.since ? 'drive.stop' : 'drive.start')}
                </button>
              </div>
            </section>
            <strong>{t('drive.single')}</strong>
            <div className="drive-row">
              <Select
                className="drive-select"
                value={backup}
                onChange={setBackup}
                disabled={!!busy}
                placeholder={t('drive.pick')}
                options={available.map((a) => ({
                  value: a.id,
                  label: `${a.domain_name} · ${a.scope} · #${a.snapshot_id} · ${a.size_mb.toFixed(2)} MB`,
                }))}
              />
              <button
                className="btn btn-primary"
                disabled={!backup || !status.folder}
                onClick={() => run('upload', { backup })}
              >
                <Upload size={14} />
                {t('drive.upload')}
              </button>
            </div>
          </>
        )}
        {status && connected && tab === 'copies' && (
          <>
            <small>{t('drive.copyInfo')}</small>
            <input
              type="search"
              className="input"
              value={search}
              placeholder={t('drive.search')}
              onChange={(e) => setSearch(e.target.value)}
            />
            {!status.copies.length && <span>{t('common.emptyList')}</span>}
            {status.copies
              .filter((x) => x.Name.toLowerCase().includes(search.toLowerCase()))
              .map((x) => (
                <section key={x.File}>
                  <div className="drive-row">
                    <div style={{ flex: "1 1 210px", minWidth: 0 }}>
                      <a
                        href={'https://drive.google.com/open?id=' + encodeURIComponent(x.File)}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {x.Name} <ExternalLink size={12} />
                      </a>
                      <div>
                        {new Date(x.Date).toLocaleString()} · {(x.Bytes / 2 ** 20).toFixed(2)} MB
                      </div>
                    </div>
                    <button className="btn" onClick={() => run('check', { file: x.File })}>
                      <RefreshCw size={14} /> {t('drive.checkCopy')}
                    </button>
                    <button className="btn" onClick={() => run('recover', { file: x.File })}>
                      <Download size={14} />
                      {t('drive.recover')}
                    </button>
                  </div>
                  {x.CheckedAt && x.CheckState && (
                    <div role="status" style={{ color: x.CheckState === 'matched' ? 'var(--ink-accent)' : 'var(--status-warn)' }}>
                      {t('drive.checks.' + x.CheckState)} · {new Date(x.CheckedAt).toLocaleString()}
                    </div>
                  )}
                </section>
              ))}
          </>
        )}
      </fieldset>
    </Modal>
  );
}
