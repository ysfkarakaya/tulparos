import { useEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';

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
