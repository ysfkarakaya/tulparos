import { useRef, useState, useLayoutEffect, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { MoreHorizontal } from 'lucide-react';
import { useTranslation } from 'react-i18next';

export function RowActions({ name, children }: { name: string; children: ReactNode }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const label = t('services.actions') + ' · ' + name;

  useLayoutEffect(() => {
    if (!open || !trigger.current || !panel.current) return;
    const anchor = trigger.current;
    const box = panel.current;
    const rect = anchor.getBoundingClientRect();
    const below = innerHeight - rect.bottom;
    const above = below < box.offsetHeight + 16 && rect.top > below;
    box.style.maxHeight = Math.max(0, (above ? rect.top : below) - 16) + 'px';
    box.style.top = (above ? rect.top - box.offsetHeight - 6 : rect.bottom + 6) + 'px';
    box.style.left =
      Math.max(8, Math.min(innerWidth - box.offsetWidth - 8, rect.right - box.offsetWidth)) + 'px';
    box.querySelector<HTMLElement>('button:enabled,a')?.focus({ preventScroll: true });
    function dismiss(e: Event) {
      if (e.target instanceof Node && (box.contains(e.target) || anchor.contains(e.target))) return;
      setOpen(false);
    }
    document.addEventListener('pointerdown', dismiss);
    document.addEventListener('focusin', dismiss);
    window.addEventListener('resize', dismiss);
    window.addEventListener('scroll', dismiss, true);
    return () => {
      document.removeEventListener('pointerdown', dismiss);
      document.removeEventListener('focusin', dismiss);
      window.removeEventListener('resize', dismiss);
      window.removeEventListener('scroll', dismiss, true);
    };
  }, [open]);

  return (
    <>
      <button
        type="button"
        ref={trigger}
        className="btn btn-icon"
        title={label}
        aria-label={label}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <MoreHorizontal size={17} />
      </button>
      {open &&
        createPortal(
          <div
            className="row-actions"
            role="group"
            aria-label={label}
            ref={panel}
            onClick={() => {
              setOpen(false);
              trigger.current?.focus({ preventScroll: true });
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.stopPropagation();
                setOpen(false);
                trigger.current?.focus({ preventScroll: true });
              }
              if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
                e.preventDefault();
                const items = Array.from(e.currentTarget.querySelectorAll<HTMLElement>('button:enabled,a'));
                const next =
                  items.indexOf(document.activeElement as HTMLElement) + (e.key === 'ArrowDown' ? 1 : -1);
                items[(next + items.length) % items.length]?.focus();
              }
            }}
          >
            {children}
          </div>,
          document.body,
        )}
    </>
  );
}
