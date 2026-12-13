import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ArrowUpRight,
  CheckCircle2,
  Copy,
  Database,
  Download,
  ExternalLink,
  FolderTree,
  Globe,
  HardDrive,
  Link2,
  List,
  Loader2,
  Lock,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Settings2,
  Terminal,
  Trash2,
  Unlink,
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
  domain_name?: string;
  app_tag?: string;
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
  const [viewMode, setViewMode] = useState<'list' | 'grouped'>('list');
  const [panel, setPanel] = useState<'create' | 'edit' | 'bind' | 'settings' | 'details' | 'delete' | 'explorer'>();
  const [row, setRow] = useState<DatabaseRow>();
  const [form, setForm] = useState(empty);
  const [url, setURL] = useState('');
  const [pmaStatus, setPmaStatus] = useState<{
    installed: boolean;
    version: string;
    license: string;
    sha256?: string;
    db_host: string;
    db_port: string;
    auto_hint?: string;
  } | null>(null);
  const [pmaBusy, setPmaBusy] = useState(false);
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
  const byId = useMemo(() => new Map(domains.map((d) => [d.id, d])), [domains]);
  const resolveDomainName = useCallback(
    (d: DatabaseRow) => {
      if (!d.domain_id) return '';
      return byId.get(d.domain_id)?.name || d.domain_name || '';
    },
    [byId],
  );
  const binding = (d: DatabaseRow) => resolveDomainName(d) || t('dbPanel.unbound');

  const items = useMemo(
    () => (data?.databases ?? []).filter((d) => !domain || d.domain_id === domain.id),
    [data?.databases, domain],
  );
  const boundCount = useMemo(() => items.filter((d) => Boolean(d.domain_id)).length, [items]);
  const unboundCount = items.length - boundCount;

  const base = useMemo(
    () =>
      items.filter(
        (d) =>
          (scope === 'all' || (d.domain_id || 'none') === scope) &&
          [d.db_name, d.db_user, d.host, engines[d.engine], resolveDomainName(d) || t('dbPanel.unbound'), d.app_tag || ''].some((v) =>
            v.toLowerCase().includes(query.trim().toLowerCase()),
          ),
      ),
    [items, scope, query, resolveDomainName, t],
  );
  const list = useMemo(() => base.filter((d) => engine === 'all' || d.engine === engine), [base, engine]);

  const groupedByDomain = useMemo(() => {
    const groups = new Map<string, { domainId: string; domainName: string; rows: DatabaseRow[] }>();
    for (const d of list) {
      const domName = resolveDomainName(d);
      const key = d.domain_id || '__unbound__';
      const existing = groups.get(key);
      if (existing) {
        existing.rows.push(d);
      } else {
        groups.set(key, {
          domainId: d.domain_id || '',
          domainName: domName || t('dbPanel.unbound'),
          rows: [d],
        });
      }
    }
    return Array.from(groups.values()).sort((a, b) => {
      if (!a.domainId && b.domainId) return 1;
      if (a.domainId && !b.domainId) return -1;
      return a.domainName.localeCompare(b.domainName);
    });
  }, [list, resolveDomainName, t]);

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
  const openCreateForDomain = (targetDomain?: DomainItem) => {
    const dObj = targetDomain || domain || (byId.has(scope) ? byId.get(scope) : undefined);
    const slug = dObj?.name
      .replace(/[^a-z0-9]/gi, '_')
      .toLowerCase()
      .slice(0, 20);
    const prefix = slug && !/^[a-z]/.test(slug) ? 'db_' + slug : slug;
    setRow(undefined);
    setForm({
      ...empty,
      domain_id: dObj?.id || '',
      engine: engine === 'all' ? 'mariadb' : (engine as Engine),
      db_name: prefix ? prefix + '_db' : '',
      db_user: prefix ? prefix + '_usr' : '',
    });
    setPanel('create');
  };
  const edit = (d?: DatabaseRow) => {
    if (!d) {
      openCreateForDomain();
      return;
    }
    setRow(d);
    setForm({
      ...empty,
      db_name: d.db_name,
      db_user: d.db_user,
      domain_id: d.domain_id || '',
      engine: d.engine,
      remote_access: d.remote_access,
    });
    setPanel('edit');
  };
  const quickBind = (d: DatabaseRow) => {
    setRow(d);
    setForm({
      ...empty,
      db_name: d.db_name,
      db_user: d.db_user,
      domain_id: d.domain_id || '',
      engine: d.engine,
      remote_access: d.remote_access,
    });
    setPanel('bind');
  };
  const settings = () => {
    setURL(pma || '');
    setPanel('settings');
    void api<{ phpmyadmin: typeof pmaStatus }>('/api/v1/databases/phpmyadmin/status')
      .then((d) => setPmaStatus(d.phpmyadmin || null))
      .catch(() => setPmaStatus(null));
  };
  const installLocalPMA = async () => {
    setPmaBusy(true);
    setError('');
    try {
      const d = await api<{ phpmyadmin: typeof pmaStatus }>('/api/v1/databases/phpmyadmin/install', {
        method: 'POST',
      });
      setPmaStatus(d.phpmyadmin || null);
      onToast(t('dbPanel.pmaInstalled'));
    } catch (e) {
      setError(e instanceof Error ? e.message : t('dbPanel.saveFailed'));
    } finally {
      setPmaBusy(false);
    }
  };
  const uninstallLocalPMA = async () => {
    setPmaBusy(true);
    setError('');
    try {
      const d = await api<{ phpmyadmin: typeof pmaStatus }>('/api/v1/databases/phpmyadmin', {
        method: 'DELETE',
      });
      setPmaStatus(d.phpmyadmin || null);
      onToast(t('common.deletedOk'));
    } catch (e) {
      setError(e instanceof Error ? e.message : t('dbPanel.saveFailed'));
    } finally {
      setPmaBusy(false);
    }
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
      } else if ((panel === 'edit' || panel === 'bind') && row) {
        await api('/api/v1/databases/' + row.id, {
          method: 'PATCH',
          body: JSON.stringify({
            domain_id: form.domain_id,
            remote_access: panel === 'bind' ? row.remote_access : form.remote_access,
            password: panel === 'bind' ? '' : form.password,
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
  const showDomainCol = !domain && viewMode === 'list';

  const renderRow = (d: DatabaseRow) => {
    const linkedName = resolveDomainName(d);
    return (
      <article className={'db-grid db-row' + (showDomainCol ? ' has-domain-col' : '')} key={d.id}>
        <div className="db-ident">
          <div className={'db-icon db-' + d.engine}>
            {d.engine === 'valkey' ? <HardDrive size={18} /> : <Database size={18} />}
          </div>
          <div>
            <div className="db-name-line">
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
              {d.app_tag && <span className="db-app-pill">{d.app_tag}</span>}
            </div>
            <small>{engines[d.engine]} · {d.host}:{d.port}</small>
          </div>
        </div>
        {showDomainCol && (
          <div className="db-domain-cell">
            {linkedName ? (
              <div className="db-domain-pill-wrap">
                {onHub ? (
                  <button
                    type="button"
                    className="db-domain-pill linked"
                    onClick={() => onHub(linkedName, 'databases')}
                    title={t('dbPanel.openInHub')}
                  >
                    <Globe size={12} />
                    <span>{linkedName}</span>
                    <ArrowUpRight size={11} />
                  </button>
                ) : (
                  <span className="db-domain-pill linked">
                    <Globe size={12} />
                    <span>{linkedName}</span>
                  </span>
                )}
                <button
                  type="button"
                  className="db-bind-mini"
                  onClick={() => quickBind(d)}
                  title={t('dbPanel.changeDomain')}
                >
                  <Link2 size={12} />
                </button>
              </div>
            ) : (
              <button
                type="button"
                className="db-domain-pill unbound"
                onClick={() => quickBind(d)}
                title={t('dbPanel.bindDomain')}
              >
                <Unlink size={12} />
                <span>{t('dbPanel.unbound')}</span>
                <span className="db-bind-cta">+ {t('dbPanel.bindShort')}</span>
              </button>
            )}
          </div>
        )}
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
            {!domain && (
              <button type="button" className="btn" onClick={() => quickBind(d)}>
                <Link2 size={14} />
                {t('dbPanel.bindDomain')}
              </button>
            )}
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
  };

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
            {!domain && (
              <div className="db-view-switch" role="group" aria-label={t('dbPanel.viewMode')}>
                <button
                  type="button"
                  className={'btn' + (viewMode === 'list' ? ' active' : '')}
                  onClick={() => setViewMode('list')}
                  title={t('dbPanel.listView')}
                >
                  <List size={14} />
                  {t('dbPanel.listView')}
                </button>
                <button
                  type="button"
                  className={'btn' + (viewMode === 'grouped' ? ' active' : '')}
                  onClick={() => setViewMode('grouped')}
                  title={t('dbPanel.groupByDomain')}
                >
                  <FolderTree size={14} />
                  {t('dbPanel.groupByDomain')}
                </button>
              </div>
            )}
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

        {!domain && data && items.length > 0 && (
          <div className="db-binding-strip">
            <button
              type="button"
              className={'db-strip-pill' + (scope === 'all' ? ' active' : '')}
              onClick={() => setScope('all')}
            >
              <Database size={12} />
              <span>{t('dbPanel.all')}: <strong className="tabular">{items.length}</strong></span>
            </button>
            <span className="db-strip-pill ok">
              <Link2 size={12} />
              <span>{t('dbPanel.boundCount')}: <strong className="tabular">{boundCount}</strong></span>
            </span>
            <button
              type="button"
              className={'db-strip-pill' + (scope === 'none' ? ' active' : '') + (unboundCount > 0 ? ' warn' : '')}
              onClick={() => setScope(scope === 'none' ? 'all' : 'none')}
            >
              <Unlink size={12} />
              <span>{t('dbPanel.unboundCount')}: <strong className="tabular">{unboundCount}</strong></span>
            </button>
          </div>
        )}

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
        ) : !domain && viewMode === 'grouped' ? (
          <div className="db-grouped-list">
            {groupedByDomain.map((grp) => {
              const domObj = grp.domainId ? byId.get(grp.domainId) : undefined;
              return (
                <div className="db-domain-group" key={grp.domainId || 'unbound'}>
                  <div className="db-domain-group-head">
                    <div className="db-domain-group-title">
                      {grp.domainId ? <Globe size={15} /> : <Unlink size={15} />}
                      <strong>{grp.domainName}</strong>
                      <span className="badge tabular">{grp.rows.length}</span>
                    </div>
                    <div className="db-actions">
                      {domObj && (
                        <button
                          type="button"
                          className="btn"
                          onClick={() => openCreateForDomain(domObj)}
                        >
                          <Plus size={13} /> {t('dbPanel.add')}
                        </button>
                      )}
                      {domObj && onHub && (
                        <button
                          type="button"
                          className="btn"
                          onClick={() => onHub(domObj.name, 'databases')}
                        >
                          Domain Hub <ArrowUpRight size={13} />
                        </button>
                      )}
                    </div>
                  </div>
                  <div className="db-list">
                    <div className="db-grid db-caption">
                      <span>{t('dbPanel.database')}</span>
                      <span>{t('dbPanel.user')}</span>
                      <span>{t('dbPanel.access')}</span>
                      <span>{t('services.actions')}</span>
                    </div>
                    {grp.rows.map(renderRow)}
                  </div>
                </div>
              );
            })}
          </div>
        ) : (
          <div className="db-list">
            <div className={'db-grid db-caption' + (showDomainCol ? ' has-domain-col' : '')}>
              <span>{t('dbPanel.database')}</span>
              {showDomainCol && <span>{t('dbPanel.linkedDomain')}</span>}
              <span>{t('dbPanel.user')}</span>
              <span>{t('dbPanel.access')}</span>
              <span>{t('services.actions')}</span>
            </div>
            {list.map(renderRow)}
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
            <div className="db-detail-domain-box">
              <div>
                <span className="db-detail-label">{t('dbPanel.linkedDomain')}</span>
                <strong>{binding(row)}</strong>
              </div>
              <div style={{ display: 'flex', gap: 6 }}>
                {resolveDomainName(row) && onHub && (
                  <button
                    type="button"
                    className="btn"
                    onClick={() => {
                      const dn = resolveDomainName(row);
                      close();
                      onHub(dn, 'databases');
                    }}
                  >
                    Domain Hub <ArrowUpRight size={13} />
                  </button>
                )}
                {!domain && (
                  <button type="button" className="btn" onClick={() => quickBind(row)}>
                    <Link2 size={13} /> {t('dbPanel.changeDomain')}
                  </button>
                )}
              </div>
            </div>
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
      {panel === 'bind' && row && (
        <Modal
          open
          size="sm"
          title={t('dbPanel.bindDomain')}
          subtitle={row.db_name + ' (' + engines[row.engine] + ')'}
          icon={<Link2 size={17} />}
          onClose={() => {
            if (!busy) close();
          }}
          footer={
            <>
              <button className="btn" type="button" disabled={busy} onClick={close}>
                {t('common.cancel')}
              </button>
              <button className="btn btn-primary" form="db-bind-form" type="submit" disabled={busy}>
                {t('common.save')}
              </button>
            </>
          }
        >
          <form id="db-bind-form" className="form-stack" onSubmit={save}>
            <div className="field">
              {t('dbPanel.linkedDomain')}
              <Select
                value={form.domain_id || 'none'}
                onChange={(v) => setForm({ ...form, domain_id: v === 'none' ? '' : v })}
                options={nameOptions}
              />
            </div>
            <p style={{ fontSize: 12, color: 'var(--text-muted)', margin: 0 }}>{t('dbPanel.bindHint')}</p>
            {error && <div role="alert" style={{ color: 'var(--status-danger)', fontSize: 12 }}>{error}</div>}
          </form>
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
                <div className="db-pma-auto-card">
                  <div className="db-pma-auto-top">
                    <div>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 7, flexWrap: 'wrap' }}>
                        <strong>phpMyAdmin {pmaStatus?.version || '5.2.3'}</strong>
                        <span className="badge mono">{pmaStatus?.license || 'GPL-2.0'}</span>
                        {pmaStatus?.installed && (
                          <span className="badge badge-ok">
                            <CheckCircle2 size={11} /> {t('common.installed')}
                          </span>
                        )}
                      </div>
                      <p style={{ marginTop: 4 }}>{t('dbPanel.pmaAutoDesc')}</p>
                    </div>
                  </div>
                  {pmaStatus?.installed && (
                    <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', fontSize: 11.5, color: 'var(--text-muted)' }}>
                      {pmaStatus.sha256 && <span className="mono">SHA256: {pmaStatus.sha256.slice(0, 12)}</span>}
                      <span className="mono">MariaDB: {pmaStatus.db_host}:{pmaStatus.db_port}</span>
                      {pmaStatus.auto_hint && <span className="mono">Auto: {pmaStatus.auto_hint}</span>}
                    </div>
                  )}
                  <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                    {!pmaStatus?.installed ? (
                      <button
                        type="button"
                        className="btn btn-primary"
                        disabled={pmaBusy || busy}
                        onClick={() => void installLocalPMA()}
                      >
                        {pmaBusy ? <Loader2 size={14} className="t-spin" /> : <Download size={14} />}
                        {pmaBusy ? t('dbPanel.pmaInstalling') : t('dbPanel.pmaInstallOneClick')}
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="btn btn-danger-ghost"
                        disabled={pmaBusy || busy}
                        onClick={() => void uninstallLocalPMA()}
                      >
                        <Trash2 size={14} /> {t('wm.uninstall')}
                      </button>
                    )}
                  </div>
                </div>

                <label className="field">
                  {t('dbPanel.url')} ({t('common.optional')})
                  <input
                    type="url"
                    className="input"
                    placeholder="https://pma.example.com/"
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
                    {t('dbPanel.linkedDomain')}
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
