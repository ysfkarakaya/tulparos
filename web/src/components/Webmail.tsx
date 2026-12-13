import { useState, useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Mail,
  RefreshCw,
  Send,
  Paperclip,
  ChevronLeft,
  ChevronRight,
  Pencil,
  Search,
  Reply,
  Inbox,
} from 'lucide-react';
import { ConfirmModal, Modal, PasswordInput } from './UI';
import { api } from '../api';
import '../styles/webmail.css';

interface Box {
  id: string;
  address: string;
}
interface Person {
  name: string;
  email: string;
}
interface Message {
  id: string;
  subject: string;
  preview: string;
  from?: Person[];
  to?: Person[];
  replyTo?: Person[];
  receivedAt: string;
  keywords?: Record<string, boolean>;
  hasAttachment: boolean;
}
interface Page {
  messages?: Message[];
  more?: boolean;
  text?: string;
  truncated?: boolean;
}
type Folder = 'inbox' | 'sent';
const blank = { to: '', subject: '', body: '', id: '' };

export function Webmail({ box }: { box: Box }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn wm-open" onClick={() => setOpen(true)}>
        <Mail size={14} />
        {t('wm.open')}
      </button>
      {open && <MailPanel key={box.id} box={box} close={() => setOpen(false)} />}
    </>
  );
}

function MailPanel({ box, close }: { box: Box; close: () => void }) {
  const { t, i18n } = useTranslation();
  const [password, setPassword] = useState('');
  const token = useRef('');
  const [page, setPage] = useState<Page>();
  const [folder, setFolder] = useState<Folder>('inbox');
  const [offset, setOffset] = useState(0);
  const [search, setSearch] = useState('');
  const [applied, setApplied] = useState('');
  const [reading, setReading] = useState<Page>();
  const [draft, setDraft] = useState<typeof blank>();
  const [discard, setDiscard] = useState<'quit' | 'cancel'>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [status, setStatus] = useState('');
  const active = reading?.messages?.[0];
  const [configured, setConfigured] = useState<boolean>();
  useEffect(() => {
    let live = true;
    void api<{ jmap: boolean }>('/api/v1/mail/webmail')
      .then((d) => {
        if (live) setConfigured(d.jmap);
      })
      .catch(() => {
        if (live) setError('unavailable');
      });
    return () => {
      live = false;
      token.current = '';
    };
  }, []);
  const run = async (fn: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setError('');
    setStatus('');
    try {
      await fn();
    } catch (e) {
      const key = e instanceof Error ? e.message : '';
      if (['expired', 'login'].includes(key)) {
        setPage(undefined);
        token.current = '';
        setReading(undefined);
      }
      setError(
        [
          'expired',
          'login',
          'unavailable',
          'submission',
          'invalid',
          'inactive',
          'locked',
          'limit',
          'setup',
        ].includes(key)
          ? key
          : 'unavailable',
      );
    } finally {
      setBusy(false);
      setPassword('');
    }
  };
  const request = async (action: string, fields: Record<string, unknown>) => {
    const d = await api<{ result: Page; token: string }>('/api/v1/mailboxes/' + box.id + '/webmail', {
      method: 'POST',
      body: JSON.stringify({
        action,
        ...fields,
        ...(token.current ? { token: token.current } : { password }),
      }),
    });
    token.current = d.token;
    return d.result;
  };
  const load = async (f: Folder, pos: number, q: string) => {
    const d = await request('list', { folder: f, position: pos, search: q });
    setPage(d);
    setFolder(f);
    setOffset(pos);
    setReading(undefined);
    setApplied(q);
    setSearch(q);
  };
  const seen = async (m: Message, flag: boolean) => {
    await request('seen', { id: m.id, seen: flag });
    const updated = { ...m, keywords: { ...m.keywords, $seen: flag } };
    setPage((p) => ({ ...p, messages: p?.messages?.map((item) => (item.id === m.id ? updated : item)) }));
    setReading((r) => ({ ...r, messages: [updated] }));
  };
  const openMessage = (m: Message) =>
    run(async () => {
      const d = await request('read', { id: m.id });
      setReading(d);
      const msg = d.messages?.[0];
      if (msg && !msg.keywords?.$seen) await seen(msg, true);
    });
  const send = () =>
    run(async () => {
      if (!draft) return;
      try {
        await request('send', draft);
      } catch (e) {
        if (e instanceof TypeError) throw new Error('submission');
        throw e;
      }
      setDraft(undefined);
      setReading(undefined);
      setStatus('submitted');
      await load('sent', 0, '');
    });
  const dirty = !!(draft?.body || draft?.subject || draft?.to);
  const cancel = () => {
    if (dirty) setDiscard('cancel');
    else setDraft(undefined);
  };
  const quit = () => {
    if (!busy) {
      if (dirty) setDiscard('quit');
      else close();
    }
  };
  if (discard)
    return (
      <ConfirmModal
        open
        title={t('wm.compose')}
        message={t('wm.discard')}
        confirmLabel={t('wm.dismiss')}
        onCancel={() => setDiscard(undefined)}
        onConfirm={() => {
          if (discard === 'quit') {
            close();
            return;
          }
          setDraft(undefined);
          setDiscard(undefined);
          setError('');
        }}
      />
    );
  const date = (s: string) =>
    new Date(s).toLocaleString(i18n.language, {
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    });
  const peer = (m: Message) => (folder === 'sent' ? m.to : m.from)?.[0];
  const title = (m: Message) => m.subject || t('wm.noSubject');
  return (
    <Modal
      open
      size={page ? 'xl' : 'sm'}
      title={box.address}
      subtitle={t('wm.open')}
      icon={<Mail size={18} />}
      onClose={quit}
    >
      {error && (
        <div className="wm-notice" role="alert">
          {t('wm.' + error)}
        </div>
      )}
      {status && (
        <div className="wm-notice" role="status">
          {t('wm.' + status)}
        </div>
      )}
      {!page ? (
        configured === false ? (
          <p className="wm-notice">{t('wm.setup')}</p>
        ) : (
          <form
            className="form-stack"
            onSubmit={(e) => {
              e.preventDefault();
              void run(() => load('inbox', 0, ''));
            }}
          >
            <label className="field">
              {t('wm.password')}
              <PasswordInput
                value={password}
                autoComplete="current-password"
                required
                onChange={(e) => setPassword(e.target.value)}
              />
            </label>
            <small className="wm-notice">{t('wm.hint')}</small>
            <button className="btn btn-primary" type="submit" disabled={busy || !configured}>
              {t('wm.enter')}
            </button>
          </form>
        )
      ) : draft ? (
        <form
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void send();
          }}
        >
          <label className="field">
            {t('wm.recipient')}
            <input
              className="input"
              type="email"
              required
              value={draft.to}
              onChange={(e) => setDraft({ ...draft, to: e.target.value })}
            />
          </label>
          <label className="field">
            {t('wm.subject')}
            <input
              className="input"
              required
              maxLength={240}
              value={draft.subject}
              onChange={(e) => setDraft({ ...draft, subject: e.target.value })}
            />
          </label>
          <label className="field">
            {t('wm.body')}
            <textarea
              className="input"
              rows={10}
              required
              maxLength={32000}
              value={draft.body}
              onChange={(e) => setDraft({ ...draft, body: e.target.value })}
            />
          </label>
          <div className="wm-bar">
            <button type="button" className="btn" disabled={busy} onClick={cancel}>
              {t('common.cancel')}
            </button>
            <button type="submit" className="btn btn-primary" disabled={busy || !draft.body.trim()}>
              <Send size={14} />
              {t('wm.send')}
            </button>
          </div>
        </form>
      ) : (
        <div className="wm" aria-busy={busy}>
          <div className="wm-bar">
            <div className="tabs">
              {(['inbox', 'sent'] as const).map((f) => (
                <button
                  type="button"
                  disabled={busy}
                  className={'tab-btn' + (folder === f ? ' active' : '')}
                  onClick={() => void run(() => load(f, 0, ''))}
                  key={f}
                >
                  {t('wm.' + f)}
                </button>
              ))}
            </div>
            <button
              className="btn btn-icon"
              type="button"
              disabled={busy}
              title={t('ide.refresh')}
              onClick={() => void run(() => load(folder, offset, applied))}
            >
              <RefreshCw size={14} />
            </button>
            <button
              className="btn btn-primary"
              type="button"
              disabled={busy}
              onClick={() => {
                setError('');
                setStatus('');
                setDraft(blank);
              }}
            >
              <Pencil size={14} />
              {t('wm.compose')}
            </button>
          </div>
          <div className={'wm-grid' + (active ? ' reading' : '')}>
            <div className="wm-list">
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  void run(() => load(folder, 0, search));
                }}
              >
                <input
                  type="search"
                  className="input"
                  aria-label={t('wm.search')}
                  placeholder={t('wm.search')}
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
                <button className="btn btn-icon" disabled={busy} aria-label={t('wm.search')}>
                  <Search size={14} />
                </button>
              </form>
              <div className="wm-items">
                {page.messages?.map((m) => (
                  <button
                    key={m.id}
                    type="button"
                    disabled={busy}
                    className={'wm-row' + (m.keywords?.$seen ? '' : ' unread')}
                    aria-pressed={active?.id === m.id}
                    onClick={() => void openMessage(m)}
                  >
                    <time>{date(m.receivedAt)}</time>
                    <strong>{peer(m)?.name || peer(m)?.email || '—'}</strong>
                    <span>
                      {m.hasAttachment && <Paperclip size={12} />} {title(m)}
                    </span>
                    <small>{m.preview}</small>
                  </button>
                ))}
                {!page.messages?.length && <div className="wm-empty">{t('wm.empty')}</div>}
              </div>
              {(offset > 0 || page.more) && (
                <div className="wm-bar">
                  <button
                    className="btn btn-icon"
                    type="button"
                    aria-label={t('wm.prev')}
                    disabled={busy || !offset}
                    onClick={() => void run(() => load(folder, offset - 25, applied))}
                  >
                    <ChevronLeft size={14} />
                  </button>
                  <span>
                    {offset + 1}–{offset + (page.messages?.length || 0)}
                  </span>
                  <button
                    className="btn btn-icon"
                    type="button"
                    aria-label={t('wm.next')}
                    disabled={busy || !page.more}
                    onClick={() => void run(() => load(folder, offset + 25, applied))}
                  >
                    <ChevronRight size={14} />
                  </button>
                </div>
              )}
            </div>
            {active ? (
              <article className="wm-reader">
                <div className="wm-bar">
                  <button className="btn wm-back" type="button" onClick={() => setReading(undefined)}>
                    <ChevronLeft size={14} />
                    {t('wm.back')}
                  </button>
                  <button
                    className="btn"
                    type="button"
                    disabled={busy}
                    onClick={() => void run(() => seen(active, !active.keywords?.$seen))}
                  >
                    {t(active.keywords?.$seen ? 'wm.unread' : 'wm.read')}
                  </button>
                  {folder === 'inbox' && (
                    <button
                      className="btn"
                      type="button"
                      disabled={busy}
                      onClick={() =>
                        setDraft({
                          ...blank,
                          to: active.replyTo?.[0]?.email || active.from?.[0]?.email || '',
                          subject: /^re:/i.test(active.subject) ? active.subject : 'Re: ' + title(active),
                          id: active.id,
                        })
                      }
                    >
                      <Reply size={14} />
                      {t('wm.reply')}
                    </button>
                  )}
                </div>
                <h3>{title(active)}</h3>
                <strong>{peer(active)?.name}</strong>
                <div>
                  {peer(active)?.email} · {date(active.receivedAt)}
                </div>
                <p>{reading?.text || active.preview || t('wm.noText')}</p>
                {(active.hasAttachment || reading?.truncated || !reading?.text) && (
                  <small>{t('wm.limited')}</small>
                )}
              </article>
            ) : (
              <div className="wm-empty">
                <Inbox size={28} />
                {t('wm.select')}
              </div>
            )}
          </div>
        </div>
      )}
    </Modal>
  );
}
