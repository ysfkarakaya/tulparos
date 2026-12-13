import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  Bold,
  Check,
  CheckSquare,
  ChevronLeft,
  ChevronRight,
  Code,
  Copy,
  Download,
  ExternalLink,
  FileText,
  Filter,
  Folder,
  FolderPlus,
  Forward,
  Globe,
  Inbox,
  Italic,
  Link as LinkIcon,
  List,
  ListOrdered,
  Loader2,
  LogOut,
  Mail,
  MailOpen,
  Menu,
  Moon,
  Paperclip,
  Pencil,
  Plus,
  Quote,
  RefreshCw,
  Reply,
  ReplyAll,
  Save,
  Search,
  Send,
  Settings,
  ShieldAlert,
  Smartphone,
  Square,
  Star,
  Sun,
  Trash2,
  Underline,
  UserPlus,
  Users,
  X,
} from 'lucide-react';
import { api } from '../api';
import { ConfirmModal, Modal, PasswordInput, Select, ToggleSwitch } from './UI';
import '../styles/webmail.css';

interface Box {
  id: string;
  address: string;
}

interface ProFolder {
  slug: string;
  name: string;
  role: string;
  unread: number;
  total: number;
}

interface ProAttachment {
  id: string;
  filename: string;
  content_type: string;
  size_bytes: number;
}

interface ProMessage {
  id: string;
  folder: string;
  subject: string;
  from_name: string;
  from_addr: string;
  to: string[];
  cc: string[];
  bcc?: string[];
  reply_to?: string;
  snippet: string;
  text_body?: string;
  html_body?: string;
  raw_headers?: string;
  is_seen: boolean;
  is_starred: boolean;
  is_draft: boolean;
  has_attachments: boolean;
  size_bytes: number;
  in_reply_to?: string;
  received_at: string;
  attachments?: ProAttachment[];
}

interface Contact {
  id: string;
  name: string;
  email: string;
  company: string;
  phone: string;
  notes: string;
  favorite: boolean;
}

interface MailFilterRule {
  id: string;
  name: string;
  field: 'from' | 'subject' | 'body';
  contains: string;
  action: 'move' | 'star' | 'mark_read' | 'trash';
  target: string;
  enabled: boolean;
}

interface WebmailPrefs {
  display_name: string;
  signature_html: string;
  auto_reply_enabled: boolean;
  auto_reply_subject: string;
  auto_reply_body: string;
  auto_reply_start: string;
  auto_reply_end: string;
  filters: MailFilterRule[];
}

interface WebmailState {
  mailbox: { id: string; address: string; quota_mb: number; used_mb: number; hourly_limit: number };
  siblings: Box[];
  transport: string;
  needs_password: boolean;
  folders: ProFolder[];
  prefs: WebmailPrefs;
  engines: Array<{ id: string; name: string; installed: boolean; active: boolean }>;
  webmail_config: { enabled: boolean; provider: string; url: string; auto_subdomain: boolean; imap_host?: string; imap_port?: number };
}

interface ClientConfig {
  email: string;
  domain: string;
  username: string;
  imap_host: string;
  imap_port: number;
  imap_security: string;
  pop3_host: string;
  pop3_port: number;
  pop3_security: string;
  smtp_host: string;
  smtp_port: number;
  smtp_security: string;
  webmail_url: string;
  jmap_url?: string;
}

interface ComposeDraft {
  draft_id: string;
  to: string;
  cc: string;
  bcc: string;
  subject: string;
  html_body: string;
  in_reply_to: string;
  showCC: boolean;
  files: File[];
}

const emptyCompose = (): ComposeDraft => ({
  draft_id: '',
  to: '',
  cc: '',
  bcc: '',
  subject: '',
  html_body: '',
  in_reply_to: '',
  showCC: false,
  files: [],
});

function formatBytes(n: number): string {
  if (n < 1024) return n + ' B';
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
  return (n / (1024 * 1024)).toFixed(2) + ' MB';
}

function initials(name?: string, email?: string): string {
  const src = (name || email || '?').trim();
  const parts = src.split(/[\s@._-]+/).filter(Boolean);
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
  return src.slice(0, 2).toUpperCase();
}

function folderIcon(role: string) {
  switch (role) {
    case 'inbox':
      return <Inbox size={15} />;
    case 'starred':
      return <Star size={15} />;
    case 'sent':
      return <Send size={15} />;
    case 'drafts':
      return <FileText size={15} />;
    case 'archive':
      return <Archive size={15} />;
    case 'junk':
      return <ShieldAlert size={15} />;
    case 'trash':
      return <Trash2 size={15} />;
    default:
      return <Folder size={15} />;
  }
}

export function Webmail({ box }: { box: Box }) {
  const { t } = useTranslation();
  const [opening, setOpening] = useState(false);

  const openInNewTab = async () => {
    if (opening) return;
    setOpening(true);
    // Open tab synchronously inside click handler so browser popup blockers allow it
    const tab = window.open('about:blank', '_blank');
    try {
      const d = await api<{ url: string }>(`/api/v1/webmail/boxes/${box.id}/sso`, {
        method: 'POST',
      });
      if (tab) {
        tab.location.href = d.url;
      } else {
        window.open(d.url, '_blank', 'noopener');
      }
    } catch {
      const fallback = `/webmail?email=${encodeURIComponent(box.address)}`;
      if (tab) tab.location.href = fallback;
      else window.open(fallback, '_blank', 'noopener');
    } finally {
      setOpening(false);
    }
  };

  return (
    <button
      type="button"
      className="btn wm-open"
      disabled={opening}
      onClick={() => void openInNewTab()}
      title={t('wm.openNewTabHint')}
    >
      {opening ? <Loader2 size={13} className="t-spin" /> : <Mail size={14} />}
      {t('wm.open')}
      <ExternalLink size={11} />
    </button>
  );
}

export function MailClientConfigBtn({ box, standalone = false }: { box: Box; standalone?: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [cfg, setCfg] = useState<ClientConfig | null>(null);
  const [copied, setCopied] = useState('');

  const endpointBase = standalone
    ? '/api/v1/wm-client/client-config'
    : `/api/v1/mailboxes/${box.id}/client-config`;

  useEffect(() => {
    if (!open) return;
    void api<{ client_config: ClientConfig }>(endpointBase)
      .then((d) => setCfg(d.client_config))
      .catch(() => setCfg(null));
  }, [open, endpointBase]);

  const directWebmailURL = `${window.location.origin}/webmail?email=${encodeURIComponent(box.address)}`;

  const copyVal = async (val: string, key = val) => {
    try {
      await navigator.clipboard.writeText(val);
      setCopied(key);
      setTimeout(() => setCopied(''), 1800);
    } catch {
      // ignore
    }
  };

  const copyShareCard = () => {
    if (!cfg) return;
    const text = [
      `Webmail Giriş Adresi: ${directWebmailURL}`,
      cfg.webmail_url ? `Alternatif Webmail: ${cfg.webmail_url}` : '',
      `E-Posta Adresi: ${cfg.email}`,
      `Kullanıcı Adı: ${cfg.username}`,
      `Gelen Sunucu (IMAP ${cfg.imap_security}): ${cfg.imap_host}:${cfg.imap_port}`,
      `Giden Sunucu (SMTP ${cfg.smtp_security}): ${cfg.smtp_host}:${cfg.smtp_port}`,
      `POP3 (${cfg.pop3_security}): ${cfg.pop3_host}:${cfg.pop3_port}`,
    ]
      .filter(Boolean)
      .join('\n');
    void copyVal(text, '__share__');
  };

  return (
    <>
      <button
        type="button"
        className="btn"
        title={t('wm.connectDevices')}
        onClick={() => setOpen(true)}
      >
        <Smartphone size={13} />
        <span className="wm-hide-xs">{t('wm.devicesShort')}</span>
      </button>
      <Modal
        open={open}
        size="md"
        onClose={() => setOpen(false)}
        title={t('wm.connectDevices')}
        subtitle={box.address}
        icon={<Smartphone size={17} />}
      >
        {!cfg ? (
          <div className="wm-empty" style={{ padding: 28 }}>
            <Loader2 size={18} className="t-spin" />
          </div>
        ) : (
          <div className="wm-dev-wrap">
            <div className="wm-share-box">
              <div>
                <strong>{t('wm.shareWithClientTitle')}</strong>
                <small>{t('wm.shareWithClientSub')}</small>
              </div>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <button type="button" className="btn btn-primary" onClick={copyShareCard}>
                  {copied === '__share__' ? <Check size={14} /> : <Copy size={14} />}
                  {copied === '__share__' ? t('topbar.copied') : t('wm.copyClientDetails')}
                </button>
                <a
                  className="btn"
                  href={directWebmailURL}
                  target="_blank"
                  rel="noopener noreferrer"
                  style={{ textDecoration: 'none' }}
                >
                  {t('wm.openLoginPage')} <ExternalLink size={13} />
                </a>
              </div>
            </div>

            <div className="wm-dev-downloads">
              <a
                className="btn"
                href={`${endpointBase}?format=mobileconfig`}
                download
              >
                <Download size={14} /> Apple Mail / iOS (.mobileconfig)
              </a>
              <a
                className="btn"
                href={`${endpointBase}?format=autoconfig`}
                download
              >
                <Download size={14} /> Thunderbird / Outlook (.xml)
              </a>
            </div>
            <div className="wm-dev-grid">
              {[
                { label: t('wm.standaloneUrl'), val: directWebmailURL },
                { label: t('wm.username'), val: cfg.username },
                { label: `IMAP (${cfg.imap_security})`, val: `${cfg.imap_host}:${cfg.imap_port}` },
                { label: `POP3 (${cfg.pop3_security})`, val: `${cfg.pop3_host}:${cfg.pop3_port}` },
                { label: `SMTP (${cfg.smtp_security})`, val: `${cfg.smtp_host}:${cfg.smtp_port}` },
                { label: 'Webmail Subdomain', val: cfg.webmail_url },
              ].map((item) => (
                <button
                  type="button"
                  key={item.label}
                  className="wm-dev-row"
                  onClick={() => void copyVal(item.val)}
                >
                  <span>{item.label}</span>
                  <code className="mono">{item.val}</code>
                  {copied === item.val ? <Check size={14} className="wm-ok" /> : <Copy size={14} />}
                </button>
              ))}
            </div>
          </div>
        )}
      </Modal>
    </>
  );
}

interface WorkspaceProps {
  initialBox: Box;
  onClose?: () => void;
  standalone?: boolean;
  brandName?: string;
  theme?: 'dark' | 'light';
  onToggleTheme?: () => void;
  onToggleLang?: () => void;
  onLogout?: () => void;
}

export function ProMailWorkspace({
  initialBox,
  onClose,
  standalone = false,
  brandName = 'TulparOS',
  theme,
  onToggleTheme,
  onToggleLang,
  onLogout,
}: WorkspaceProps) {
  const { t, i18n } = useTranslation();
  const [boxId, setBoxId] = useState(initialBox.id);
  const [state, setState] = useState<WebmailState | null>(null);
  const [imapToken, setImapToken] = useState('');
  const [imapPassword, setImapPassword] = useState('');
  const [view, setView] = useState<'mail' | 'contacts' | 'settings'>('mail');
  const [folder, setFolder] = useState('inbox');
  const [filter, setFilter] = useState<'all' | 'unread' | 'starred' | 'attachments'>('all');
  const [search, setSearch] = useState('');
  const [appliedSearch, setAppliedSearch] = useState('');
  const [page, setPage] = useState(1);
  const [messages, setMessages] = useState<ProMessage[]>([]);
  const [total, setTotal] = useState(0);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [activeMsg, setActiveMsg] = useState<ProMessage | null>(null);
  const [readMode, setReadMode] = useState<'html' | 'text'>('html');
  const [showHeaders, setShowHeaders] = useState(false);
  const [compose, setCompose] = useState<ComposeDraft | null>(null);
  const [confirmDiscard, setConfirmDiscard] = useState<'compose' | 'close' | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [addingFolder, setAddingFolder] = useState(false);
  const [busy, setBusy] = useState(false);
  const [sending, setSending] = useState(false);
  const [banner, setBanner] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  // Contacts state
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [contactSearch, setContactSearch] = useState('');
  const [contactForm, setContactForm] = useState<Omit<Contact, 'id'> & { id?: string }>({
    name: '',
    email: '',
    company: '',
    phone: '',
    notes: '',
    favorite: false,
  });

  // Prefs state
  const [prefs, setPrefs] = useState<WebmailPrefs>({
    display_name: '',
    signature_html: '',
    auto_reply_enabled: false,
    auto_reply_subject: '',
    auto_reply_body: '',
    auto_reply_start: '',
    auto_reply_end: '',
    filters: [],
  });
  const [newRule, setNewRule] = useState<Omit<MailFilterRule, 'id'>>({
    name: '',
    field: 'subject',
    contains: '',
    action: 'move',
    target: 'archive',
    enabled: true,
  });

  const editorRef = useRef<HTMLDivElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const apiBase = standalone ? '/api/v1/wm-client' : `/api/v1/webmail/boxes/${boxId}`;

  const authHeaders = useCallback((): Record<string, string> => {
    return !standalone && imapToken ? { 'X-Webmail-Token': imapToken } : {};
  }, [standalone, imapToken]);

  const flash = useCallback((kind: 'ok' | 'err', text: string) => {
    setBanner({ kind, text });
    setTimeout(() => {
      setBanner((cur) => (cur?.text === text ? null : cur));
    }, 4500);
  }, []);

  const loadState = useCallback(async () => {
    try {
      const d = await api<WebmailState>(`${apiBase}/state`, {
        headers: authHeaders(),
      });
      setState(d);
      if (d.prefs) setPrefs(d.prefs);
      return d;
    } catch (e) {
      flash('err', e instanceof Error ? e.message : t('wm.unavailable'));
      return null;
    }
  }, [apiBase, authHeaders, flash, t]);

  const loadMessages = useCallback(
    async (f = folder, flt = filter, q = appliedSearch, p = page) => {
      setBusy(true);
      try {
        const qs = new URLSearchParams({
          folder: f,
          filter: flt,
          q,
          page: String(p),
        });
        const d = await api<{ messages: ProMessage[]; total: number }>(
          `${apiBase}/messages?${qs.toString()}`,
          { headers: authHeaders() },
        );
        setMessages(d.messages || []);
        setTotal(d.total || 0);
        setSelectedIds(new Set());
      } catch (e) {
        flash('err', e instanceof Error ? e.message : t('wm.unavailable'));
      } finally {
        setBusy(false);
      }
    },
    [apiBase, folder, filter, appliedSearch, page, authHeaders, flash, t],
  );

  const loadContacts = useCallback(
    async (q = contactSearch) => {
      try {
        const d = await api<{ contacts: Contact[] }>(
          `${apiBase}/contacts?q=${encodeURIComponent(q)}`,
        );
        setContacts(d.contacts || []);
      } catch {
        setContacts([]);
      }
    },
    [apiBase, contactSearch],
  );

  useEffect(() => {
    void loadState().then((st) => {
      if (st && !st.needs_password) {
        void loadMessages('inbox', 'all', '', 1);
        void loadContacts('');
      }
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [boxId, imapToken]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !confirmDiscard) {
        if (compose) {
          if (compose.to || compose.subject || compose.html_body) setConfirmDiscard('compose');
          else setCompose(null);
        } else if (!standalone && onClose) {
          onClose();
        }
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [compose, confirmDiscard, standalone, onClose]);

  const handleIMAPLogin = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const unlockUrl = standalone ? '/api/v1/wm-client/imap-unlock' : `/api/v1/webmail/boxes/${boxId}/session`;
      const d = await api<{ token?: string }>(unlockUrl, {
        method: 'POST',
        body: JSON.stringify({ password: imapPassword }),
      });
      setImapPassword('');
      if (d.token) setImapToken(d.token);
      else await loadState();
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.login'));
    } finally {
      setBusy(false);
    }
  };

  const openMessage = async (m: ProMessage) => {
    if (m.is_draft) {
      // Re-open draft directly in composer
      try {
        const d = await api<{ message: ProMessage }>(`${apiBase}/messages/${m.id}`, {
          headers: authHeaders(),
        });
        const full = d.message;
        setCompose({
          draft_id: full.id,
          to: (full.to || []).join(', '),
          cc: (full.cc || []).join(', '),
          bcc: (full.bcc || []).join(', '),
          subject: full.subject || '',
          html_body: full.html_body || full.text_body || '',
          in_reply_to: full.in_reply_to || '',
          showCC: Boolean((full.cc || []).length || (full.bcc || []).length),
          files: [],
        });
        setActiveMsg(null);
        setTimeout(() => {
          if (editorRef.current) editorRef.current.innerHTML = full.html_body || full.text_body || '';
        }, 10);
      } catch {
        flash('err', t('wm.unavailable'));
      }
      return;
    }

    setBusy(true);
    setCompose(null);
    setShowHeaders(false);
    try {
      const d = await api<{ message: ProMessage }>(`${apiBase}/messages/${m.id}`, {
        headers: authHeaders(),
      });
      setActiveMsg(d.message);
      setReadMode(d.message.html_body ? 'html' : 'text');
      if (!m.is_seen) {
        setMessages((prev) => prev.map((x) => (x.id === m.id ? { ...x, is_seen: true } : x)));
        void loadState();
      }
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.unavailable'));
    } finally {
      setBusy(false);
    }
  };

  const startCompose = (preset?: Partial<ComposeDraft>) => {
    const sig = prefs.signature_html
      ? `<br><br><div class="wm-sig" style="border-top:1px solid #cbd5e1;padding-top:8px;color:#64748b">${prefs.signature_html}</div>`
      : '';
    const next: ComposeDraft = {
      ...emptyCompose(),
      html_body: preset?.html_body !== undefined ? preset.html_body : sig,
      ...preset,
    };
    setView('mail');
    setActiveMsg(null);
    setCompose(next);
    setTimeout(() => {
      if (editorRef.current) editorRef.current.innerHTML = next.html_body;
    }, 10);
  };

  const replyToMsg = (m: ProMessage, mode: 'reply' | 'replyAll' | 'forward') => {
    const quoted = `<br><br><blockquote style="margin:0;padding-left:12px;border-left:3px solid #94a3b8;color:#64748b">
      <div><strong>${m.from_name || m.from_addr}</strong> (${new Date(m.received_at).toLocaleString(i18n.language)}):</div>
      <div>${m.html_body || (m.text_body || m.snippet || '').replace(/\n/g, '<br>')}</div>
    </blockquote>`;
    const sig = prefs.signature_html ? `<br><br><div>${prefs.signature_html}</div>` : '';
    const subjBase = m.subject || t('wm.noSubject');
    if (mode === 'forward') {
      startCompose({
        subject: /^fwd:/i.test(subjBase) ? subjBase : 'Fwd: ' + subjBase,
        html_body: sig + quoted,
      });
      return;
    }
    const selfAddr = state?.mailbox.address.toLowerCase() || '';
    const toAddr = m.reply_to || m.from_addr;
    const ccList =
      mode === 'replyAll'
        ? [...(m.to || []), ...(m.cc || [])].filter(
            (addr) => addr.toLowerCase() !== selfAddr && addr.toLowerCase() !== toAddr.toLowerCase(),
          )
        : [];
    startCompose({
      to: toAddr,
      cc: ccList.join(', '),
      showCC: ccList.length > 0,
      subject: /^re:/i.test(subjBase) ? subjBase : 'Re: ' + subjBase,
      in_reply_to: m.id,
      html_body: sig + quoted,
    });
  };

  const execFmt = (cmd: string, value?: string) => {
    editorRef.current?.focus();
    document.execCommand(cmd, false, value);
    if (editorRef.current && compose) {
      setCompose({ ...compose, html_body: editorRef.current.innerHTML });
    }
  };

  const submitMail = async (asDraft: boolean) => {
    if (!compose) return;
    const html = editorRef.current ? editorRef.current.innerHTML : compose.html_body;
    const text = editorRef.current ? editorRef.current.innerText : html;
    if (!asDraft && !compose.to.trim()) {
      flash('err', t('wm.recipientRequired'));
      return;
    }
    setSending(true);
    try {
      const fd = new FormData();
      fd.append('to', compose.to);
      fd.append('cc', compose.cc);
      fd.append('bcc', compose.bcc);
      fd.append('subject', compose.subject);
      fd.append('html_body', html);
      fd.append('text_body', text);
      fd.append('in_reply_to', compose.in_reply_to);
      fd.append('draft_id', compose.draft_id);
      for (const f of compose.files) {
        fd.append('attachments', f);
      }
      const endpoint = asDraft ? `${apiBase}/drafts` : `${apiBase}/send`;
      const res = await fetch(endpoint, { method: 'POST', credentials: 'include', headers: authHeaders(), body: fd });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || t('wm.submission'));

      setCompose(null);
      flash('ok', asDraft ? t('wm.draftSaved') : data.detail || t('wm.submitted'));
      await loadState();
      await loadMessages(folder, filter, appliedSearch, page);
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.submission'));
    } finally {
      setSending(false);
    }
  };

  const runBulk = async (action: string, ids: string[], targetFolder = '') => {
    try {
      await api(`${apiBase}/messages/bulk`, {
        method: 'POST',
        body: JSON.stringify({ action, ids, target_folder: targetFolder }),
      });
      if (action === 'delete' || action === 'archive' || action === 'spam' || action === 'move' || action === 'empty_trash') {
        if (activeMsg && (action === 'empty_trash' || ids.includes(activeMsg.id))) {
          setActiveMsg(null);
        }
      } else if (activeMsg && ids.includes(activeMsg.id)) {
        if (action === 'star') setActiveMsg({ ...activeMsg, is_starred: true });
        if (action === 'unstar') setActiveMsg({ ...activeMsg, is_starred: false });
        if (action === 'mark_read') setActiveMsg({ ...activeMsg, is_seen: true });
        if (action === 'mark_unread') setActiveMsg({ ...activeMsg, is_seen: false });
      }
      await loadState();
      await loadMessages(folder, filter, appliedSearch, page);
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.unavailable'));
    }
  };

  const createCustomFolder = async (e: FormEvent) => {
    e.preventDefault();
    if (!newFolderName.trim()) return;
    try {
      await api(`${apiBase}/folders`, {
        method: 'POST',
        body: JSON.stringify({ name: newFolderName.trim() }),
      });
      setNewFolderName('');
      setAddingFolder(false);
      await loadState();
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.unavailable'));
    }
  };

  const deleteCustomFolder = async (slug: string) => {
    try {
      await api(`${apiBase}/folders/${encodeURIComponent(slug)}`, { method: 'DELETE' });
      if (folder === slug) {
        setFolder('inbox');
        await loadMessages('inbox', 'all', '', 1);
      }
      await loadState();
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.unavailable'));
    }
  };

  const saveContact = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await api(`${apiBase}/contacts`, {
        method: 'POST',
        body: JSON.stringify(contactForm),
      });
      setContactForm({ name: '', email: '', company: '', phone: '', notes: '', favorite: false });
      flash('ok', t('wm.contactSaved'));
      await loadContacts();
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.invalid'));
    }
  };

  const deleteContact = async (cid: string) => {
    try {
      await api(`${apiBase}/contacts/${cid}`, { method: 'DELETE' });
      await loadContacts();
    } catch {
      flash('err', t('wm.unavailable'));
    }
  };

  const savePrefs = async (e?: FormEvent) => {
    e?.preventDefault();
    try {
      await api(`${apiBase}/prefs`, {
        method: 'PUT',
        body: JSON.stringify(prefs),
      });
      flash('ok', t('common.updatedOk'));
      await loadState();
    } catch (err) {
      flash('err', err instanceof Error ? err.message : t('wm.unavailable'));
    }
  };

  const addFilterRule = () => {
    if (!newRule.name.trim() || !newRule.contains.trim()) return;
    setPrefs((p) => ({
      ...p,
      filters: [...(p.filters || []), { ...newRule, id: 'r-' + Date.now() }],
    }));
    setNewRule({ name: '', field: 'subject', contains: '', action: 'move', target: 'archive', enabled: true });
  };

  const quotaPct = useMemo(() => {
    if (!state?.mailbox.quota_mb) return 0;
    return Math.min(100, Math.round((state.mailbox.used_mb / state.mailbox.quota_mb) * 100));
  }, [state]);

  const externalLaunch = useMemo(() => {
    if (!state?.webmail_config) return null;
    const cfg = state.webmail_config;
    if (cfg.url) {
      return { label: cfg.provider === 'roundcube' ? 'Roundcube' : cfg.provider === 'snappymail' ? 'SnappyMail' : 'Webmail', url: cfg.url };
    }
    if (cfg.auto_subdomain && (cfg.provider === 'roundcube' || cfg.provider === 'snappymail')) {
      const domain = state.mailbox.address.split('@')[1];
      if (domain) {
        return {
          label: cfg.provider === 'roundcube' ? 'Roundcube' : 'SnappyMail',
          url: `https://webmail.${domain}`,
        };
      }
    }
    return null;
  }, [state]);

  const formatDate = (iso: string) => {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleString(i18n.language, {
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    });
  };

  const htmlIframeDoc = (html: string) => `<!doctype html><html><head><meta charset="utf-8"><style>
    body { margin: 0; padding: 16px; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, sans-serif; font-size: 14px; line-height: 1.65; color: #0f172a; background: #ffffff; word-break: break-word; }
    img { max-width: 100%; height: auto; }
    a { color: #0284c7; }
    pre, code { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12.5px; background: #f1f5f9; padding: 2px 5px; border-radius: 4px; }
    blockquote { border-left: 3px solid #cbd5e1; margin: 10px 0; padding-left: 12px; color: #475569; }
  </style></head><body>${html}</body></html>`;

  const allSelected = messages.length > 0 && selectedIds.size === messages.length;
  const selectableFolders = (state?.folders || []).filter((f) => f.slug !== 'starred');

  return (
    <div
      className={standalone ? 'wm-standalone-root' : 'wm-overlay'}
      role={standalone ? 'application' : 'dialog'}
      aria-modal={standalone ? undefined : true}
      aria-label={`${brandName} Webmail`}
    >
      <div className={'wm-app' + (standalone ? ' standalone' : '')}>
        {/* Top Bar */}
        <header className="wm-topbar">
          <div className="wm-top-left">
            <button
              type="button"
              className="btn btn-icon wm-menu-toggle"
              onClick={() => setDrawerOpen((v) => !v)}
              aria-label="Menu"
            >
              <Menu size={16} />
            </button>
            <div className="wm-brand">
              <span className="wm-brand-icon">
                <Mail size={16} />
              </span>
              <div>
                <strong>{brandName} Webmail</strong>
                <span className="wm-transport-tag mono">
                  {(state?.transport || 'local').toUpperCase()}
                </span>
              </div>
            </div>
            {state && state.siblings.length > 1 ? (
              <div style={{ minWidth: 210 }}>
                <Select
                  mono
                  size="sm"
                  value={boxId}
                  onChange={(v) => {
                    setBoxId(v);
                    setActiveMsg(null);
                    setCompose(null);
                    setImapToken('');
                  }}
                  options={state.siblings.map((sb) => ({ value: sb.id, label: sb.address }))}
                />
              </div>
            ) : (
              <span className="wm-addr-pill mono">{state?.mailbox.address || initialBox.address}</span>
            )}
          </div>

          <div className="wm-top-right">
            {standalone && (
              <MailClientConfigBtn
                box={{ id: boxId, address: state?.mailbox.address || initialBox.address }}
                standalone
              />
            )}
            {externalLaunch && (
              <a
                href={externalLaunch.url}
                target="_blank"
                rel="noopener noreferrer"
                className="btn"
                style={{ textDecoration: 'none' }}
              >
                {externalLaunch.label} <ExternalLink size={13} />
              </a>
            )}
            {standalone && onToggleLang && (
              <button type="button" className="btn" onClick={onToggleLang}>
                <Globe size={13} /> {i18n.language.toUpperCase()}
              </button>
            )}
            {standalone && onToggleTheme && (
              <button type="button" className="btn btn-icon" onClick={onToggleTheme} aria-label="Theme">
                {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
              </button>
            )}
            <button
              type="button"
              className="btn btn-icon"
              title={t('ide.refresh')}
              disabled={busy}
              onClick={() => {
                void loadState();
                void loadMessages(folder, filter, appliedSearch, page);
              }}
            >
              <RefreshCw size={15} className={busy ? 't-spin' : ''} />
            </button>
            {standalone && onLogout ? (
              <button
                type="button"
                className="btn"
                onClick={onLogout}
                title={t('wm.signOut')}
              >
                <LogOut size={14} />
                <span className="wm-hide-xs">{t('wm.signOut')}</span>
              </button>
            ) : (
              onClose && (
                <button
                  type="button"
                  className="btn btn-icon"
                  title={t('common.close')}
                  onClick={() => {
                    if (compose && (compose.to || compose.subject || compose.html_body)) setConfirmDiscard('close');
                    else onClose();
                  }}
                >
                  <X size={16} />
                </button>
              )
            )}
          </div>
        </header>

        {banner && (
          <div className={'wm-banner ' + banner.kind} role={banner.kind === 'err' ? 'alert' : 'status'}>
            <span>{banner.text}</span>
            <button type="button" onClick={() => setBanner(null)}>
              <X size={13} />
            </button>
          </div>
        )}

        {/* IMAP Password Gate if Admin configured external IMAP */}
        {state?.needs_password ? (
          <div className="wm-gate">
            <form className="wm-gate-card card form-stack" onSubmit={handleIMAPLogin}>
              <div className="wm-brand">
                <span className="wm-brand-icon">
                  <Mail size={18} />
                </span>
                <div>
                  <strong>{state.mailbox.address}</strong>
                  <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                    IMAP: {state.webmail_config.imap_host}:{state.webmail_config.imap_port}
                  </div>
                </div>
              </div>
              <label className="field">
                {t('wm.password')}
                <PasswordInput
                  required
                  value={imapPassword}
                  onChange={(e) => setImapPassword(e.target.value)}
                />
              </label>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {busy ? <Loader2 size={14} className="t-spin" /> : null}
                {t('wm.enter')}
              </button>
            </form>
          </div>
        ) : (
          <div className="wm-body">
            {/* Left Sidebar */}
            <aside className={'wm-rail' + (drawerOpen ? ' open' : '')}>
              <button
                type="button"
                className="btn btn-primary wm-compose-cta"
                onClick={() => {
                  startCompose();
                  setDrawerOpen(false);
                }}
              >
                <Pencil size={15} /> {t('wm.compose')}
              </button>

              <nav className="wm-folders" aria-label="Folders">
                {(state?.folders || []).map((f) => (
                  <div className="wm-folder-row" key={f.slug}>
                    <button
                      type="button"
                      className={'wm-folder-btn' + (view === 'mail' && folder === f.slug ? ' active' : '')}
                      onClick={() => {
                        setView('mail');
                        setFolder(f.slug);
                        setPage(1);
                        setActiveMsg(null);
                        setCompose(null);
                        setDrawerOpen(false);
                        void loadMessages(f.slug, filter, appliedSearch, 1);
                      }}
                    >
                      {folderIcon(f.role)}
                      <span className="wm-folder-name">{f.name}</span>
                      {f.unread > 0 && <span className="wm-unread-pill tabular">{f.unread}</span>}
                      {f.unread === 0 && f.total > 0 && (
                        <span className="wm-total-pill tabular">{f.total}</span>
                      )}
                    </button>
                    {f.role === 'custom' && (
                      <button
                        type="button"
                        className="wm-folder-del"
                        title={t('common.delete')}
                        onClick={() => void deleteCustomFolder(f.slug)}
                      >
                        <X size={12} />
                      </button>
                    )}
                  </div>
                ))}
              </nav>

              {addingFolder ? (
                <form className="wm-new-folder" onSubmit={createCustomFolder}>
                  <input
                    className="input"
                    autoFocus
                    placeholder={t('wm.folderName')}
                    value={newFolderName}
                    onChange={(e) => setNewFolderName(e.target.value)}
                  />
                  <button type="submit" className="btn btn-primary btn-icon">
                    <Check size={13} />
                  </button>
                  <button type="button" className="btn btn-icon" onClick={() => setAddingFolder(false)}>
                    <X size={13} />
                  </button>
                </form>
              ) : (
                <button
                  type="button"
                  className="wm-add-folder-btn"
                  onClick={() => setAddingFolder(true)}
                >
                  <FolderPlus size={14} /> {t('wm.newFolder')}
                </button>
              )}

              <div className="wm-rail-divider" />

              <button
                type="button"
                className={'wm-folder-btn' + (view === 'contacts' ? ' active' : '')}
                onClick={() => {
                  setView('contacts');
                  setDrawerOpen(false);
                  void loadContacts();
                }}
              >
                <Users size={15} />
                <span className="wm-folder-name">{t('wm.contacts')}</span>
                <span className="wm-total-pill tabular">{contacts.length}</span>
              </button>
              <button
                type="button"
                className={'wm-folder-btn' + (view === 'settings' ? ' active' : '')}
                onClick={() => {
                  setView('settings');
                  setDrawerOpen(false);
                }}
              >
                <Settings size={15} />
                <span className="wm-folder-name">{t('wm.settings')}</span>
              </button>

              {state && (
                <div className="wm-quota">
                  <div className="wm-quota-head">
                    <span>{t('mailDns.quota')}</span>
                    <span className="mono tabular">
                      {state.mailbox.used_mb} / {state.mailbox.quota_mb} MB
                    </span>
                  </div>
                  <div className="wm-quota-bar">
                    <div style={{ width: `${quotaPct}%` }} />
                  </div>
                </div>
              )}
            </aside>

            {/* Main Content */}
            {view === 'contacts' ? (
              <section className="wm-subview">
                <div className="wm-subview-head">
                  <div>
                    <h3>{t('wm.contacts')}</h3>
                    <p>{t('wm.contactsSub')}</p>
                  </div>
                  <div className="t-input-wrap has-prefix" style={{ width: 260 }}>
                    <span className="t-input-prefix">
                      <Search size={14} />
                    </span>
                    <input
                      type="search"
                      className="input"
                      placeholder={t('wm.searchContacts')}
                      value={contactSearch}
                      onChange={(e) => {
                        setContactSearch(e.target.value);
                        void loadContacts(e.target.value);
                      }}
                    />
                  </div>
                </div>

                <div className="wm-contacts-grid">
                  <form className="card form-stack" onSubmit={saveContact}>
                    <div style={{ fontWeight: 600, fontSize: 13.5, display: 'flex', alignItems: 'center', gap: 6 }}>
                      <UserPlus size={15} /> {contactForm.id ? t('common.edit') : t('wm.addContact')}
                    </div>
                    <label className="field">
                      {t('wm.contactName')}
                      <input
                        className="input"
                        required
                        value={contactForm.name}
                        onChange={(e) => setContactForm({ ...contactForm, name: e.target.value })}
                      />
                    </label>
                    <label className="field">
                      {t('wm.contactEmail')}
                      <input
                        className="input mono"
                        type="email"
                        required
                        value={contactForm.email}
                        onChange={(e) => setContactForm({ ...contactForm, email: e.target.value })}
                      />
                    </label>
                    <div className="form-grid-2">
                      <label className="field">
                        {t('wm.contactCompany')}
                        <input
                          className="input"
                          value={contactForm.company}
                          onChange={(e) => setContactForm({ ...contactForm, company: e.target.value })}
                        />
                      </label>
                      <label className="field">
                        {t('wm.contactPhone')}
                        <input
                          className="input mono"
                          value={contactForm.phone}
                          onChange={(e) => setContactForm({ ...contactForm, phone: e.target.value })}
                        />
                      </label>
                    </div>
                    <div style={{ display: 'flex', gap: 8 }}>
                      <button type="submit" className="btn btn-primary">
                        <Save size={13} /> {t('common.save')}
                      </button>
                      {contactForm.id && (
                        <button
                          type="button"
                          className="btn"
                          onClick={() =>
                            setContactForm({ name: '', email: '', company: '', phone: '', notes: '', favorite: false })
                          }
                        >
                          {t('common.cancel')}
                        </button>
                      )}
                    </div>
                  </form>

                  <div className="wm-contact-list">
                    {contacts.length === 0 ? (
                      <div className="wm-empty card">
                        <Users size={24} />
                        <span>{t('wm.noContacts')}</span>
                      </div>
                    ) : (
                      contacts.map((c) => (
                        <article className="wm-contact-card card" key={c.id}>
                          <div className="wm-avatar">{initials(c.name, c.email)}</div>
                          <div className="wm-contact-info">
                            <strong>{c.name}</strong>
                            <span className="mono">{c.email}</span>
                            {(c.company || c.phone) && (
                              <small>{[c.company, c.phone].filter(Boolean).join(' · ')}</small>
                            )}
                          </div>
                          <div className="wm-contact-actions">
                            <button
                              type="button"
                              className="btn btn-primary"
                              onClick={() => startCompose({ to: c.email })}
                            >
                              <Mail size={13} /> {t('wm.write')}
                            </button>
                            <button
                              type="button"
                              className="btn btn-icon"
                              onClick={() => setContactForm(c)}
                            >
                              <Pencil size={13} />
                            </button>
                            <button
                              type="button"
                              className="btn btn-icon btn-danger-ghost"
                              onClick={() => void deleteContact(c.id)}
                            >
                              <Trash2 size={13} />
                            </button>
                          </div>
                        </article>
                      ))
                    )}
                  </div>
                </div>
              </section>
            ) : view === 'settings' ? (
              <section className="wm-subview">
                <form className="wm-settings-stack" onSubmit={savePrefs}>
                  <div className="wm-subview-head">
                    <div>
                      <h3>{t('wm.settings')}</h3>
                      <p>{t('wm.settingsSub')}</p>
                    </div>
                    <button type="submit" className="btn btn-primary">
                      <Save size={14} /> {t('common.save')}
                    </button>
                  </div>

                  <div className="card form-stack">
                    <h4 className="wm-card-title">{t('wm.identitySignature')}</h4>
                    <label className="field">
                      {t('wm.displayName')}
                      <input
                        className="input"
                        placeholder="Yusuf Karakaya"
                        value={prefs.display_name}
                        onChange={(e) => setPrefs({ ...prefs, display_name: e.target.value })}
                      />
                    </label>
                    <label className="field">
                      {t('wm.signatureHtml')}
                      <textarea
                        className="input mono"
                        rows={4}
                        placeholder="<strong>Ad Soyad</strong><br>Firma · tel"
                        value={prefs.signature_html}
                        onChange={(e) => setPrefs({ ...prefs, signature_html: e.target.value })}
                      />
                    </label>
                  </div>

                  <div className="card form-stack">
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                      <h4 className="wm-card-title">{t('wm.autoResponder')}</h4>
                      <ToggleSwitch
                        checked={prefs.auto_reply_enabled}
                        onChange={(v) => setPrefs({ ...prefs, auto_reply_enabled: v })}
                      />
                    </div>
                    <div className="form-grid-2">
                      <label className="field">
                        {t('wm.startDate')}
                        <input
                          type="date"
                          className="input"
                          value={prefs.auto_reply_start}
                          onChange={(e) => setPrefs({ ...prefs, auto_reply_start: e.target.value })}
                        />
                      </label>
                      <label className="field">
                        {t('wm.endDate')}
                        <input
                          type="date"
                          className="input"
                          value={prefs.auto_reply_end}
                          onChange={(e) => setPrefs({ ...prefs, auto_reply_end: e.target.value })}
                        />
                      </label>
                    </div>
                    <label className="field">
                      {t('wm.subject')}
                      <input
                        className="input"
                        placeholder={t('wm.autoReplySubjectPlaceholder')}
                        value={prefs.auto_reply_subject}
                        onChange={(e) => setPrefs({ ...prefs, auto_reply_subject: e.target.value })}
                      />
                    </label>
                    <label className="field">
                      {t('wm.body')}
                      <textarea
                        className="input"
                        rows={3}
                        placeholder={t('wm.autoReplyBodyPlaceholder')}
                        value={prefs.auto_reply_body}
                        onChange={(e) => setPrefs({ ...prefs, auto_reply_body: e.target.value })}
                      />
                    </label>
                  </div>

                  <div className="card form-stack">
                    <h4 className="wm-card-title">
                      <Filter size={14} /> {t('wm.filtersTitle')}
                    </h4>
                    <div className="wm-rule-builder">
                      <input
                        className="input"
                        placeholder={t('wm.ruleName')}
                        value={newRule.name}
                        onChange={(e) => setNewRule({ ...newRule, name: e.target.value })}
                      />
                      <Select
                        size="sm"
                        value={newRule.field}
                        onChange={(v) => setNewRule({ ...newRule, field: v as MailFilterRule['field'] })}
                        options={[
                          { value: 'from', label: t('wm.ruleFrom') },
                          { value: 'subject', label: t('wm.subject') },
                          { value: 'body', label: t('wm.body') },
                        ]}
                      />
                      <input
                        className="input"
                        placeholder={t('wm.ruleContains')}
                        value={newRule.contains}
                        onChange={(e) => setNewRule({ ...newRule, contains: e.target.value })}
                      />
                      <Select
                        size="sm"
                        value={newRule.action}
                        onChange={(v) => setNewRule({ ...newRule, action: v as MailFilterRule['action'] })}
                        options={[
                          { value: 'move', label: t('wm.ruleMove') },
                          { value: 'star', label: t('wm.star') },
                          { value: 'mark_read', label: t('wm.read') },
                          { value: 'trash', label: t('common.delete') },
                        ]}
                      />
                      {newRule.action === 'move' && (
                        <Select
                          size="sm"
                          value={newRule.target}
                          onChange={(v) => setNewRule({ ...newRule, target: v })}
                          options={selectableFolders.map((f) => ({ value: f.slug, label: f.name }))}
                        />
                      )}
                      <button type="button" className="btn btn-primary" onClick={addFilterRule}>
                        <Plus size={14} /> {t('wm.addRule')}
                      </button>
                    </div>

                    {prefs.filters.length > 0 && (
                      <div className="wm-rules-list">
                        {prefs.filters.map((r) => (
                          <div className="wm-rule-item" key={r.id}>
                            <div>
                              <strong>{r.name}</strong>
                              <small>
                                {r.field} ∋ “{r.contains}” → {r.action}
                                {r.action === 'move' ? ` (${r.target})` : ''}
                              </small>
                            </div>
                            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                              <ToggleSwitch
                                checked={r.enabled}
                                onChange={(v) =>
                                  setPrefs((p) => ({
                                    ...p,
                                    filters: p.filters.map((x) => (x.id === r.id ? { ...x, enabled: v } : x)),
                                  }))
                                }
                              />
                              <button
                                type="button"
                                className="btn btn-icon btn-danger-ghost"
                                onClick={() =>
                                  setPrefs((p) => ({
                                    ...p,
                                    filters: p.filters.filter((x) => x.id !== r.id),
                                  }))
                                }
                              >
                                <Trash2 size={13} />
                              </button>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </form>
              </section>
            ) : (
              /* 3-Pane Mail View */
              <div className={'wm-panes' + (activeMsg || compose ? ' has-detail' : '')}>
                {/* Message List Pane */}
                <section className="wm-list-pane">
                  <form
                    className="wm-search-bar"
                    onSubmit={(e) => {
                      e.preventDefault();
                      setAppliedSearch(search);
                      setPage(1);
                      void loadMessages(folder, filter, search, 1);
                    }}
                  >
                    <div className="t-input-wrap has-prefix" style={{ flex: 1 }}>
                      <span className="t-input-prefix">
                        <Search size={14} />
                      </span>
                      <input
                        type="search"
                        className="input"
                        placeholder={t('wm.search')}
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                      />
                    </div>
                  </form>

                  <div className="wm-filter-bar">
                    {(['all', 'unread', 'starred', 'attachments'] as const).map((flt) => (
                      <button
                        type="button"
                        key={flt}
                        className={'wm-flt-pill' + (filter === flt ? ' active' : '')}
                        onClick={() => {
                          setFilter(flt);
                          setPage(1);
                          void loadMessages(folder, flt, appliedSearch, 1);
                        }}
                      >
                        {t('wm.filter_' + flt)}
                      </button>
                    ))}
                  </div>

                  {/* Bulk Action Bar */}
                  <div className="wm-bulk-bar">
                    <button
                      type="button"
                      className="wm-check-btn"
                      onClick={() => {
                        if (allSelected) setSelectedIds(new Set());
                        else setSelectedIds(new Set(messages.map((m) => m.id)));
                      }}
                    >
                      {allSelected ? <CheckSquare size={15} /> : <Square size={15} />}
                    </button>
                    {selectedIds.size > 0 ? (
                      <div className="wm-bulk-actions">
                        <span className="tabular" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                          {selectedIds.size}
                        </span>
                        <button
                          type="button"
                          className="btn btn-icon"
                          title={t('wm.read')}
                          onClick={() => void runBulk('mark_read', Array.from(selectedIds))}
                        >
                          <MailOpen size={13} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon"
                          title={t('wm.archive')}
                          onClick={() => void runBulk('archive', Array.from(selectedIds))}
                        >
                          <Archive size={13} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon"
                          title={t('wm.spam')}
                          onClick={() => void runBulk('spam', Array.from(selectedIds))}
                        >
                          <ShieldAlert size={13} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          title={t('common.delete')}
                          onClick={() => void runBulk('delete', Array.from(selectedIds))}
                        >
                          <Trash2 size={13} />
                        </button>
                      </div>
                    ) : (
                      <div className="wm-bulk-actions" style={{ marginLeft: 'auto' }}>
                        {folder === 'trash' && messages.length > 0 && (
                          <button
                            type="button"
                            className="btn btn-danger-ghost"
                            style={{ fontSize: 11.5, padding: '3px 8px' }}
                            onClick={() => void runBulk('empty_trash', [])}
                          >
                            <Trash2 size={12} /> {t('wm.emptyTrash')}
                          </button>
                        )}
                        <span className="tabular" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                          {total} {t('wm.messagesCount')}
                        </span>
                      </div>
                    )}
                  </div>

                  {/* Message Rows */}
                  <div className="wm-msg-list">
                    {messages.map((m) => {
                      const isSel = selectedIds.has(m.id);
                      const isAct = activeMsg?.id === m.id;
                      const peerLabel =
                        folder === 'sent' || folder === 'drafts'
                          ? (m.to || []).join(', ') || '—'
                          : m.from_name || m.from_addr || '—';
                      return (
                        <div
                          key={m.id}
                          className={
                            'wm-msg-item' +
                            (m.is_seen ? '' : ' unread') +
                            (isAct ? ' active' : '') +
                            (isSel ? ' selected' : '')
                          }
                        >
                          <div className="wm-msg-controls">
                            <button
                              type="button"
                              className="wm-check-btn"
                              onClick={(e) => {
                                e.stopPropagation();
                                setSelectedIds((prev) => {
                                  const next = new Set(prev);
                                  if (next.has(m.id)) next.delete(m.id);
                                  else next.add(m.id);
                                  return next;
                                });
                              }}
                            >
                              {isSel ? <CheckSquare size={14} /> : <Square size={14} />}
                            </button>
                            <button
                              type="button"
                              className={'wm-star-btn' + (m.is_starred ? ' starred' : '')}
                              onClick={(e) => {
                                e.stopPropagation();
                                void runBulk(m.is_starred ? 'unstar' : 'star', [m.id]);
                              }}
                            >
                              <Star size={14} fill={m.is_starred ? 'currentColor' : 'none'} />
                            </button>
                          </div>
                          <button type="button" className="wm-msg-click" onClick={() => void openMessage(m)}>
                            <div className="wm-msg-top">
                              <span className="wm-msg-peer">{peerLabel}</span>
                              <time className="tabular">{formatDate(m.received_at)}</time>
                            </div>
                            <div className="wm-msg-subj">
                              {m.is_draft && <span className="wm-draft-tag">{t('wm.draftTag')}</span>}
                              {m.has_attachments && <Paperclip size={12} />}
                              <span>{m.subject || t('wm.noSubject')}</span>
                            </div>
                            <div className="wm-msg-snippet">{m.snippet}</div>
                          </button>
                        </div>
                      );
                    })}
                    {!busy && messages.length === 0 && (
                      <div className="wm-empty">
                        <Inbox size={26} />
                        <span>{t('wm.empty')}</span>
                      </div>
                    )}
                  </div>

                  {total > 30 && (
                    <div className="wm-pager">
                      <button
                        type="button"
                        className="btn btn-icon"
                        disabled={page <= 1}
                        onClick={() => {
                          const np = page - 1;
                          setPage(np);
                          void loadMessages(folder, filter, appliedSearch, np);
                        }}
                      >
                        <ChevronLeft size={14} />
                      </button>
                      <span className="tabular">
                        {page} / {Math.ceil(total / 30)}
                      </span>
                      <button
                        type="button"
                        className="btn btn-icon"
                        disabled={page * 30 >= total}
                        onClick={() => {
                          const np = page + 1;
                          setPage(np);
                          void loadMessages(folder, filter, appliedSearch, np);
                        }}
                      >
                        <ChevronRight size={14} />
                      </button>
                    </div>
                  )}
                </section>

                {/* Right Pane: Composer OR Reader */}
                <section className="wm-detail-pane">
                  {compose ? (
                    <div className="wm-composer">
                      <div className="wm-detail-toolbar">
                        <button
                          type="button"
                          className="btn wm-mobile-back"
                          onClick={() => setCompose(null)}
                        >
                          <ChevronLeft size={14} /> {t('wm.back')}
                        </button>
                        <strong>{t('wm.compose')}</strong>
                        <div style={{ marginLeft: 'auto', display: 'flex', gap: 6 }}>
                          <button
                            type="button"
                            className="btn"
                            disabled={sending}
                            onClick={() => void submitMail(true)}
                          >
                            <Save size={13} /> {t('wm.saveDraft')}
                          </button>
                          <button
                            type="button"
                            className="btn"
                            disabled={sending}
                            onClick={() => {
                              if (compose.to || compose.subject || compose.html_body) setConfirmDiscard('compose');
                              else setCompose(null);
                            }}
                          >
                            {t('common.cancel')}
                          </button>
                          <button
                            type="button"
                            className="btn btn-primary"
                            disabled={sending}
                            onClick={() => void submitMail(false)}
                          >
                            {sending ? <Loader2 size={14} className="t-spin" /> : <Send size={14} />}
                            {t('wm.send')}
                          </button>
                        </div>
                      </div>

                      <div className="wm-compose-fields">
                        <div className="wm-field-row">
                          <label>{t('wm.recipient')}</label>
                          <input
                            className="input mono"
                            placeholder="alici@domain.com, diger@domain.com"
                            value={compose.to}
                            onChange={(e) => setCompose({ ...compose, to: e.target.value })}
                          />
                          {contacts.length > 0 && (
                            <Select
                              size="sm"
                              width={150}
                              value=""
                              placeholder={t('wm.contacts')}
                              onChange={(email) => {
                                if (!email) return;
                                const next = compose.to.trim() ? `${compose.to.trim()}, ${email}` : email;
                                setCompose({ ...compose, to: next });
                              }}
                              options={contacts.map((c) => ({ value: c.email, label: `${c.name} <${c.email}>` }))}
                            />
                          )}
                          <button
                            type="button"
                            className="btn"
                            onClick={() => setCompose({ ...compose, showCC: !compose.showCC })}
                          >
                            CC/BCC
                          </button>
                        </div>

                        {compose.showCC && (
                          <>
                            <div className="wm-field-row">
                              <label>CC</label>
                              <input
                                className="input mono"
                                placeholder="cc@domain.com"
                                value={compose.cc}
                                onChange={(e) => setCompose({ ...compose, cc: e.target.value })}
                              />
                            </div>
                            <div className="wm-field-row">
                              <label>BCC</label>
                              <input
                                className="input mono"
                                placeholder="bcc@domain.com"
                                value={compose.bcc}
                                onChange={(e) => setCompose({ ...compose, bcc: e.target.value })}
                              />
                            </div>
                          </>
                        )}

                        <div className="wm-field-row">
                          <label>{t('wm.subject')}</label>
                          <input
                            className="input"
                            placeholder={t('wm.subjectPlaceholder')}
                            value={compose.subject}
                            onChange={(e) => setCompose({ ...compose, subject: e.target.value })}
                          />
                        </div>
                      </div>

                      {/* Rich Text Formatting Toolbar */}
                      <div className="wm-rich-bar">
                        <button type="button" className="btn btn-icon" title="Bold" onClick={() => execFmt('bold')}>
                          <Bold size={14} />
                        </button>
                        <button type="button" className="btn btn-icon" title="Italic" onClick={() => execFmt('italic')}>
                          <Italic size={14} />
                        </button>
                        <button type="button" className="btn btn-icon" title="Underline" onClick={() => execFmt('underline')}>
                          <Underline size={14} />
                        </button>
                        <span className="wm-rich-sep" />
                        <button type="button" className="btn btn-icon" title="Bullet List" onClick={() => execFmt('insertUnorderedList')}>
                          <List size={14} />
                        </button>
                        <button type="button" className="btn btn-icon" title="Numbered List" onClick={() => execFmt('insertOrderedList')}>
                          <ListOrdered size={14} />
                        </button>
                        <button type="button" className="btn btn-icon" title="Quote" onClick={() => execFmt('formatBlock', 'blockquote')}>
                          <Quote size={14} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon"
                          title="Link"
                          onClick={() => {
                            const u = window.prompt('URL:', 'https://');
                            if (u && /^https?:\/\//i.test(u)) execFmt('createLink', u);
                          }}
                        >
                          <LinkIcon size={14} />
                        </button>
                        <span className="wm-rich-sep" />
                        <input
                          ref={fileInputRef}
                          type="file"
                          multiple
                          hidden
                          onChange={(e) => {
                            const picked = Array.from(e.target.files || []);
                            if (picked.length > 0) {
                              setCompose((c) => (c ? { ...c, files: [...c.files, ...picked] } : c));
                            }
                            e.target.value = '';
                          }}
                        />
                        <button
                          type="button"
                          className="btn"
                          onClick={() => fileInputRef.current?.click()}
                        >
                          <Paperclip size={13} /> {t('wm.attachFile')}
                        </button>
                      </div>

                      <div
                        ref={editorRef}
                        className="wm-editor"
                        contentEditable
                        suppressContentEditableWarning
                        onInput={() => {
                          if (editorRef.current) {
                            setCompose((c) => (c ? { ...c, html_body: editorRef.current?.innerHTML || '' } : c));
                          }
                        }}
                      />

                      {compose.files.length > 0 && (
                        <div className="wm-compose-files">
                          {compose.files.map((f, idx) => (
                            <span className="wm-att-chip" key={`${f.name}-${idx}`}>
                              <Paperclip size={12} />
                              <span>{f.name}</span>
                              <small className="tabular">{formatBytes(f.size)}</small>
                              <button
                                type="button"
                                onClick={() =>
                                  setCompose((c) =>
                                    c ? { ...c, files: c.files.filter((_, i) => i !== idx) } : c,
                                  )
                                }
                              >
                                <X size={12} />
                              </button>
                            </span>
                          ))}
                        </div>
                      )}
                    </div>
                  ) : activeMsg ? (
                    <article className="wm-reader-pane">
                      <div className="wm-detail-toolbar">
                        <button
                          type="button"
                          className="btn wm-mobile-back"
                          onClick={() => setActiveMsg(null)}
                        >
                          <ChevronLeft size={14} /> {t('wm.back')}
                        </button>
                        <button
                          type="button"
                          className="btn btn-primary"
                          onClick={() => replyToMsg(activeMsg, 'reply')}
                        >
                          <Reply size={14} /> {t('wm.reply')}
                        </button>
                        <button
                          type="button"
                          className="btn"
                          onClick={() => replyToMsg(activeMsg, 'replyAll')}
                        >
                          <ReplyAll size={14} /> {t('wm.replyAll')}
                        </button>
                        <button
                          type="button"
                          className="btn"
                          onClick={() => replyToMsg(activeMsg, 'forward')}
                        >
                          <Forward size={14} /> {t('wm.forward')}
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon"
                          title={t('wm.star')}
                          onClick={() => void runBulk(activeMsg.is_starred ? 'unstar' : 'star', [activeMsg.id])}
                        >
                          <Star size={14} fill={activeMsg.is_starred ? 'currentColor' : 'none'} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon"
                          title={t(activeMsg.is_seen ? 'wm.unread' : 'wm.read')}
                          onClick={() => void runBulk(activeMsg.is_seen ? 'mark_unread' : 'mark_read', [activeMsg.id])}
                        >
                          {activeMsg.is_seen ? <Mail size={14} /> : <MailOpen size={14} />}
                        </button>
                        <div style={{ minWidth: 135 }}>
                          <Select
                            size="sm"
                            value=""
                            placeholder={t('wm.moveTo')}
                            onChange={(target) => {
                              if (target) void runBulk('move', [activeMsg.id], target);
                            }}
                            options={selectableFolders
                              .filter((f) => f.slug !== activeMsg.folder)
                              .map((f) => ({ value: f.slug, label: f.name }))}
                          />
                        </div>
                        <button
                          type="button"
                          className="btn btn-icon"
                          title={t('wm.archive')}
                          onClick={() => void runBulk('archive', [activeMsg.id])}
                        >
                          <Archive size={14} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          title={t('common.delete')}
                          onClick={() => void runBulk('delete', [activeMsg.id])}
                        >
                          <Trash2 size={14} />
                        </button>
                        <div style={{ marginLeft: 'auto', display: 'flex', gap: 5 }}>
                          {activeMsg.html_body && (
                            <button
                              type="button"
                              className="btn"
                              onClick={() => setReadMode((m) => (m === 'html' ? 'text' : 'html'))}
                            >
                              {readMode === 'html' ? 'Text' : 'HTML'}
                            </button>
                          )}
                          {activeMsg.raw_headers && (
                            <button
                              type="button"
                              className={'btn btn-icon' + (showHeaders ? ' active' : '')}
                              title={t('wm.rawHeaders')}
                              onClick={() => setShowHeaders((v) => !v)}
                            >
                              <Code size={14} />
                            </button>
                          )}
                        </div>
                      </div>

                      <div className="wm-reader-header">
                        <h3>{activeMsg.subject || t('wm.noSubject')}</h3>
                        <div className="wm-sender-row">
                          <div className="wm-avatar">{initials(activeMsg.from_name, activeMsg.from_addr)}</div>
                          <div className="wm-sender-meta">
                            <div>
                              <strong>{activeMsg.from_name || activeMsg.from_addr}</strong>{' '}
                              <span className="mono">&lt;{activeMsg.from_addr}&gt;</span>
                            </div>
                            <div className="wm-rcpts">
                              <span>{t('wm.recipient')}: {(activeMsg.to || []).join(', ')}</span>
                              {activeMsg.cc && activeMsg.cc.length > 0 && (
                                <span> · CC: {activeMsg.cc.join(', ')}</span>
                              )}
                            </div>
                          </div>
                          <div className="wm-msg-date tabular">
                            {formatDate(activeMsg.received_at)}
                            <small>{formatBytes(activeMsg.size_bytes)}</small>
                          </div>
                        </div>

                        {showHeaders && activeMsg.raw_headers && (
                          <pre className="wm-headers-box mono">{activeMsg.raw_headers}</pre>
                        )}

                        {activeMsg.attachments && activeMsg.attachments.length > 0 && (
                          <div className="wm-attachments-bar">
                            {activeMsg.attachments.map((att) => (
                              <a
                                key={att.id}
                                className="wm-att-chip"
                                href={`${apiBase}/attachments/${att.id}`}
                                download={att.filename}
                              >
                                <Paperclip size={12} />
                                <span>{att.filename}</span>
                                <small className="tabular">{formatBytes(att.size_bytes)}</small>
                                <Download size={12} />
                              </a>
                            ))}
                          </div>
                        )}
                      </div>

                      <div className="wm-reader-content">
                        {readMode === 'html' && activeMsg.html_body ? (
                          <iframe
                            title={activeMsg.subject}
                            className="wm-html-frame"
                            sandbox="allow-popups allow-popups-to-escape-sandbox"
                            srcDoc={htmlIframeDoc(activeMsg.html_body)}
                          />
                        ) : (
                          <pre className="wm-plain-body">
                            {activeMsg.text_body || activeMsg.snippet || t('wm.noText')}
                          </pre>
                        )}
                      </div>
                    </article>
                  ) : (
                    <div className="wm-empty wm-empty-detail">
                      <Inbox size={34} />
                      <strong>{t('wm.select')}</strong>
                      <small>{t('wm.selectHint')}</small>
                      <button type="button" className="btn btn-primary" onClick={() => startCompose()}>
                        <Pencil size={14} /> {t('wm.compose')}
                      </button>
                    </div>
                  )}
                </section>
              </div>
            )}
          </div>
        )}
      </div>

      <ConfirmModal
        open={Boolean(confirmDiscard)}
        title={t('wm.compose')}
        message={t('wm.discard')}
        confirmLabel={t('wm.dismiss')}
        onCancel={() => setConfirmDiscard(null)}
        onConfirm={() => {
          const target = confirmDiscard;
          setConfirmDiscard(null);
          setCompose(null);
          if (target === 'close') onClose?.();
        }}
      />
    </div>
  );
}
