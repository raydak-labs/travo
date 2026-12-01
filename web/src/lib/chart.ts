import { formatBitRate, formatBytes, formatUptime } from './format';

export type ChartUnit = 'bit_rate' | 'bytes' | 'count' | 'uptime';
export type ChartTimeAxis = 'hours' | 'days';
export type ChartSeriesTone = 'accent' | 'ok' | 'info' | 'warn';

export type ChartSeries = {
  id: string;
  label: string;
  tone: ChartSeriesTone;
  values: readonly (number | null)[];
};

export type ChartWindow = {
  /** Unix seconds drawn left to right. */
  start: number;
  end: number;
  /** Expected bucket length in seconds; gaps > 1.5x break the line. */
  intervalSeconds: number;
};

export type ChartPalette = {
  text: string;
  textMuted: string;
  border: string;
  surface: string;
  series: Record<ChartSeriesTone, string>;
};

export type ChartReadout = {
  index: number;
  at: number;
  timeLabel: string;
  entries: readonly {
    id: string;
    label: string;
    tone: ChartSeriesTone;
    value: number | null;
    formatted: string;
  }[];
};

export type AlignedSeries = {
  timestamps: number[];
  series: (number | null)[][];
  /** Index into the caller's data per aligned point; null for an inserted gap. */
  realIndexByAligned: (number | null)[];
};

/**
 * Inserts one null point after every step longer than 1.5 buckets, so the plot breaks the
 * line on missing buckets and clock jumps (ADR 0026) instead of joining across them.
 */
export function alignTimeSeries(
  timestamps: readonly number[],
  series: readonly ChartSeries[],
  intervalSeconds: number,
): AlignedSeries {
  const out: AlignedSeries = {
    timestamps: [],
    series: series.map(() => []),
    realIndexByAligned: [],
  };
  timestamps.forEach((at, i) => {
    const previous = timestamps[i - 1];
    if (previous !== undefined && at - previous > intervalSeconds * 1.5) {
      out.timestamps.push(previous + intervalSeconds);
      for (const values of out.series) values.push(null);
      out.realIndexByAligned.push(null);
    }
    out.timestamps.push(at);
    series.forEach((s, j) => {
      out.series[j]?.push(s.values[i] ?? null);
    });
    out.realIndexByAligned.push(i);
  });
  return out;
}

/** Values with no recorded neighbour: a line cannot show them, so they are drawn as points. */
export function isolatedIndices(values: readonly (number | null | undefined)[]): number[] {
  const out: number[] = [];
  values.forEach((value, i) => {
    if (value == null) return;
    if (values[i - 1] == null && values[i + 1] == null) out.push(i);
  });
  return out;
}

/** The x span to draw; an empty or reversed window is padded around its start so the span stays positive. */
export function chartXRange(window: ChartWindow): [number, number] {
  if (window.end > window.start) return [window.start, window.end];
  const pad = Math.max(window.intervalSeconds / 2, 1);
  return [window.start - pad, window.start + pad];
}

/** A value as the readout shows it; `missingLabel` where nothing was recorded. */
export function formatChartValue(
  value: number | null,
  unit: ChartUnit,
  missingLabel: string,
): string {
  if (value === null || !Number.isFinite(value)) return missingLabel;
  switch (unit) {
    case 'bit_rate':
      return formatBitRate(value);
    case 'bytes':
      return formatBytes(value);
    case 'count':
      return String(Math.round(value));
    case 'uptime':
      return formatUptime(value);
  }
}

/** A value-axis label; empty for fractional splits of units that have no fractions. */
export function formatAxisTick(value: number, unit: ChartUnit): string {
  switch (unit) {
    case 'bit_rate':
      return formatBitRate(value);
    case 'bytes':
      return value < 1024 && !Number.isInteger(value) ? '' : formatBytes(value);
    case 'count':
      return Number.isInteger(value) ? String(value) : '';
    case 'uptime':
      if (value === 0) return '0m';
      if (value < 60 && !Number.isInteger(value)) return '';
      return formatUptime(value);
  }
}

const MINUTE = 60;
const HOUR = 3600;
const DAY = 86400;
const VALUE_AXIS_INCRS: Partial<Record<ChartUnit, number[]>> = {
  // Bytes print in 1024-based units: power-of-two steps land ticks on round binary values
  // ("512.0 MB", "1.0 GB"), where decimal steps would read "476.8 MB". Up to 1 EiB, so any
  // real total still gets a step large enough for uPlot to draw ticks.
  bytes: Array.from({ length: 61 }, (_, i) => 2 ** i),
  // Seconds below a minute keep a tick above zero in the first minute after a boot; they all
  // read "<1m", so axisTickLabels shows that label once.
  uptime: [
    1,
    2,
    5,
    10,
    15,
    30,
    MINUTE,
    2 * MINUTE,
    5 * MINUTE,
    10 * MINUTE,
    15 * MINUTE,
    30 * MINUTE,
    HOUR,
    2 * HOUR,
    3 * HOUR,
    6 * HOUR,
    12 * HOUR,
    DAY,
    2 * DAY,
    3 * DAY,
    7 * DAY,
    14 * DAY,
    30 * DAY,
    60 * DAY,
    90 * DAY,
    180 * DAY,
    365 * DAY,
    2 * 365 * DAY,
    5 * 365 * DAY,
    10 * 365 * DAY,
    20 * 365 * DAY,
    50 * 365 * DAY,
    100 * 365 * DAY,
  ],
};

/** Value-axis tick steps for a unit; undefined keeps uPlot's decimal steps (SI rates, counts). */
export function valueAxisIncrs(unit: ChartUnit): number[] | undefined {
  return VALUE_AXIS_INCRS[unit];
}

/** Value-axis labels for uPlot's splits; a label repeating the one below it is left out. */
export function axisTickLabels(splits: readonly number[], unit: ChartUnit): string[] {
  let previous: string | undefined;
  return splits.map((split) => {
    const label = formatAxisTick(split, unit);
    const shown = label === previous ? '' : label;
    previous = label;
    return shown;
  });
}

// English only (ADR 0004): a fixed locale keeps the axis independent of the browser's.
const LOCALE = 'en-US';
const clock = { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } as const;
const tickFormats = {
  hours: new Intl.DateTimeFormat(LOCALE, clock),
  days: new Intl.DateTimeFormat(LOCALE, { month: 'short', day: 'numeric' }),
  utcDays: new Intl.DateTimeFormat(LOCALE, { month: 'short', day: 'numeric', timeZone: 'UTC' }),
};
const readoutFormats = {
  utcDay: new Intl.DateTimeFormat(LOCALE, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    timeZone: 'UTC',
  }),
  bucket: new Intl.DateTimeFormat(LOCALE, { month: 'short', day: 'numeric', ...clock }),
};

/**
 * A time-axis label: `14:00` for hours, `Nov 18` for days. `utc` reads day keys stored as UTC
 * midnight, so a browser west of UTC does not show the previous day.
 */
export function formatTimeTick(unixSeconds: number, timeAxis: ChartTimeAxis, utc = false): string {
  const format =
    timeAxis === 'hours' ? tickFormats.hours : utc ? tickFormats.utcDays : tickFormats.days;
  return format.format(unixSeconds * 1000);
}

/** The exact time of a point in the readout: the date for UTC days, else date and time. */
export function formatReadoutTime(
  unixSeconds: number,
  timeAxis: ChartTimeAxis,
  utc = false,
): string {
  const format = timeAxis === 'days' && utc ? readoutFormats.utcDay : readoutFormats.bucket;
  return format.format(unixSeconds * 1000);
}

/** The readout for a point of the caller's data; null outside it. */
export function readoutAt(
  timestamps: readonly number[],
  series: readonly ChartSeries[],
  index: number,
  unit: ChartUnit,
  timeAxis: ChartTimeAxis,
  missingLabel: string,
  utc = false,
): ChartReadout | null {
  const at = timestamps[index];
  if (at === undefined) return null;
  return {
    index,
    at,
    timeLabel: formatReadoutTime(at, timeAxis, utc),
    entries: series.map((s) => {
      const value = s.values[index] ?? null;
      return {
        id: s.id,
        label: s.label,
        tone: s.tone,
        value,
        formatted: formatChartValue(value, unit, missingLabel),
      };
    }),
  };
}

/**
 * Keyboard stepping over the points `0..total-1`. The first arrow press starts next to the
 * newest point; Escape clears; an unhandled key keeps the current point.
 */
export function stepIndex(current: number | null, total: number, key: string): number | null {
  if (total <= 0) return null;
  switch (key) {
    case 'ArrowLeft':
      return Math.max(0, (current ?? total - 1) - 1);
    case 'ArrowRight':
      return Math.min(total - 1, (current ?? 0) + 1);
    case 'Home':
      return 0;
    case 'End':
      return total - 1;
    case 'Escape':
      return null;
    default:
      return current;
  }
}

/** The chart colours from the semantic tokens in app.css, for the current theme. */
export function resolveChartColors(
  style: Pick<CSSStyleDeclaration, 'getPropertyValue'>,
): ChartPalette {
  const token = (name: string) => style.getPropertyValue(name).trim();
  return {
    text: token('--text'),
    textMuted: token('--text-muted'),
    border: token('--border'),
    surface: token('--surface'),
    series: {
      accent: token('--accent'),
      ok: token('--ok'),
      info: token('--info'),
      warn: token('--warn'),
    },
  };
}
