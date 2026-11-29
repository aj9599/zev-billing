// Turns the per-meter series of /dashboard/consumption-by-building into the
// two views of the building chart:
//   - Bilanz: where the consumed power comes from (solar, battery, grid) and
//     where the surplus goes (battery, grid export).
//   - Verbraucher: who consumes it (apartments, heating, chargers, ...).
//
// Every backend point is the average power (W) of the 15-minute slot ENDING
// at its timestamp. All values here are kW per slot, or kWh per day for the
// daily bars.

export interface MeterSeries {
  meter_id: number;
  meter_name: string;
  meter_type: string;
  user_name?: string;
  data: Array<{ timestamp: string; power: number; source: string }>;
}

export interface BuildingSeries {
  building_id: number;
  building_name: string;
  meters: MeterSeries[];
}

export interface Consumer {
  key: string;
  name: string;
  meterType: string;
  color: string;
  /** Unmetered remainder (total load minus all metered consumers). */
  rest?: boolean;
}

/** One 15-minute slot (kW) or one day (kWh). */
export interface Point {
  t: number;          // slot end (ms) or day start (ms)
  load: number;       // total consumption
  pv: number;         // solar production
  direct: number;     // solar used directly
  dis: number;        // battery → house
  grid: number;       // grid → house
  chg: number;        // into the battery
  exp: number;        // fed into the grid
  slots?: number;     // daily points: number of slots with data
  [consumerKey: string]: number | undefined;
}

export interface BuildingEnergy {
  points: Point[];
  consumers: Consumer[];
  hasSolar: boolean;
  hasBattery: boolean;
  hasGridMeter: boolean;
}

// Validated categorical order (CVD-safe on adjacent pairs). Yellow is left
// out: it is reserved for solar in both views.
export const CONSUMER_COLORS = ['#257de0', '#f47230', '#00b894', '#ec4647', '#6a4ce2', '#ee7fac'];
export const OTHER_COLOR = '#9ca3af';

export const BALANCE_COLORS = {
  solar: '#f2a600',
  battery: '#00b894',
  grid: '#257de0',
};

const CONSUMER_TYPES = ['apartment_meter', 'heating_meter', 'house_meter', 'other', 'charger'];

const kw = (w: number) => w / 1000;

export function consumerKey(m: MeterSeries): string {
  return m.meter_type === 'charger' ? `charger_${m.meter_id}_${m.user_name ?? ''}` : `meter_${m.meter_id}`;
}

export function consumerName(m: MeterSeries): string {
  if (m.meter_type === 'charger') return m.user_name ? `${m.meter_name} · ${m.user_name}` : m.meter_name;
  return m.user_name ? `${m.meter_name} · ${m.user_name}` : m.meter_name;
}

/** Builds the 15-minute balance for one building. */
export function buildBuildingEnergy(b: BuildingSeries, restLabel: string, otherLabel: string, houseRestLabel = ''): BuildingEnergy {
  const meters = b.meters || [];
  const slots = new Map<number, Point>();
  const slot = (ts: string): Point => {
    const t = Math.round(new Date(ts).getTime() / 60000) * 60000;
    let p = slots.get(t);
    if (!p) {
      p = { t, load: 0, pv: 0, direct: 0, dis: 0, grid: 0, chg: 0, exp: 0 };
      slots.set(t, p);
    }
    return p;
  };

  let hasSolar = false, hasBattery = false, hasGridMeter = false;
  const gridIn = new Map<number, number>();
  const metered = new Map<number, number>();
  const energyByKey = new Map<string, number>();
  const consumerMeters: MeterSeries[] = [];

  for (const m of meters) {
    const isConsumer = CONSUMER_TYPES.includes(m.meter_type);
    if (isConsumer) consumerMeters.push(m);
    if (m.meter_type === 'solar_meter') hasSolar = true;
    if (m.meter_type === 'battery_meter') hasBattery = true;
    if (m.meter_type === 'total_meter') hasGridMeter = true;
    const key = consumerKey(m);
    for (const r of m.data || []) {
      const p = slot(r.timestamp);
      const v = kw(r.power);
      switch (r.source) {
        case 'solar_meter': p.pv += Math.abs(v); break;          // sent negative
        case 'battery_meter': p.dis += Math.max(0, v); break;
        case 'battery_meter_charge': p.chg += Math.max(0, v); break;
        case 'total_meter': gridIn.set(p.t, (gridIn.get(p.t) ?? 0) + Math.max(0, v)); break;
        case 'total_meter_export': p.exp += Math.max(0, v); break;
        default:
          if (isConsumer) {
            const val = Math.max(0, v);
            p[key] = ((p[key] as number | undefined) ?? 0) + val;
            metered.set(p.t, (metered.get(p.t) ?? 0) + val);
            energyByKey.set(key, (energyByKey.get(key) ?? 0) + val);
          }
      }
    }
  }

  const points = Array.from(slots.values()).sort((a, b) => a.t - b.t);

  // A house meter (e.g. E3DC "Hausverbrauch") measures the whole house, so
  // chargers, boilers etc. behind it are already inside its value; stacking
  // both would count them twice.
  //  - With a grid meter the house load is the energy balance
  //    (grid import − export + solar + battery discharge − battery charge).
  //    Everything the separate meters don't explain is shown as
  //    "Hausverbrauch", so the house meter itself is not stacked at all.
  //  - Without a grid meter the house meter is the best total we have; it
  //    then only keeps what the other metered consumers don't explain.
  const houseMeters = consumerMeters.filter(m => m.meter_type === 'house_meter');
  const houseKeys = houseMeters.map(consumerKey);
  const otherKeys = consumerMeters.filter(m => m.meter_type !== 'house_meter').map(consumerKey);
  const houseFromBalance = hasGridMeter && houseKeys.length > 0;
  const val = (p: Point, k: string) => (p[k] as number | undefined) ?? 0;
  if (houseFromBalance) {
    for (const p of points) {
      const house = houseKeys.reduce((sum, k) => sum + val(p, k), 0);
      metered.set(p.t, (metered.get(p.t) ?? 0) - house);
      for (const k of houseKeys) delete p[k];
    }
    for (const k of houseKeys) energyByKey.delete(k);
    consumerMeters.splice(0, consumerMeters.length, ...consumerMeters.filter(m => m.meter_type !== 'house_meter'));
  } else if (houseKeys.length && otherKeys.length) {
    for (const hk of houseKeys) energyByKey.set(hk, 0);
    for (const p of points) {
      const house = houseKeys.reduce((sum, k) => sum + val(p, k), 0);
      if (house <= 0) continue;
      const others = otherKeys.reduce((sum, k) => sum + val(p, k), 0);
      const scale = Math.max(0, house - others) / house;
      for (const hk of houseKeys) {
        const v = val(p, hk) * scale;
        p[hk] = v;
        energyByKey.set(hk, (energyByKey.get(hk) ?? 0) + v);
      }
      metered.set(p.t, (metered.get(p.t) ?? 0) - house + house * scale);
    }
  }

  // Balance per slot. With a grid meter the load follows from the energy
  // balance at the grid connection; without one, from the consumer meters.
  let restEnergy = 0;
  for (const p of points) {
    const m = metered.get(p.t) ?? 0;
    if (hasGridMeter) {
      const imp = gridIn.get(p.t) ?? 0;
      p.load = Math.max(0, imp - p.exp + p.pv + p.dis - p.chg);
    } else {
      p.load = m;
    }
    p.direct = Math.min(p.pv, p.load);
    p.dis = Math.min(p.dis, p.load - p.direct);
    p.grid = Math.max(0, p.load - p.direct - p.dis);
    if (!hasGridMeter) p.exp = Math.max(0, p.pv - p.direct - p.chg);
    const rest = Math.max(0, p.load - Math.max(0, m));
    p.__rest = rest;
    restEnergy += rest;
  }

  // The house keeps its orange; the separate meters use the other colours.
  const palette = houseFromBalance ? CONSUMER_COLORS.filter((_, i) => i !== 1) : CONSUMER_COLORS;
  const maxShown = palette.length;
  // Consumers in a stable order (type, then name), so a colour belongs to the
  // meter and never moves when another one is hidden. Past the palette the
  // smallest ones fold into "Weitere".
  const typeRank = (t: string) => CONSUMER_TYPES.indexOf(t);
  consumerMeters.sort((a, b) => typeRank(a.meter_type) - typeRank(b.meter_type) || consumerName(a).localeCompare(consumerName(b)));
  let shown = consumerMeters.filter(m => (energyByKey.get(consumerKey(m)) ?? 0) > 0 || consumerMeters.length <= maxShown);
  let folded: MeterSeries[] = [];
  if (shown.length > maxShown) {
    const keep = new Set(
      [...shown].sort((a, b) => (energyByKey.get(consumerKey(b)) ?? 0) - (energyByKey.get(consumerKey(a)) ?? 0))
        .slice(0, maxShown - 1).map(consumerKey)
    );
    folded = shown.filter(m => !keep.has(consumerKey(m)));
    shown = shown.filter(m => keep.has(consumerKey(m)));
  }
  const consumers: Consumer[] = shown.map((m, i) => ({
    key: consumerKey(m),
    name: m.meter_type === 'house_meter' && otherKeys.length && houseRestLabel ? `${consumerName(m)} · ${houseRestLabel}` : consumerName(m),
    meterType: m.meter_type, color: palette[i],
  }));
  if (folded.length) {
    const keys = folded.map(consumerKey);
    for (const p of points) p.__other = keys.reduce((s, k) => s + ((p[k] as number | undefined) ?? 0), 0);
    consumers.push({ key: '__other', name: `${otherLabel} (${folded.length})`, meterType: 'other', color: OTHER_COLOR });
  }
  const totalLoad = points.reduce((s, p) => s + p.load, 0);
  if (houseFromBalance) {
    // Total load minus all separately metered consumers = the house itself.
    consumers.unshift({ key: '__rest', name: houseMeters[0].meter_name || restLabel, meterType: 'house_meter', color: CONSUMER_COLORS[1], rest: true });
  } else if (hasGridMeter && totalLoad > 0 && restEnergy / totalLoad > 0.02) {
    consumers.push({ key: '__rest', name: restLabel, meterType: 'rest', color: '#d1d5db', rest: true });
  }
  for (const p of points) for (const c of consumers) if (p[c.key] === undefined) p[c.key] = 0;

  return { points, consumers, hasSolar, hasBattery, hasGridMeter };
}

/** Sums 15-minute slots (kW) into calendar days (kWh). */
export function toDaily(points: Point[], keys: string[]): Point[] {
  const days = new Map<number, Point>();
  for (const p of points) {
    // A slot ending at 00:00 belongs to the day before.
    const d = new Date(p.t - 1);
    d.setHours(0, 0, 0, 0);
    const t = d.getTime();
    let day = days.get(t);
    if (!day) {
      day = { t, load: 0, pv: 0, direct: 0, dis: 0, grid: 0, chg: 0, exp: 0, slots: 0 };
      for (const k of keys) day[k] = 0;
      days.set(t, day);
    }
    for (const k of ['load', 'pv', 'direct', 'dis', 'grid', 'chg', 'exp', ...keys]) {
      day[k] = (day[k] as number) + ((p[k] as number | undefined) ?? 0) * 0.25;
    }
    day.slots = (day.slots ?? 0) + 1;
  }
  return Array.from(days.values()).sort((a, b) => a.t - b.t);
}

export interface Totals {
  load: number; pv: number; grid: number; exp: number; chg: number;
  selfPct: number | null; autarkyPct: number | null; peak: number;
}

/** Period totals (kWh) and peak load (kW) from 15-minute points. */
export function totals(points: Point[]): Totals {
  const s = (k: keyof Point) => points.reduce((a, p) => a + ((p[k] as number) ?? 0) * 0.25, 0);
  const load = s('load'), pv = s('pv'), grid = s('grid'), exp = s('exp'), chg = s('chg');
  return {
    load, pv, grid, exp, chg,
    selfPct: pv > 0.01 ? Math.min(100, Math.max(0, (pv - exp) / pv * 100)) : null,
    autarkyPct: load > 0.01 ? Math.min(100, Math.max(0, (load - grid) / load * 100)) : null,
    peak: points.reduce((m, p) => Math.max(m, p.load), 0),
  };
}
