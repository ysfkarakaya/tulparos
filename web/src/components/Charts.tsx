import { useId, useMemo, useState } from 'react';

interface SparklineProps {
  values: number[];
  color: string;
  max?: number;
  height?: number;
}

function buildSmoothPath(points: Array<{ x: number; y: number }>): string {
  if (points.length === 0) return '';
  if (points.length === 1) return `M ${points[0].x} ${points[0].y}`;
  let d = `M ${points[0].x.toFixed(2)} ${points[0].y.toFixed(2)}`;
  for (let i = 0; i < points.length - 1; i++) {
    const p0 = points[i === 0 ? i : i - 1];
    const p1 = points[i];
    const p2 = points[i + 1];
    const p3 = points[i + 2 < points.length ? i + 2 : i + 1];
    const cp1x = p1.x + (p2.x - p0.x) / 6;
    const cp1y = p1.y + (p2.y - p0.y) / 6;
    const cp2x = p2.x - (p3.x - p1.x) / 6;
    const cp2y = p2.y - (p3.y - p1.y) / 6;
    d += ` C ${cp1x.toFixed(2)} ${cp1y.toFixed(2)}, ${cp2x.toFixed(2)} ${cp2y.toFixed(2)}, ${p2.x.toFixed(2)} ${p2.y.toFixed(2)}`;
  }
  return d;
}

export function Sparkline({ values, color, max, height = 38 }: SparklineProps) {
  const gradId = useId();
  const width = 200;
  const padY = 4;

  const { linePath, areaPath, lastPt } = useMemo(() => {
    const safe = values.length > 1 ? values : [0, 0];
    const top = max ?? Math.max(10, ...safe) * 1.15;
    const pts = safe.map((v, idx) => {
      const x = (idx / (safe.length - 1)) * width;
      const ratio = Math.min(1, Math.max(0, v / (top || 1)));
      const y = height - padY - ratio * (height - padY * 2);
      return { x, y };
    });
    const lp = buildSmoothPath(pts);
    const ap = `${lp} L ${width} ${height} L 0 ${height} Z`;
    return { linePath: lp, areaPath: ap, lastPt: pts[pts.length - 1] };
  }, [values, max, height]);

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      className="sparkline-svg"
      style={{ height }}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity="0.28" />
          <stop offset="100%" stopColor={color} stopOpacity="0.01" />
        </linearGradient>
      </defs>
      <path d={areaPath} fill={`url(#${gradId})`} />
      <path d={linePath} fill="none" stroke={color} strokeWidth="1.8" vectorEffect="non-scaling-stroke" />
      {lastPt && <circle cx={lastPt.x} cy={lastPt.y} r="2.6" fill={color} />}
    </svg>
  );
}

export interface ChartSeries {
  id: string;
  label: string;
  color: string;
  unit: string;
  values: number[];
}

interface LiveTelemetryChartProps {
  timestamps: string[];
  series: ChartSeries[];
  yMax?: number;
  yUnit: string;
}

export function LiveTelemetryChart({ timestamps, series, yMax, yUnit }: LiveTelemetryChartProps) {
  const baseId = useId();
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const width = 680;
  const height = 220;
  const padL = 42;
  const padR = 14;
  const padT = 14;
  const padB = 26;
  const plotW = width - padL - padR;
  const plotH = height - padT - padB;

  const computedMax = useMemo(() => {
    if (yMax) return yMax;
    let peak = 10;
    for (const s of series) {
      for (const v of s.values) {
        if (v > peak) peak = v;
      }
    }
    return Math.ceil((peak * 1.2) / 10) * 10;
  }, [series, yMax]);

  const count = Math.max(2, timestamps.length);

  const plotted = useMemo(() => {
    return series.map((s) => {
      const vals = s.values.length >= 2 ? s.values : [0, 0];
      const pts = vals.map((v, idx) => {
        const x = padL + (idx / (vals.length - 1)) * plotW;
        const ratio = Math.min(1, Math.max(0, v / (computedMax || 1)));
        const y = padT + plotH - ratio * plotH;
        return { x, y, v };
      });
      const line = buildSmoothPath(pts);
      const area = `${line} L ${(padL + plotW).toFixed(2)} ${(padT + plotH).toFixed(2)} L ${padL} ${(padT + plotH).toFixed(2)} Z`;
      return { ...s, pts, line, area };
    });
  }, [series, computedMax, plotW, plotH]);

  const gridTicks = [0, 0.25, 0.5, 0.75, 1];
  const xLabelIndices = [0, Math.floor((count - 1) / 2), count - 1];

  const handleMouseMove = (e: React.MouseEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / rect.width) * width;
    const clamped = Math.max(padL, Math.min(padL + plotW, relX));
    const idx = Math.round(((clamped - padL) / plotW) * (count - 1));
    setHoverIdx(Math.max(0, Math.min(count - 1, idx)));
  };

  const activeX = hoverIdx !== null ? padL + (hoverIdx / (count - 1)) * plotW : null;

  return (
    <div className="chart-container">
      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="telemetry-svg"
        onMouseMove={handleMouseMove}
        onMouseLeave={() => setHoverIdx(null)}
      >
        <defs>
          {plotted.map((s) => (
            <linearGradient key={s.id} id={`${baseId}-${s.id}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={s.color} stopOpacity="0.26" />
              <stop offset="100%" stopColor={s.color} stopOpacity="0.01" />
            </linearGradient>
          ))}
        </defs>

        {gridTicks.map((ratio) => {
          const y = padT + plotH - ratio * plotH;
          const val = Math.round(computedMax * ratio);
          return (
            <g key={ratio}>
              <line
                x1={padL}
                y1={y}
                x2={padL + plotW}
                y2={y}
                stroke="var(--border-subtle)"
                strokeDasharray={ratio === 0 ? undefined : '3 4'}
                strokeWidth="1"
              />
              <text
                x={padL - 8}
                y={y + 3.5}
                textAnchor="end"
                fill="var(--text-muted)"
                fontSize="10"
                className="mono tabular"
              >
                {val}
                {yUnit}
              </text>
            </g>
          );
        })}

        {plotted.map((s) => (
          <g key={s.id}>
            <path d={s.area} fill={`url(#${baseId}-${s.id})`} />
            <path d={s.line} fill="none" stroke={s.color} strokeWidth="2" strokeLinejoin="round" />
          </g>
        ))}

        {activeX !== null && hoverIdx !== null && (
          <g>
            <line
              x1={activeX}
              y1={padT}
              x2={activeX}
              y2={padT + plotH}
              stroke="var(--border-strong)"
              strokeDasharray="2 3"
              strokeWidth="1"
            />
            {plotted.map((s) => {
              const pt = s.pts[hoverIdx];
              if (!pt) return null;
              return (
                <circle
                  key={s.id}
                  cx={pt.x}
                  cy={pt.y}
                  r="4"
                  fill={s.color}
                  stroke="var(--bg-surface)"
                  strokeWidth="2"
                />
              );
            })}
          </g>
        )}

        {xLabelIndices.map((idx) => {
          const ts = timestamps[idx];
          if (!ts) return null;
          const x = padL + (idx / (count - 1)) * plotW;
          const anchor = idx === 0 ? 'start' : idx === count - 1 ? 'end' : 'middle';
          return (
            <text
              key={idx}
              x={x}
              y={height - 6}
              textAnchor={anchor}
              fill="var(--text-muted)"
              fontSize="10"
              className="mono tabular"
            >
              {ts}
            </text>
          );
        })}
      </svg>

      {hoverIdx !== null && timestamps[hoverIdx] && (
        <div className="chart-tooltip">
          <div className="mono tabular" style={{ color: 'var(--text-muted)', fontSize: 11, marginBottom: 4 }}>
            {timestamps[hoverIdx]}
          </div>
          {plotted.map((s) => (
            <div key={s.id} className="chart-tooltip-row">
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <span className="dot" style={{ background: s.color }} />
                <span>{s.label}</span>
              </span>
              <strong className="mono tabular">
                {(s.values[hoverIdx] ?? 0).toFixed(1)} {s.unit}
              </strong>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

interface RadialGaugeProps {
  score: number;
  label: string;
}

export function RadialGauge({ score, label }: RadialGaugeProps) {
  const size = 112;
  const stroke = 8;
  const radius = (size - stroke) / 2;
  const circumference = 2 * Math.PI * radius;
  const clamped = Math.max(0, Math.min(100, score));
  const offset = circumference - (clamped / 100) * circumference;

  const color =
    clamped >= 80 ? 'var(--status-ok)' : clamped >= 55 ? 'var(--status-warn)' : 'var(--status-danger)';

  return (
    <div className="gauge-wrap">
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          fill="none"
          stroke="var(--bg-subtle)"
          strokeWidth={stroke}
        />
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          fill="none"
          stroke={color}
          strokeWidth={stroke}
          strokeLinecap="round"
          strokeDasharray={circumference}
          strokeDashoffset={offset}
          transform={`rotate(-90 ${size / 2} ${size / 2})`}
          style={{ transition: 'stroke-dashoffset 450ms ease' }}
        />
      </svg>
      <div className="gauge-center">
        <span className="gauge-score tabular">{clamped}</span>
        <span className="gauge-label">{label}</span>
      </div>
    </div>
  );
}
