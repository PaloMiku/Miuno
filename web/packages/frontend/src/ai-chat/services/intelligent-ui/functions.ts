/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Pure OpenUI Lang functions adapted from dsh-intelligent-ui
 * (MIT, Copyright (c) 2026 Thesys Inc.). See NOTICE.
 */

import { defineFunction } from '@openuidev/lang-core';
import { z } from 'zod/v4';

// ---- shared.ts ----

export const list = () => z.array(z.any());
export const numbers = () => z.array(z.number());
export const date = () => z.union([z.string(), z.number()]);
export const agg = () => z.enum(["sum", "avg", "count", "min", "max"]);

/** Reads `field` from a row, with dot paths; "" is the item itself, like @Filter. */
export function read(item: unknown, field: string): unknown {
  if (!field) return item;
  let cur: unknown = item;
  for (const key of field.split(".")) {
    if (cur == null || typeof cur !== "object") return undefined;
    cur = (cur as Record<string, unknown>)[key];
  }
  return cur;
}

/**
 * Equality by value: lists and objects compare item by item, and a number
 * matches its string form (ids from inputs are often strings).
 */
export function same(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  const mixed = (typeof a === "number" && typeof b === "string") || (typeof a === "string" && typeof b === "number");
  if (mixed) return String(a) === String(b);
  if (a === null || b === null || typeof a !== "object" || typeof b !== "object") return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  if (Array.isArray(a)) return a.length === (b as unknown[]).length && a.every((x, i) => same(x, (b as unknown[])[i]));
  const ka = Object.keys(a);
  const kb = Object.keys(b);
  return ka.length === kb.length && ka.every((k) => Object.hasOwn(b, k) && same((a as Record<string, unknown>)[k], (b as Record<string, unknown>)[k]));
}

/** A finite number or a thrown error, which the runtime turns into null. */
export function finite(value: number): number {
  if (!Number.isFinite(value)) throw new Error("result is not a finite number");
  return value;
}

export function toNum(value: unknown): number | null {
  if (typeof value === "number") return Number.isFinite(value) ? value : null;
  if (typeof value === "string" && value.trim() !== "") {
    const n = Number(value);
    return Number.isFinite(n) ? n : null;
  }
  return null;
}

export type Agg = "sum" | "avg" | "count" | "min" | "max";

/** Aggregates the numbers read from rows; count counts rows. */
export function aggregate(rows: unknown[], field: string | undefined, how: Agg): number {
  if (how === "count") return rows.length;
  const values = rows.map((r) => toNum(read(r, field ?? ""))).filter((v): v is number => v !== null);
  if (!values.length) return 0;
  switch (how) {
    case "sum":
      return values.reduce((a, b) => a + b, 0);
    case "avg":
      return values.reduce((a, b) => a + b, 0) / values.length;
    case "min":
      return Math.min(...values);
    case "max":
      return Math.max(...values);
  }
}

/** Groups items by a key in first-seen order. */
export function groups(rows: unknown[], key: string): Map<string | number, unknown[]> {
  const out = new Map<string | number, unknown[]>();
  for (const row of rows) {
    const raw = read(row, key);
    const k = typeof raw === "number" ? raw : raw == null || raw === "" ? "Unknown" : String(raw);
    const bucket = out.get(k);
    if (bucket) bucket.push(row);
    else out.set(k, [row]);
  }
  return out;
}

export const MAX_ITEMS = 10000;

// ---- colors.ts ----

const HEX = /^#?([\da-f]{3}|[\da-f]{6})$/i;

/** Three 0-255 channels, or null for anything that is not a hex color. */
function channels(color: string): number[] | null {
  const m = HEX.exec(color.trim());
  if (!m) return null;
  const hex = m[1].length === 3 ? m[1].replace(/./g, "$&$&") : m[1];
  return [0, 2, 4].map((i) => parseInt(hex.slice(i, i + 2), 16));
}

export const MixColor = defineFunction({
  name: "MixColor",
  description: 'The hex color a fraction t of the way from one hex color to another, e.g. @MixColor("#ffffff", "#0285ff", 0.5) for a heatmap or a tint',
  params: z.object({ from: z.string(), to: z.string(), t: z.number() }),
  returns: z.string().nullable(),
  fn: ({ from, to, t }) => {
    const a = channels(from);
    const b = channels(to);
    if (a === null || b === null) return null;
    const k = Math.min(1, Math.max(0, t));
    return `#${a.map((v, i) => Math.round(v + (b[i] - v) * k).toString(16).padStart(2, "0")).join("")}`;
  },
});

export const colorFunctions = [MixColor];

// ---- lists.ts ----

const index = (i: number, length: number) => (i < 0 ? length + i : i);

export const Append = defineFunction({
  name: "Append",
  description: "Copy of the list with item added at the end",
  params: z.object({ list: list(), item: z.any() }),
  returns: list(),
  fn: ({ list, item }) => [...list, item],
});

export const Prepend = defineFunction({
  name: "Prepend",
  description: "Copy of the list with item added at the start",
  params: z.object({ list: list(), item: z.any() }),
  returns: list(),
  fn: ({ list, item }) => [item, ...list],
});

export const Concat = defineFunction({
  name: "Concat",
  description: "Joins two lists",
  params: z.object({ list: list(), more: list() }),
  returns: list(),
  fn: ({ list, more }) => {
    if (list.length + more.length > MAX_ITEMS) throw new Error(`more than ${MAX_ITEMS} items`);
    return [...list, ...more];
  },
});

export const Remove = defineFunction({
  name: "Remove",
  description: 'Copy without the items whose field equals value; field "" compares the items themselves',
  params: z.object({ list: list(), field: z.string(), value: z.any() }),
  returns: list(),
  fn: ({ list, field, value }) => list.filter((item) => !same(read(item, field), value)),
});

export const RemoveAt = defineFunction({
  name: "RemoveAt",
  description: "Copy without the item at index (0-based; negative counts from the end)",
  params: z.object({ list: list(), index: z.number() }),
  returns: list(),
  fn: ({ list, index: at }) => {
    const i = index(Math.trunc(at), list.length);
    return list.filter((_, j) => j !== i);
  },
});

export const Update = defineFunction({
  name: "Update",
  description: "Copy where items whose field equals value get setField set to setValue",
  params: z.object({ list: list(), field: z.string(), value: z.any(), setField: z.string(), setValue: z.any() }),
  returns: list(),
  fn: ({ list, field, value, setField, setValue }) =>
    list.map((item) =>
      item && typeof item === "object" && !Array.isArray(item) && same(read(item, field), value)
        ? { ...item, [setField]: setValue }
        : item,
    ),
});

export const Toggle = defineFunction({
  name: "Toggle",
  description: "Adds item if missing, removes it if present (a set of strings or numbers)",
  params: z.object({ list: list(), item: z.any() }),
  returns: list(),
  fn: ({ list, item }) => (list.some((x) => same(x, item)) ? list.filter((x) => !same(x, item)) : [...list, item]),
});

export const Includes = defineFunction({
  name: "Includes",
  description: "True if the list has item, or the text contains it",
  params: z.object({ list: z.union([list(), z.string()]), item: z.any() }),
  returns: z.boolean(),
  fn: ({ list, item }) =>
    typeof list === "string" ? item != null && list.includes(String(item)) : list.some((x) => same(x, item)),
});

export const Find = defineFunction({
  name: "Find",
  description: "First item whose field equals value, or null",
  params: z.object({ list: list(), field: z.string(), value: z.any() }),
  returns: z.any(),
  fn: ({ list, field, value }) => list.find((item) => same(read(item, field), value)) ?? null,
});

export const IndexOf = defineFunction({
  name: "IndexOf",
  description: "Index of item in the list, or -1",
  params: z.object({ list: list(), item: z.any() }),
  returns: z.number(),
  fn: ({ list, item }) => list.findIndex((x) => same(x, item)),
});

export const Take = defineFunction({
  name: "Take",
  description: "The first n items; a negative n takes the last n",
  params: z.object({ list: list(), n: z.number() }),
  returns: list(),
  fn: ({ list, n }) => {
    const k = Math.trunc(n);
    return k >= 0 ? list.slice(0, k) : list.slice(k);
  },
});

export const Slice = defineFunction({
  name: "Slice",
  description: "Items, or characters of text, from start up to end (not included); negative counts from the end",
  params: z.object({ list: z.union([list(), z.string()]), start: z.number(), end: z.number().optional() }),
  returns: z.union([list(), z.string()]),
  fn: ({ list, start, end }) => {
    const to = end === undefined ? undefined : Math.trunc(end);
    return typeof list === "string" ? list.slice(Math.trunc(start), to) : list.slice(Math.trunc(start), to);
  },
});

export const Unique = defineFunction({
  name: "Unique",
  description: "Distinct items in first-seen order",
  params: z.object({ list: list() }),
  returns: list(),
  fn: ({ list }) => {
    const seen = new Set<string>();
    return list.filter((item) => {
      const key = item !== null && typeof item === "object" ? `o:${JSON.stringify(item)}` : `p:${String(item)}`;
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    });
  },
});

export const Reverse = defineFunction({
  name: "Reverse",
  description: "Copy in reverse order",
  params: z.object({ list: list() }),
  returns: list(),
  fn: ({ list }) => [...list].reverse(),
});

export const Range = defineFunction({
  name: "Range",
  description: "Numbers from start up to end (not included) by step (default 1), e.g. @Range(0, 3) is [0, 1, 2]",
  params: z.object({ start: z.number(), end: z.number(), step: z.number().optional() }),
  returns: z.array(z.number()).nullable(),
  fn: ({ start, end, step = 1 }) => {
    // A zero/non-finite step is a null range, not a fatal error.
    if (step === 0 || !Number.isFinite(step) || !Number.isFinite(start) || !Number.isFinite(end)) return null;
    const count = Math.max(0, Math.ceil((end - start) / step));
    if (count > MAX_ITEMS) return null;
    const whole = Number.isInteger(start) && Number.isInteger(step);
    // Rounding keeps fractional steps clean: 0.1 * 3 is 0.30000000000000004
    return Array.from({ length: count }, (_, i) => (whole ? start + i * step : Number((start + i * step).toPrecision(12))));
  },
});

export const Pick = defineFunction({
  name: "Pick",
  description: "A random item, or null for an empty list; draws anew each time, so call it inside @Set",
  params: z.object({ list: list() }),
  returns: z.any(),
  fn: ({ list }) => (list.length ? list[Math.floor(Math.random() * list.length)] : null),
});

export const Shuffle = defineFunction({
  name: "Shuffle",
  description: "Copy in random order; call it inside @Set",
  params: z.object({ list: list() }),
  returns: list(),
  fn: ({ list }) => {
    const out = [...list];
    for (let i = out.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [out[i], out[j]] = [out[j], out[i]];
    }
    return out;
  },
});

export const Flatten = defineFunction({
  name: "Flatten",
  description: "One list from a list of lists, e.g. [[1, 2], [3]] is [1, 2, 3]",
  params: z.object({ list: list() }),
  returns: list(),
  fn: ({ list }) => {
    const out = list.flatMap((item) => (Array.isArray(item) ? item : [item]));
    if (out.length > MAX_ITEMS) throw new Error(`more than ${MAX_ITEMS} items`);
    return out;
  },
});

export const Chunk = defineFunction({
  name: "Chunk",
  description: "The list cut into lists of size items, e.g. for weeks of 7 days or pages",
  params: z.object({ list: list(), size: z.number() }),
  returns: z.array(list()).nullable(),
  fn: ({ list, size }) => {
    const n = Math.trunc(size);
    // A chunk smaller than one item is null, not a fatal error.
    if (!(n >= 1) || !Number.isFinite(n)) return null;
    const out: unknown[][] = [];
    for (let i = 0; i < list.length; i += n) out.push(list.slice(i, i + n));
    return out;
  },
});

export const listFunctions = [
  Append, Prepend, Concat, Remove, RemoveAt, Update, Toggle, Includes, Find, IndexOf,
  Take, Slice, Unique, Reverse, Range, Pick, Shuffle, Flatten, Chunk,
];

// ---- numbers.ts ----

/** A finite result, or null: an out-of-domain call renders as nothing instead of
 *  throwing, which the render boundary would turn into the whole-card fallback. */
const finiteOrNull = (value: number) => (Number.isFinite(value) ? value : null);

export const Pow = defineFunction({
  name: "Pow",
  description: "base raised to exponent",
  params: z.object({ base: z.number(), exponent: z.number() }),
  returns: z.number().nullable(),
  fn: ({ base, exponent }) => finiteOrNull(Math.pow(base, exponent)),
});

export const Sqrt = defineFunction({
  name: "Sqrt",
  description: "Square root; null for a negative number",
  params: z.object({ number: z.number() }),
  returns: z.number().nullable(),
  fn: ({ number }) => (number < 0 ? null : Math.sqrt(number)),
});

export const Random = defineFunction({
  name: "Random",
  description: "Random number from min to max (integer true: a whole number, max included); draws anew each time, so call it inside @Set",
  params: z.object({ min: z.number(), max: z.number(), integer: z.boolean().optional() }),
  returns: z.number().nullable(),
  fn: ({ min, max, integer }) => {
    const lo = Math.min(min, max);
    const hi = Math.max(min, max);
    if (!integer) return lo + Math.random() * (hi - lo);
    const a = Math.ceil(lo);
    const b = Math.floor(hi);
    // No whole number in the interval is a null draw, not a fatal error.
    if (a > b) return null;
    return a + Math.floor(Math.random() * (b - a + 1));
  },
});

export const Clamp = defineFunction({
  name: "Clamp",
  description: "number kept between min and max",
  params: z.object({ number: z.number(), min: z.number(), max: z.number() }),
  returns: z.number(),
  fn: ({ number, min, max }) => Math.min(Math.max(number, Math.min(min, max)), Math.max(min, max)),
});

export const Percent = defineFunction({
  name: "Percent",
  description: "part / total * 100, e.g. @Percent(3, 4) is 75; 0 when total is 0",
  params: z.object({ part: z.number(), total: z.number() }),
  returns: z.number().nullable(),
  fn: ({ part, total }) => (total === 0 ? 0 : finiteOrNull((part / total) * 100)),
});

export const Lerp = defineFunction({
  name: "Lerp",
  description: "The value a fraction t of the way from a to b",
  params: z.object({ a: z.number(), b: z.number(), t: z.number() }),
  returns: z.number().nullable(),
  fn: ({ a, b, t }) => finiteOrNull(a + (b - a) * t),
});

export const Allocate = defineFunction({
  name: "Allocate",
  description: "Splits total in proportion to weights, rounded to decimals (default 2), so the parts add up to exactly total, e.g. @Allocate(100, [1, 1, 1]) is [33.34, 33.33, 33.33]",
  params: z.object({ total: z.number(), weights: numbers(), decimals: z.number().optional() }),
  returns: z.array(z.number()).nullable(),
  fn: ({ total, weights, decimals }) => {
    const sum = weights.reduce((a, b) => a + b, 0);
    if (!weights.length || weights.some((w) => !Number.isFinite(w) || w < 0)) return null;
    // All-zero weights (a day with nothing to split across) give all zeros
    if (sum === 0) return weights.map(() => 0);
    // Whole units (cents for 2 decimals); the leftover units go to the largest remainders
    const scale = 10 ** Math.min(6, Math.max(0, Math.round(decimals ?? 2)));
    const units = Math.round(Math.abs(total) * scale);
    const exact = weights.map((w) => (units * w) / sum);
    const parts = exact.map(Math.floor);
    let left = units - parts.reduce((a, b) => a + b, 0);
    const order = exact.map((x, i) => ({ i, rest: x - Math.floor(x) })).sort((a, b) => b.rest - a.rest || a.i - b.i);
    for (const { i } of order) {
      if (left <= 0) break;
      parts[i] += 1;
      left -= 1;
    }
    return parts.map((p) => (total < 0 ? -p : p) / scale);
  },
});

export const Payment = defineFunction({
  name: "Payment",
  description: "Payment per period that repays principal over periods at rate percent per period, e.g. a 30-year loan at 6% a year: @Payment(300000, 6 / 12, 360)",
  params: z.object({ principal: z.number(), rate: z.number(), periods: z.number() }),
  returns: z.number().nullable(),
  fn: ({ principal, rate, periods }) => {
    if (!(periods > 0)) return null;
    const r = rate / 100;
    return finiteOrNull(r === 0 ? principal / periods : (principal * r) / (1 - Math.pow(1 + r, -periods)));
  },
});

// Units per kind, as the factor to the kind's base unit (m, kg, l, m/s)
const UNITS: Record<string, [string, number]> = {
  mm: ["length", 0.001], cm: ["length", 0.01], m: ["length", 1], km: ["length", 1000],
  in: ["length", 0.0254], ft: ["length", 0.3048], yd: ["length", 0.9144], mi: ["length", 1609.344],
  mg: ["mass", 1e-6], g: ["mass", 0.001], kg: ["mass", 1], oz: ["mass", 0.028349523125], lb: ["mass", 0.45359237], st: ["mass", 6.35029318],
  ml: ["volume", 0.001], l: ["volume", 1], tsp: ["volume", 0.00492892159375], tbsp: ["volume", 0.0147867647812], floz: ["volume", 0.0295735295625],
  cup: ["volume", 0.2365882365], pt: ["volume", 0.473176473], qt: ["volume", 0.946352946], gal: ["volume", 3.785411784],
  "m/s": ["speed", 1], "km/h": ["speed", 1 / 3.6], mph: ["speed", 0.44704], kn: ["speed", 0.514444],
  m2: ["area", 1], km2: ["area", 1e6], ft2: ["area", 0.09290304], ha: ["area", 10000], acre: ["area", 4046.8564224],
};
const TEMPS = ["c", "f", "k"];
const toCelsius = (v: number, u: string) => (u === "f" ? ((v - 32) * 5) / 9 : u === "k" ? v - 273.15 : v);
const fromCelsius = (v: number, u: string) => (u === "f" ? (v * 9) / 5 + 32 : u === "k" ? v + 273.15 : v);

export const Convert = defineFunction({
  name: "Convert",
  description:
    "value from one unit to another: mm cm m km in ft yd mi; mg g kg oz lb st; ml l tsp tbsp floz cup pt qt gal (US); m/s km/h mph kn; m2 km2 ft2 ha acre; c f k",
  params: z.object({ value: z.number(), from: z.string(), to: z.string() }),
  returns: z.number().nullable(),
  fn: ({ value, from, to }) => {
    const [a, b] = [from.trim().toLowerCase(), to.trim().toLowerCase()];
    if (TEMPS.includes(a) && TEMPS.includes(b)) return finiteOrNull(fromCelsius(toCelsius(value, a), b));
    const [ua, ub] = [UNITS[a], UNITS[b]];
    if (!ua || !ub || ua[0] !== ub[0]) return null;
    return finiteOrNull((value * ua[1]) / ub[1]);
  },
});

export const numberFunctions = [Pow, Sqrt, Random, Clamp, Percent, Lerp, Allocate, Payment, Convert];

// ---- text.ts ----

const LOCALE = "en-US";

function currencyCode(code: string | undefined): string {
  const upper = (code ?? "USD").toUpperCase();
  return /^[A-Z]{3}$/.test(upper) ? upper : "USD";
}

/** Formats with Intl; an unknown currency code falls back to USD instead of throwing. */
function format(value: number, options: Intl.NumberFormatOptions): string {
  try {
    return value.toLocaleString(LOCALE, options);
  } catch {
    return value.toLocaleString(LOCALE, { ...options, currency: "USD" });
  }
}

export const Format = defineFunction({
  name: "Format",
  description:
    'Number as text: "number" 12,345.6, "currency" $12,345.68 (currency is a code like "EUR"), "percent" 45 -> 45%, "compact" 1.2M ($1.2M with a currency)',
  params: z.object({
    value: z.number(),
    kind: z.enum(["number", "currency", "percent", "compact"]).optional(),
    decimals: z.number().optional(),
    currency: z.string().optional(),
  }),
  returns: z.string(),
  fn: ({ value, kind = "number", decimals, currency }) => {
    if (!Number.isFinite(value)) throw new Error("value is not a finite number");
    const d = decimals === undefined ? undefined : Math.min(Math.max(Math.trunc(decimals), 0), 10);
    // decimals caps the digits; only currency pads to it, so 600 never reads "600.0".
    const digits = (fallbackMax: number, fallbackMin = 0) =>
      d === undefined
        ? { minimumFractionDigits: fallbackMin, maximumFractionDigits: fallbackMax }
        : { minimumFractionDigits: fallbackMin && d, maximumFractionDigits: d };
    switch (kind) {
      case "currency":
        return format(value, { style: "currency", currency: currencyCode(currency), ...digits(2, 2) });
      case "percent":
        return `${format(value, digits(1))}%`;
      case "compact":
        return format(value, {
          notation: "compact",
          ...digits(1),
          ...(currency ? { style: "currency", currency: currencyCode(currency) } : {}),
        });
      default:
        return format(value, digits(2));
    }
  },
});

export const Join = defineFunction({
  name: "Join",
  description: 'Joins the items (or their field) into text with sep (default ", "), skipping nulls',
  params: z.object({ list: list(), sep: z.string().optional(), field: z.string().optional() }),
  returns: z.string(),
  fn: ({ list, sep = ", ", field = "" }) =>
    list
      .map((item) => read(item, field))
      .filter((v) => v != null)
      .map((v) => (typeof v === "object" ? JSON.stringify(v) : String(v)))
      .join(sep),
});

export const Plural = defineFunction({
  name: "Plural",
  description: 'Count and word: @Plural(1, "guest") is "1 guest", 3 gives "3 guests"; plural defaults to word + "s"',
  params: z.object({ n: z.number(), word: z.string(), plural: z.string().optional() }),
  returns: z.string(),
  fn: ({ n, word, plural }) => `${format(n, { maximumFractionDigits: 2 })} ${Math.abs(n) === 1 ? word : (plural ?? `${word}s`)}`,
});

export const Pad = defineFunction({
  name: "Pad",
  description: 'Pads the start of value to length with char (default "0"), e.g. 7 -> "07"',
  params: z.object({ value: z.union([z.string(), z.number()]), length: z.number(), char: z.string().optional() }),
  returns: z.string(),
  fn: ({ value, length, char = "0" }) => String(value).padStart(Math.min(Math.trunc(length), 1000), char || "0"),
});

export const Upper = defineFunction({
  name: "Upper",
  description: "Text in upper case",
  params: z.object({ text: z.string() }),
  returns: z.string(),
  fn: ({ text }) => text.toUpperCase(),
});

export const Lower = defineFunction({
  name: "Lower",
  description: "Text in lower case",
  params: z.object({ text: z.string() }),
  returns: z.string(),
  fn: ({ text }) => text.toLowerCase(),
});

export const Trim = defineFunction({
  name: "Trim",
  description: "Text without spaces at the start and end",
  params: z.object({ text: z.string() }),
  returns: z.string(),
  fn: ({ text }) => text.trim(),
});

export const Capitalize = defineFunction({
  name: "Capitalize",
  description: 'Each word with a capital first letter, e.g. "new york" is "New York"',
  params: z.object({ text: z.string() }),
  returns: z.string(),
  fn: ({ text }) => text.replace(/(^|[\s\-(/"])(\p{L})/gu, (_, before: string, letter: string) => before + letter.toUpperCase()),
});

export const Split = defineFunction({
  name: "Split",
  description: 'List of the parts of text between sep (default ","), each trimmed, empty parts dropped, e.g. @Split("a, b,,c") is ["a", "b", "c"]',
  params: z.object({ text: z.string(), sep: z.string().optional() }),
  returns: z.array(z.string()),
  fn: ({ text, sep = "," }) => {
    const parts = text.split(sep === "" ? "" : sep).map((p) => p.trim()).filter((p) => p !== "");
    if (parts.length > MAX_ITEMS) throw new Error(`more than ${MAX_ITEMS} items`);
    return parts;
  },
});

export const Replace = defineFunction({
  name: "Replace",
  description: "Text with every find replaced by replacement",
  params: z.object({ text: z.string(), find: z.string(), replacement: z.string() }),
  returns: z.string(),
  fn: ({ text, find, replacement }) => (find === "" ? text : text.split(find).join(replacement)),
});

export const Duration = defineFunction({
  name: "Duration",
  description: 'Seconds as text: "short" 1h 20m, 4m 05s, 45s (default); "clock" 1:20:00, 4:05',
  params: z.object({ seconds: z.number(), style: z.enum(["short", "clock"]).optional() }),
  returns: z.string(),
  fn: ({ seconds, style = "short" }) => {
    if (!Number.isFinite(seconds)) throw new Error("seconds is not a finite number");
    const sign = seconds < 0 ? "-" : "";
    const total = Math.round(Math.abs(seconds));
    const [h, m, s] = [Math.floor(total / 3600), Math.floor((total % 3600) / 60), total % 60];
    const two = (n: number) => String(n).padStart(2, "0");
    if (style === "clock") return sign + (h ? `${h}:${two(m)}:${two(s)}` : `${m}:${two(s)}`);
    if (h) return `${sign}${h}h${m ? ` ${m}m` : ""}`;
    if (m) return `${sign}${m}m${s ? ` ${two(s)}s` : ""}`;
    return `${sign}${s}s`;
  },
});

export const Default = defineFunction({
  name: "Default",
  description: 'value, or fallback when value is null, "" or not a number, e.g. an empty number input: @Default($weight, 0)',
  params: z.object({ value: z.any().optional(), fallback: z.any() }),
  returns: z.any(),
  fn: ({ value, fallback }) =>
    value == null || value === "" || (typeof value === "number" && Number.isNaN(value)) ? fallback : value,
});

export const textFunctions = [Format, Join, Plural, Pad, Upper, Lower, Trim, Capitalize, Split, Replace, Duration, Default];

// ---- dates.ts ----

const DAY = 86_400_000;
const DATE_ONLY = /^(\d{4})-(\d{2})-(\d{2})$/;

/**
 * A date as a calendar day (days since 1970-01-01) plus, for a timestamp, the
 * instant. "YYYY-MM-DD" is a calendar date with no time zone; a timestamp or an
 * ISO date-time is read in the viewer's time zone.
 */
type Parsed = { day: number; instant: Date | null };

export function parseDate(value: string | number): Parsed {
  if (typeof value === "string") {
    const m = DATE_ONLY.exec(value.trim());
    if (m) {
      const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
      const utc = Date.UTC(y, mo - 1, d);
      const check = new Date(utc);
      if (check.getUTCMonth() !== mo - 1 || check.getUTCDate() !== d) throw new Error(`invalid date "${value}"`);
      return { day: utc / DAY, instant: null };
    }
  }
  const instant = new Date(value);
  if (Number.isNaN(instant.getTime())) throw new Error(`invalid date "${value}"`);
  return { day: Date.UTC(instant.getFullYear(), instant.getMonth(), instant.getDate()) / DAY, instant };
}

export function isoDay(day: number): string {
  return new Date(day * DAY).toISOString().slice(0, 10);
}

/**
 * parseDate for data that may still be empty. A program's documented dynamic
 * flow (a DatePicker bound to `$d = ""`) reaches these functions on first paint;
 * an unparseable value returns null and the date function returns its neutral
 * empty value instead of throwing, which would replace the whole card.
 */
export function tryParseDate(value: string | number): Parsed | null {
  try {
    return parseDate(value);
  } catch {
    return null;
  }
}

const STYLES: Record<string, Intl.DateTimeFormatOptions> = {
  date: { month: "short", day: "numeric", year: "numeric" },
  short: { month: "short", day: "numeric" },
  long: { weekday: "long", month: "long", day: "numeric", year: "numeric" },
  weekday: { weekday: "short" },
  month: { month: "short", year: "numeric" },
  time: { hour: "numeric", minute: "2-digit" },
  datetime: { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" },
};

export const Now = defineFunction({
  name: "Now",
  description: "The current date and time as an ISO string",
  params: z.object({}),
  returns: z.string(),
  fn: () => new Date().toISOString(),
});

export const FormatDate = defineFunction({
  name: "FormatDate",
  description:
    'A date as text: "date" Oct 9, 2026 (default), "short" Oct 9, "long" Friday, October 9, 2026, "weekday" Fri, "month" Oct 2026, "time" 9:30 PM, "datetime", "iso" 2026-10-09. Dates are "YYYY-MM-DD", ISO or a timestamp',
  params: z.object({
    date: date(),
    style: z.enum(["date", "short", "long", "weekday", "month", "time", "datetime", "iso"]).optional(),
  }),
  returns: z.string(),
  fn: ({ date, style = "date" }) => {
    const parsed = tryParseDate(date);
    if (parsed === null) return "";
    const { day, instant } = parsed;
    if (style === "iso") return isoDay(day);
    // A calendar date formats in UTC so its day never shifts with the viewer's zone
    const at = instant ?? new Date(day * DAY);
    return at.toLocaleString("en-US", { ...STYLES[style], ...(instant ? {} : { timeZone: "UTC" }) });
  },
});

export const AddDays = defineFunction({
  name: "AddDays",
  description: 'The date days later (negative: earlier), as "YYYY-MM-DD"',
  params: z.object({ date: date(), days: z.number() }),
  returns: z.string(),
  fn: ({ date, days }) => {
    const parsed = tryParseDate(date);
    return parsed === null ? "" : isoDay(parsed.day + Math.trunc(days));
  },
});

export const DaysBetween = defineFunction({
  name: "DaysBetween",
  description: "Calendar days from one date to another (negative if to is earlier)",
  params: z.object({ from: date(), to: date() }),
  returns: z.number().nullable(),
  fn: ({ from, to }) => {
    const [a, b] = [tryParseDate(from), tryParseDate(to)];
    return a === null || b === null ? null : b.day - a.day;
  },
});

export const Today = defineFunction({
  name: "Today",
  description: 'Today\'s date in the viewer\'s time zone, as "YYYY-MM-DD"',
  params: z.object({}),
  returns: z.string(),
  fn: () => isoDay(parseDate(Date.now()).day),
});

/** Year, month (0-11) and day of a calendar day. */
function ymd(day: number): [number, number, number] {
  const d = new Date(day * DAY);
  return [d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()];
}

export const AddMonths = defineFunction({
  name: "AddMonths",
  description: 'The date months later (negative: earlier), kept within the month (Jan 31 + 1 is Feb 28), as "YYYY-MM-DD"; 12 months is a year',
  params: z.object({ date: date(), months: z.number() }),
  returns: z.string(),
  fn: ({ date, months }) => {
    const parsed = tryParseDate(date);
    if (parsed === null) return "";
    const [y, m, d] = ymd(parsed.day);
    const target = m + Math.trunc(months);
    const last = new Date(Date.UTC(y, target + 1, 0)).getUTCDate();
    return isoDay(Date.UTC(y, target, Math.min(d, last)) / DAY);
  },
});

export const MonthsBetween = defineFunction({
  name: "MonthsBetween",
  description: "Whole months from one date to another (negative if to is earlier); @Floor(@MonthsBetween(birthday, @Today()) / 12) is an age",
  params: z.object({ from: date(), to: date() }),
  returns: z.number().nullable(),
  fn: ({ from, to }) => {
    const [a, b] = [tryParseDate(from), tryParseDate(to)];
    if (a === null || b === null) return null;
    const [y1, m1, d1] = ymd(a.day);
    const [y2, m2, d2] = ymd(b.day);
    let months = (y2 - y1) * 12 + (m2 - m1);
    if (months > 0 && d2 < d1) months -= 1;
    if (months < 0 && d2 > d1) months += 1;
    return months;
  },
});

export const StartOf = defineFunction({
  name: "StartOf",
  description: 'First day of the date\'s "week" (Monday), "month" or "year", as "YYYY-MM-DD"',
  params: z.object({ date: date(), unit: z.enum(["week", "month", "year"]) }),
  returns: z.string(),
  fn: ({ date, unit }) => {
    const parsed = tryParseDate(date);
    if (parsed === null) return "";
    const day = parsed.day;
    const [y, m] = ymd(day);
    if (unit === "week") return isoDay(day - ((new Date(day * DAY).getUTCDay() + 6) % 7));
    return isoDay(Date.UTC(y, unit === "month" ? m : 0, 1) / DAY);
  },
});

export const dateFunctions = [Now, Today, FormatDate, AddDays, AddMonths, DaysBetween, MonthsBetween, StartOf];

export const functions = [
  MixColor,
  Append, Prepend, Concat, Remove, RemoveAt, Update, Toggle, Includes, Find, IndexOf, Take, Slice, Unique, Reverse, Range, Pick, Shuffle, Flatten, Chunk,
  Pow, Sqrt, Random, Clamp, Percent, Lerp, Allocate, Payment, Convert,
  Format, Join, Plural, Pad, Upper, Lower, Trim, Capitalize, Split, Replace, Duration, Default,
  Now, Today, FormatDate, AddDays, AddMonths, DaysBetween, MonthsBetween, StartOf,
];
