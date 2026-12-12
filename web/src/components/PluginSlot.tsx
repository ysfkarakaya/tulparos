import { Component, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Puzzle } from 'lucide-react';
import type { ActiveSlotItem } from '../types';

interface BoundaryState {
  hasError: boolean;
}

// React Error Boundary isolates buggy plugins so they can never crash TulparOS Core UI (plan.md §11.5 #7).
class PluginErrorBoundary extends Component<{ pluginId: string; children: ReactNode }, BoundaryState> {
  state: BoundaryState = { hasError: false };

  static getDerivedStateFromError(): BoundaryState {
    return { hasError: true };
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="card" style={{ borderColor: 'var(--status-danger)' }}>
          <div className="mono" style={{ fontSize: 12, color: 'var(--status-danger)' }}>
            Plugin UI Error isolated: {this.props.pluginId}
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}

export function PluginSlotList({ slots, slotName }: { slots: ActiveSlotItem[]; slotName: string }) {
  const { t } = useTranslation();
  const matched = slots.filter((s) => s.slot === slotName);
  if (matched.length === 0) return null;

  return (
    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: 12 }}>
      {matched.map((item) => {
        const title = t(`plugins.slots.${item.id}.title`, { defaultValue: item.title });
        const desc = item.description
          ? t(`plugins.slots.${item.id}.description`, { defaultValue: item.description })
          : '';
        const badge = item.badge
          ? t(`plugins.slots.${item.id}.badge`, { defaultValue: item.badge })
          : '';
        return (
          <PluginErrorBoundary key={`${item.plugin_id}:${item.id}`} pluginId={item.plugin_id}>
            <div className="card" style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: 7, fontWeight: 600 }}>
                  <Puzzle size={14} color="var(--accent-primary)" />
                  {title}
                </span>
                {badge && <span className="badge badge-accent mono">{badge}</span>}
              </div>
              {desc && (
                <div style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>{desc}</div>
              )}
              <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)', marginTop: 4 }}>
                plugin: {item.plugin_id}
              </div>
            </div>
          </PluginErrorBoundary>
        );
      })}
    </div>
  );
}
