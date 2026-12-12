import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type InputHTMLAttributes,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { AlertTriangle, Check, ChevronDown, Eye, EyeOff, Search, X } from 'lucide-react';

export interface ModalProps {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  subtitle?: ReactNode;
  icon?: ReactNode;
  size?: 'sm' | 'md' | 'lg' | 'xl';
  footer?: ReactNode;
  children: ReactNode;
}

export function Modal({
  open,
  onClose,
  title,
  subtitle,
  icon,
  size = 'md',
  footer,
  children,
}: ModalProps) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  if (!open) return null;

  return createPortal(
    <div
      className="t-modal-backdrop"
      role="presentation"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className={`t-modal t-modal-${size}`}
        role="dialog"
        aria-modal="true"
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="t-modal-head">
          <div className="t-modal-head-left">
            {icon && <div className="t-modal-icon">{icon}</div>}
            <div style={{ minWidth: 0 }}>
              <h3 className="t-modal-title">{title}</h3>
              {subtitle && <p className="t-modal-sub">{subtitle}</p>}
            </div>
          </div>
          <button
            type="button"
            className="btn btn-icon t-modal-close"
            onClick={onClose}
            aria-label="Close"
          >
            <X size={15} />
          </button>
        </div>
        <div className="t-modal-body">{children}</div>
        {footer && <div className="t-modal-foot">{footer}</div>}
      </div>
    </div>,
    document.body,
  );
}

export interface InfoTipProps {
  text: string;
  title?: string;
}

export function InfoTip({ text, title }: InfoTipProps) {
  const btnRef = useRef<HTMLButtonElement | null>(null);
  const [pos, setPos] = useState<{ top: number; left: number; below: boolean } | null>(null);

  const show = () => {
    const el = btnRef.current;
    if (!el) return;
    const r = el.getBoundingClientRect();
    const tipWidth = 264;
    const center = r.left + r.width / 2;
    const clampedLeft = Math.max(12 + tipWidth / 2, Math.min(window.innerWidth - 12 - tipWidth / 2, center));
    const below = r.top < 110;
    setPos({
      top: below ? r.bottom + 8 : r.top - 8,
      left: clampedLeft,
      below,
    });
  };

  const hide = () => setPos(null);

  useEffect(() => {
    if (!pos) return;
    const onScroll = () => setPos(null);
    window.addEventListener('scroll', onScroll, true);
    window.addEventListener('resize', onScroll);
    return () => {
      window.removeEventListener('scroll', onScroll, true);
      window.removeEventListener('resize', onScroll);
    };
  }, [pos]);

  return (
    <>
      <button
        ref={btnRef}
        type="button"
        className="t-tip-trigger"
        aria-label={text}
        onMouseEnter={show}
        onMouseLeave={hide}
        onFocus={show}
        onBlur={hide}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          if (pos) hide();
          else show();
        }}
      >
        ?
      </button>
      {pos &&
        createPortal(
          <div
            className={`t-tip-popover ${pos.below ? 'below' : 'above'}`}
            style={{ top: pos.top, left: pos.left }}
            role="tooltip"
          >
            {title && <div className="t-tip-title">{title}</div>}
            <div className="t-tip-text">{text}</div>
          </div>,
          document.body,
        )}
    </>
  );
}

export function FieldLabel({ label, tip }: { label: ReactNode; tip?: string }) {
  return (
    <span className="field-label-row">
      <span>{label}</span>
      {tip && <InfoTip text={tip} />}
    </span>
  );
}

export function ToggleSwitch({
  checked,
  onChange,
  disabled,
  ariaLabel,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  ariaLabel?: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={disabled}
      className={`t-switch ${checked ? 'on' : ''}`}
      onClick={() => onChange(!checked)}
    >
      <span className="t-switch-thumb" />
    </button>
  );
}

export interface SelectOption {
  value: string;
  label: string;
  description?: string;
  badge?: string;
  disabled?: boolean;
  keywords?: string;
}

export interface SelectProps {
  value: string;
  onChange: (value: string) => void;
  options: SelectOption[];
  placeholder?: string;
  searchPlaceholder?: string;
  searchable?: boolean;
  disabled?: boolean;
  mono?: boolean;
  size?: 'md' | 'sm';
  width?: number | string;
  className?: string;
}

export function Select({
  value,
  onChange,
  options,
  placeholder,
  searchPlaceholder,
  searchable = true,
  disabled = false,
  mono = false,
  size = 'md',
  width,
  className = '',
}: SelectProps) {
  const { t } = useTranslation();
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const searchRef = useRef<HTMLInputElement | null>(null);

  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [activeIdx, setActiveIdx] = useState(0);
  const [coords, setCoords] = useState<{ top: number; left: number; width: number; openAbove: boolean }>({
    top: 0,
    left: 0,
    width: 240,
    openAbove: false,
  });

  const selectedOpt = useMemo(
    () => options.find((o) => o.value === value) || null,
    [options, value],
  );

  const filtered = useMemo(() => {
    const q = query.trim().toLocaleLowerCase('tr');
    if (!q) return options;
    return options.filter((o) => {
      const hay = `${o.label} ${o.description || ''} ${o.badge || ''} ${o.value} ${o.keywords || ''}`.toLocaleLowerCase('tr');
      return hay.includes(q);
    });
  }, [options, query]);

  const reposition = useCallback(() => {
    const el = triggerRef.current;
    if (!el) return;
    const r = el.getBoundingClientRect();
    const menuW = Math.max(r.width, 220);
    const clampedLeft = Math.max(8, Math.min(window.innerWidth - 8 - menuW, r.left));
    const spaceBelow = window.innerHeight - r.bottom;
    const openAbove = spaceBelow < 260 && r.top > spaceBelow;
    setCoords({
      top: openAbove ? r.top - 6 : r.bottom + 6,
      left: clampedLeft,
      width: menuW,
      openAbove,
    });
  }, []);

  const closeMenu = useCallback(() => {
    setOpen(false);
    setQuery('');
  }, []);

  const openMenu = () => {
    if (disabled) return;
    reposition();
    const curIndex = options.findIndex((o) => o.value === value);
    setActiveIdx(curIndex >= 0 ? curIndex : 0);
    setOpen(true);
  };

  useEffect(() => {
    if (!open) return;
    const timer = window.setTimeout(() => {
      if (searchable) searchRef.current?.focus();
    }, 10);

    const onDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (triggerRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      closeMenu();
    };
    const onResizeOrScroll = (e: Event) => {
      if (menuRef.current?.contains(e.target as Node)) return;
      reposition();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        closeMenu();
        triggerRef.current?.focus();
      }
    };

    document.addEventListener('mousedown', onDown, true);
    window.addEventListener('resize', onResizeOrScroll);
    window.addEventListener('scroll', onResizeOrScroll, true);
    window.addEventListener('keydown', onKey, true);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener('mousedown', onDown, true);
      window.removeEventListener('resize', onResizeOrScroll);
      window.removeEventListener('scroll', onResizeOrScroll, true);
      window.removeEventListener('keydown', onKey, true);
    };
  }, [open, searchable, closeMenu, reposition]);

  useEffect(() => {
    setActiveIdx(0);
  }, [query]);

  const commitOption = (opt: SelectOption) => {
    if (opt.disabled) return;
    onChange(opt.value);
    closeMenu();
    triggerRef.current?.focus();
  };

  const handleMenuKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIdx((i) => Math.min(filtered.length - 1, i + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIdx((i) => Math.max(0, i - 1));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (filtered[activeIdx]) commitOption(filtered[activeIdx]);
    }
  };

  return (
    <div style={{ width: width ?? '100%', minWidth: 0 }}>
      <button
        ref={triggerRef}
        type="button"
        role="combobox"
        aria-expanded={open}
        aria-haspopup="listbox"
        disabled={disabled}
        className={`t-select-trigger ${size === 'sm' ? 'sm' : ''} ${open ? 'open' : ''} ${mono ? 'mono' : ''} ${className}`}
        onClick={() => (open ? closeMenu() : openMenu())}
      >
        <span className="t-select-val">
          {selectedOpt ? (
            <>
              <span className="t-select-label">{selectedOpt.label}</span>
              {selectedOpt.badge && <span className="t-select-pill">{selectedOpt.badge}</span>}
            </>
          ) : (
            <span className="t-select-label t-select-placeholder">
              {placeholder || t('common.selectPlaceholder')}
            </span>
          )}
        </span>
        <ChevronDown size={15} className="t-select-chevron" />
      </button>

      {open &&
        createPortal(
          <div
            ref={menuRef}
            className="t-select-menu"
            role="listbox"
            style={{
              top: coords.top,
              left: coords.left,
              width: coords.width,
              transform: coords.openAbove ? 'translateY(-100%)' : undefined,
            }}
            onKeyDown={handleMenuKeyDown}
          >
            {searchable && (
              <div className="t-select-search-wrap">
                <Search size={13} style={{ color: 'var(--text-muted)', flexShrink: 0 }} />
                <input
                  ref={searchRef}
                  type="text"
                  className="t-select-search"
                  placeholder={searchPlaceholder || t('common.searchOptions')}
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                />
                {query && (
                  <button
                    type="button"
                    className="t-select-clear"
                    onClick={() => {
                      setQuery('');
                      searchRef.current?.focus();
                    }}
                    aria-label="Clear search"
                  >
                    <X size={12} />
                  </button>
                )}
              </div>
            )}

            <div className="t-select-list">
              {filtered.length === 0 ? (
                <div className="t-select-empty">{t('common.noOptions')}</div>
              ) : (
                filtered.map((opt, idx) => {
                  const isSel = opt.value === value;
                  const isAct = idx === activeIdx;
                  return (
                    <button
                      key={opt.value}
                      type="button"
                      role="option"
                      aria-selected={isSel}
                      disabled={opt.disabled}
                      className={`t-select-opt ${isSel ? 'selected' : ''} ${isAct ? 'active' : ''} ${mono ? 'mono' : ''}`}
                      onMouseEnter={() => setActiveIdx(idx)}
                      onClick={() => commitOption(opt)}
                    >
                      <span className="t-select-opt-main">
                        <span className="t-select-opt-label">{opt.label}</span>
                        {opt.description && <span className="t-select-opt-desc">{opt.description}</span>}
                      </span>
                      <span className="t-select-opt-right">
                        {opt.badge && <span className="t-select-pill">{opt.badge}</span>}
                        {isSel && <Check size={14} style={{ color: 'var(--accent-primary)' }} />}
                      </span>
                    </button>
                  );
                })
              )}
            </div>
          </div>,
          document.body,
        )}
    </div>
  );
}

export function PasswordInput({
  className = '',
  style,
  ...rest
}: Omit<InputHTMLAttributes<HTMLInputElement>, 'type'>) {
  const [visible, setVisible] = useState(false);
  return (
    <div className="t-input-wrap has-suffix" style={style}>
      <input
        {...rest}
        type={visible ? 'text' : 'password'}
        className={`input ${className}`}
      />
      <button
        type="button"
        className="t-input-suffix"
        tabIndex={-1}
        aria-label={visible ? 'Hide password' : 'Show password'}
        onClick={() => setVisible((v) => !v)}
      >
        {visible ? <EyeOff size={14} /> : <Eye size={14} />}
      </button>
    </div>
  );
}

export function ConfirmModal({
  open,
  title,
  message,
  confirmLabel,
  busy = false,
  onCancel,
  onConfirm,
}: {
  open: boolean;
  title?: string;
  message: string;
  confirmLabel?: string;
  busy?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Modal
      open={open}
      onClose={onCancel}
      title={title || t('common.confirmDeleteTitle')}
      icon={<AlertTriangle size={16} color="var(--status-danger)" />}
      size="sm"
      footer={
        <>
          <button type="button" className="btn" onClick={onCancel} disabled={busy}>
            {t('common.cancel')}
          </button>
          <button type="button" className="btn btn-danger" onClick={onConfirm} disabled={busy}>
            {confirmLabel || t('common.delete')}
          </button>
        </>
      }
    >
      <p style={{ margin: 0, fontSize: 13, color: 'var(--text-secondary)', lineHeight: 1.55 }}>{message}</p>
    </Modal>
  );
}
