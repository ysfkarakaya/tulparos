import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Copy,
  Database,
  ExternalLink,
  Globe,
  HardDrive,
  Lock,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Settings2,
  Terminal,
  Trash2,
} from 'lucide-react';
import type { DomainItem } from '../types';
import { api } from '../api';
import { SQLExplorerModal } from './EnterpriseModalsAndCards';
import { ConfirmModal, Modal, PasswordInput, Select, ToggleSwitch } from './UI';
import { RowActions } from './RowActions';
import '../styles/databases.css';

const engines = { mariadb: 'MariaDB', postgresql: 'PostgreSQL', valkey: 'Valkey' };
type Engine = keyof typeof engines;
const options = Object.entries(engines).map(([value, label]) => ({ value, label }));
export interface DatabaseRow {
  id: string;
  domain_id?: string;
  user_id: string;
  db_name: string;
  db_user: string;
  engine: Engine;
  remote_access: boolean;
  host: string;
  port: string;
  created_at: string;
}
export interface DatabaseList {
  databases: DatabaseRow[];
  phpmyadmin_url: string;
}
interface Props {
  domains: DomainItem[];
  domain?: DomainItem;
  admin: boolean;
  onToast: (msg: string) => void;
  onChanged?: () => void;
  onHub?: (name: string, tab: string) => void;
}
const empty = {
  db_name: '',
  db_user: '',
  domain_id: '',
  password: '',
  remote_access: false,
  engine: 'mariadb' as Engine,
};

export function DatabaseWorkspace({ domains, domain, admin, onToast, onChanged, onHub }: Props) {
  const { t } = useTranslation();
  const [data, setData] = useState<DatabaseList>();
  const [failed, setFailed] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [engine, setEngine] = useState('all');
  const [scope, setScope] = useState('all');
  const [query, setQuery] = useState('');
  const [panel, setPanel] = useState<'create' | 'edit' | 'settings' | 'details' | 'delete' | 'explorer'>();
  const [row, setRow] = useState<DatabaseRow>();
  const [form, setForm] = useState(empty);
  const [url, setURL] = useState('');
  const request = useRef(0);
  const refresh = useCallback(async () => {
    const id = ++request.current;
    setLoading(true);
    try {
      const result = await api<DatabaseList>('/api/v1/databases');
      if (id === request.current) {
        setData(result);
        setFailed(false);
      }
    } catch {
      if (id === request.current) setFailed(true);
    } finally {
      if (id === request.current) setLoading(false);
    }
  }, []);
  useEffect(() => {
    void refresh();
  }, [refresh]);
  const pma = data?.phpmyadmin_url;
  const byId = new Map(domains.map((d) => [d.id, d]));
  const binding = (d: DatabaseRow) =>
    d.domain_id ? (byId.get(d.domain_id)?.name ?? '—') : t('dbPanel.unbound');
  const items = (data?.databases ?? []).filter((d) => !domain || d.domain_id === domain.id);
  const base = items.filter(
    (d) =>
      (scope === 'all' || (d.domain_id || 'none') === scope) &&
      [d.db_name, d.db_user, d.host, engines[d.engine], binding(d)].some((v) =>
        v.toLowerCase().includes(query.trim().toLowerCase()),
      ),
  );
  const list = base.filter((d) => engine === 'all' || d.engine === engine);
  const reset = () => {
    setQuery('');
    setScope('all');
    setEngine('all');
  };
  const close = () => {
    setForm(empty);
    setPanel(undefined);
    setError('');
    setRow(undefined);
  };
  const edit = (d?: DatabaseRow) => {
    const slug = domain?.name
      .replace(/[^a-z0-9]/gi, '_')
      .toLowerCase()
      .slice(0, 20);
    const prefix = slug && !/^[a-z]/.test(slug) ? 'db_' + slug : slug;
    setRow(d);
    setForm(
      d
        ? {
            ...empty,
            db_name: d.db_name,
            db_user: d.db_user,
            domain_id: d.domain_id || '',
            engine: d.engine,
            remote_access: d.remote_access,
          }
        : {
            ...empty,
            domain_id: domain?.id || (byId.has(scope) ? scope : ''),
            engine: engine === 'all' ? 'mariadb' : (engine as Engine),
            db_name: prefix ? prefix + '_db' : '',
            db_user: prefix ? prefix + '_usr' : '',
          },
    );
    setPanel(d ? 'edit' : 'create');
  };
  const settings = () => {
    setURL(pma || '');
    setPanel('settings');
  };
  const copy = async (value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      onToast(t('topbar.copied'));
    } catch {
      onToast(t('workspace.copyError'));
    }
  };
  const save = async (e?: FormEvent) => {
    e?.preventDefault();
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      if (panel === 'settings') {
        await api('/api/v1/databases/phpmyadmin', { method: 'PUT', body: JSON.stringify({ url }) });
      } else if (panel === 'delete' && row) {
        await api('/api/v1/databases/' + row.id, { method: 'DELETE' });
      } else if (panel === 'edit' && row) {
        await api('/api/v1/databases/' + row.id, {
          method: 'PATCH',
          body: JSON.stringify({
            domain_id: form.domain_id,
            remote_access: form.remote_access,
            password: form.password,
          }),
        });
      } else if (panel === 'create') {
        await api('/api/v1/databases', { method: 'POST', body: JSON.stringify(form) });
        reset();
      } else return;
      onToast(
        t(panel === 'delete' ? 'common.deletedOk' : panel === 'create' ? 'dbPanel.saved' : 'common.updatedOk'),
      );
      close();
      await refresh();
      onChanged?.();
    } catch (err) {
      const message = err instanceof Error ? err.message : '';
      const text = t(
        message === 'invalid_url'
          ? 'dbPanel.urlHint'
          : message === 'database_owner_mismatch'
            ? 'dbPanel.owner'
            : message.includes('UNIQUE')
              ? 'dbPanel.duplicate'
              : 'dbPanel.saveFailed',
      );
      if (panel === 'delete') onToast(text);
      else setError(text);
    } finally {
      setBusy(false);
    }
  };
  const nameOptions = [
    { value: 'none', label: t('dbPanel.unbound') },
    ...domains.filter((d) => !row || row.user_id === d.user_id).map((d) => ({ value: d.id, label: d.name })),
  ];
  const dbModal = panel === 'edit' || panel === 'create';
  return (
    <div className="db-workspace">
      <section className="card db-catalog">
        <div className="db-head">
          <div>
            <h2 className="section-title">
              {t('nav.databases')} <span className="badge tabular">{data ? items.length : '—'}</span>
            </h2>
            <p>{domain?.name || t('dbPanel.intro')}</p>
          </div>
          <div className="db-actions">
            <button
              type="button"
              className="btn btn-icon"
              title={t('ide.refresh')}
              disabled={loading}
              onClick={() => void refresh()}
            >
              <RefreshCw size={15} className={loading ? 't-spin' : ''} />
            </button>
            {admin && (
              <button type="button" className="btn" disabled={!data || failed} onClick={settings}>
                <Settings2 size={15} />
                phpMyAdmin
              </button>
            )}
            <button type="button" className="btn btn-primary" onClick={() => edit()}>
              <Plus size={15} />
              {t('dbPanel.add')}
            </button>
          </div>
        </div>
        <div className="db-tools">
          <div className="tabs filter-tabs">
            {[{ value: 'all', label: t('dbPanel.all') }, ...options].map((o) => (
              <button
                type="button"
                key={o.value}
                aria-pressed={engine === o.value}
                className={'tab-btn' + (engine === o.value ? ' active' : '')}
                onClick={() => setEngine(o.value)}
              >
                {o.label} <span>{base.filter((d) => o.value === 'all' || d.engine === o.value).length}</span>
              </button>
            ))}
          </div>
          <div className="db-filters">
            {!domain && (
              <Select
                size="sm"
                value={scope}
                onChange={setScope}
                options={[{ value: 'all', label: t('dbPanel.allDomains') }, ...nameOptions]}
              />
            )}
            <div className="t-input-wrap has-prefix">
              <span className="t-input-prefix">
                <Search size={14} />
              </span>
              <input
                type="search"
                className="input"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t('dbPanel.search')}
                aria-label={t('dbPanel.search')}
              />
            </div>
          </div>
        </div>
        {failed ? (
          <div className="db-empty" role="alert">
            {t('dbPanel.loadFailed')}{' '}
            <button className="btn" onClick={() => void refresh()}>
              {t('ide.refresh')}
            </button>
          </div>
        ) : !data ? (
          <div className="db-empty" role="status">
            {t('dbPanel.loading')}
          </div>
        ) : list.length === 0 ? (
          <div className="db-empty">
            <Database size={24} />
            <strong>{t(items.length ? 'common.emptyList' : 'dbPanel.empty')}</strong>
            {items.length > 0 && (
              <button className="btn" onClick={reset}>
                {t('common.resetList')}
              </button>
            )}
          </div>
        ) : (
          <div className="db-list">
            <div className="db-grid db-caption">
              <span>{t('dbPanel.database')}</span>
              <span>{t('dbPanel.user')}</span>
              <span>{t('dbPanel.access')}</span>
              <span>{t('services.actions')}</span>
            </div>
            {list.map((d) => {
              const linked = byId.get(d.domain_id || '');
              return (
                <article className="db-grid db-row" key={d.id}>
                  <div className="db-ident">
                    <div className={'db-icon db-' + d.engine}>
                      {d.engine === 'valkey' ? <HardDrive size={18} /> : <Database size={18} />}
                    </div>
                    <div>
                      <button
                        className="db-name"
                        type="button"
                        onClick={() => {
                          setRow(d);
                          setPanel('details');
                        }}
                      >
                        {d.db_name}
                      </button>
                      <small>
                        {engines[d.engine]}
                        {!domain && (
                          <>
                            {' '}
                            ·{' '}
                            {linked && onHub ? (
                              <button type="button" onClick={() => onHub(linked.name, 'databases')}>
                                {linked.name}
                              </button>
                            ) : (
                              binding(d)
                            )}
                          </>
                        )}
                      </small>
                    </div>
                  </div>
                  <button
                    className="db-login"
                    type="button"
                    onClick={() => void copy(d.db_user)}
                    title={t('dbPanel.copyUser')}
                  >
                    <span>{d.db_user}</span>
                    <Copy size={12} />
                  </button>
                  <span className={'badge ' + (d.remote_access ? 'badge-spark' : '')}>
                    {d.remote_access ? <Globe size={12} /> : <Lock size={12} />}
                    {t(d.remote_access ? 'dbPanel.remote' : 'dbPanel.local')}
                  </span>
                  <div className="db-actions">
                    {d.engine === 'mariadb' && pma && (
                      <a
                        className="btn"
                        target="_blank"
                        rel="noopener noreferrer"
                        href={pma + '?db=' + encodeURIComponent(d.db_name)}
                      >
                        phpMyAdmin <ExternalLink size={13} />
                      </a>
                    )}
                    {d.engine !== 'valkey' && (
                      <button
                        className="btn"
                        type="button"
                        onClick={() => {
                          setRow(d);
                          setPanel('explorer');
                        }}
                      >
                        <Terminal size={14} />
                        {t('dbPanel.sql')}
                      </button>
                    )}
                    <RowActions name={d.db_name}>
                      <button
                        type="button"
                        className="btn"
                        onClick={() => {
                          setRow(d);
                          setPanel('details');
                        }}
                      >
                        <Database size={14} />
                        {t('dbPanel.details')}
                      </button>
                      <button type="button" className="btn" onClick={() => edit(d)}>
                        <Pencil size={14} />
                        {t('common.edit')}
                      </button>
                      <button
                        type="button"
                        className="btn btn-danger-ghost"
                        onClick={() => {
                          setRow(d);
                          setPanel('delete');
                        }}
                      >
                        <Trash2 size={14} />
                        {t('dbPanel.remove')}
                      </button>
                    </RowActions>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>
      {panel === 'explorer' && row && (
        <SQLExplorerModal key={row.id} db={row} onClose={close} onToast={onToast} />
      )}
      {panel === 'delete' && row && (
        <ConfirmModal
          open
          title={t('dbPanel.remove')}
          busy={busy}
          message={t('dbPanel.confirm', { name: row.db_name })}
          onConfirm={() => void save()}
          onCancel={close}
          confirmLabel={t('dbPanel.remove')}
        />
      )}
      {panel === 'details' && row && (
        <Modal
          open
          onClose={close}
          title={row.db_name}
          subtitle={engines[row.engine] + ' · ' + binding(row)}
          icon={<Database size={17} />}
        >
          <div className="db-details">
            {(
              [
                ['host', row.host],
                ['port', row.port],
                ['database', row.db_name],
                ['user', row.db_user],
              ] as const
            ).map(([key, value]) => (
              <button key={key} type="button" onClick={() => void copy(value)}>
                <span>{t('dbPanel.' + key)}</span>
                <code>{value}</code>
                <Copy size={14} />
              </button>
            ))}
            <p>{t('dbPanel.hint')}</p>
          </div>
        </Modal>
      )}
      {(dbModal || panel === 'settings') && (
        <Modal
          open
          title={
            panel === 'settings'
              ? 'phpMyAdmin'
              : row
                ? t('common.edit') + ' · ' + row.db_name
                : t('dbPanel.add')
          }
          onClose={() => {
            if (!busy) close();
          }}
          icon={<Database size={17} />}
          footer={
            <>
              <button className="btn" type="button" disabled={busy} onClick={close}>
                {t('common.cancel')}
              </button>
              <button className="btn btn-primary" form="db-form" type="submit" disabled={busy}>
                {t('common.save')}
              </button>
            </>
          }
        >
          <form id="db-form" className="form-stack" onSubmit={save}>
            {panel === 'settings' ? (
              <>
                <label className="field">
                  {t('dbPanel.url')}
                  <input
                    type="url"
                    className="input"
                    placeholder="https://db.example.com/phpmyadmin/"
                    value={url}
                    onChange={(e) => setURL(e.target.value)}
                  />
                </label>
                <p>{t('dbPanel.pmaHint')}</p>
              </>
            ) : (
              <>
                <div className="form-grid-2">
                  <div className="field">
                    {t('dbPanel.engine')}
                    <Select
                      disabled={!!row}
                      value={form.engine}
                      onChange={(v) => setForm({ ...form, engine: v as Engine })}
                      options={options}
                    />
                  </div>
                  <div className="field">
                    {t('nav.domains')}
                    <Select
                      disabled={!!domain}
                      value={form.domain_id || 'none'}
                      onChange={(v) => setForm({ ...form, domain_id: v === 'none' ? '' : v })}
                      options={nameOptions}
                    />
                  </div>
                </div>
                <div className="form-grid-2">
                  {(['db_name', 'db_user'] as const).map((key) => (
                    <label className="field" key={key}>
                      {t(key === 'db_name' ? 'dbPanel.database' : 'dbPanel.user')}
                      <input
                        className="input mono"
                        required
                        disabled={!!row}
                        pattern="[a-z][a-z0-9_]{2,48}"
                        maxLength={49}
                        value={form[key]}
                        onChange={(e) => setForm({ ...form, [key]: e.target.value.toLowerCase() })}
                      />
                    </label>
                  ))}
                </div>
                {!row && <small>{t('dbPanel.names')}</small>}
                <label className="field">
                  {t(row ? 'dbPanel.newPass' : 'dbPanel.password')}
                  <PasswordInput
                    autoComplete="new-password"
                    required={!row}
                    minLength={8}
                    value={form.password}
                    onChange={(e) => setForm({ ...form, password: e.target.value })}
                  />
                </label>
                <div className="db-head">
                  {t('dbPanel.remote')}
                  <ToggleSwitch
                    checked={form.remote_access}
                    onChange={(v) => setForm({ ...form, remote_access: v })}
                  />
                </div>
                <p>{t('dbPanel.hint')}</p>
              </>
            )}
            {error && <div role="alert">{error}</div>}
          </form>
        </Modal>
      )}
    </div>
  );
}
