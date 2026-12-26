// 放送日と番組表の配置の計算。放送上の 1 日は日本時間の 5:00 から翌 4:59 (端末の時間帯に左右されない)。

const DAY = 86400000;
const OFFSET = 9 * 3600000 - 5 * 3600000;
const MINUTES = 1440;
const MIN_LENGTH = 8;

export const dayOf = (ms: number) => new Date(Math.floor((ms + OFFSET) / DAY) * DAY).toISOString().slice(0, 10);
export const startOf = (date: string) => Date.parse(`${date}T00:00:00Z`) - OFFSET;
export const addDays = (date: string, n: number) => new Date(Date.parse(`${date}T00:00:00Z`) + n * DAY).toISOString().slice(0, 10);
export const weekday = (date: string) => new Date(`${date}T00:00:00Z`).getUTCDay();
// 日付の書き方は端末のロケールに合わせる。放送の時刻なので、時間帯は日本に固定する。
export const LOCALE = globalThis.navigator?.languages?.[0] ?? globalThis.navigator?.language ?? "ja-JP";
const formats = new Map<string, Intl.DateTimeFormat>();
function format(locale: string, options: Intl.DateTimeFormatOptions) {
  const key = `${locale} ${JSON.stringify(options)}`;
  if (!formats.has(key)) formats.set(key, new Intl.DateTimeFormat(locale, options));
  return formats.get(key)!;
}
const TOKYO = { timeZone: "Asia/Tokyo" } as const;
const DATE = { year: "numeric", month: "numeric", day: "numeric", weekday: "short" } as const;
const TIME = { hour: "2-digit", minute: "2-digit" } as const;
export const label = (date: string, locale = LOCALE) => format(locale, { timeZone: "UTC", month: "long", day: "numeric", weekday: "short" }).format(Date.parse(`${date}T00:00:00Z`));
export const day = (ms: number, locale = LOCALE) => format(locale, { ...TOKYO, dateStyle: "medium" }).format(ms);
export const dateTime = (ms: number, locale = LOCALE) => format(locale, { ...TOKYO, ...DATE, ...TIME }).format(ms);
export const range = (start: number, end: number, locale = LOCALE) => `${dateTime(start, locale)}〜${format(locale, { ...TOKYO, ...TIME }).format(end)}`;
// 放送日の 0:00 からの時と分。深夜は 24 時以降になる。
export const clock = (ms: number, date: string) => {
  const minutes = Math.floor((ms - (startOf(date) - 5 * 3600000)) / 60000);
  return { hour: Math.floor(minutes / 60), minute: minutes % 60 };
};

// 時間が重なる番組は横に並べる。重なりがつながる範囲ごとに列数を決める。
export interface Placed<T> { program: T; start: number; length: number; lane: number; lanes: number }

export function place<T extends { start: number; end: number; pid: number | string }>(programs: T[], origin: number): Placed<T>[] {
  const minute = (ms: number) => Math.min(Math.max(Math.round((ms - origin) / 60000), 0), MINUTES);
  const items = [...programs].sort((a, b) => a.start - b.start || Number(a.pid) - Number(b.pid) || 0).map((program) => {
    const start = Math.min(minute(program.start), MINUTES - MIN_LENGTH);
    return { program, start, length: Math.max(minute(program.end) - start, MIN_LENGTH), lane: 0, lanes: 1 };
  });
  let cluster: Placed<T>[] = [];
  let ends: number[] = [];
  const finish = () => {
    for (const item of cluster) item.lanes = ends.length;
    cluster = [];
    ends = [];
  };
  for (const item of items) {
    if (ends.length && item.start >= Math.max(...ends)) finish();
    const free = ends.findIndex((end) => end <= item.start);
    item.lane = free < 0 ? ends.length : free;
    ends[item.lane] = item.start + item.length;
    cluster.push(item);
  }
  finish();
  return items;
}

// 本家の st_offset (秒)。開始時刻には反映済みなので、ずれた量だけを示す。
export const delay = (seconds?: number | null) => {
  const minutes = Math.round(Math.abs(seconds || 0) / 60);
  return minutes ? `${minutes}分${seconds! > 0 ? "繰り下げ" : "繰り上げ"}` : "";
};

// 本家の解説 (wiki 記法) を、見出しごとの行に分ける。
// 行は { key, value } (「:項目:内容」) か { text }。値は [{ text, url }] で、url は http(s) だけ。
const LINK = /\[\[(.*?)\]\]/g;
export interface Part { text: string; url?: string }

function segments(text: string): Part[] {
  const parts: Part[] = [];
  let last = 0;
  for (const match of text.matchAll(LINK)) {
    if (match.index > last) parts.push({ text: text.slice(last, match.index) });
    const link = /^(.*?)\s*(\b[a-z][a-z0-9+.-]*:\/\/\S+)$/i.exec(match[1]);
    const url = link && /^https?:/i.test(link[2]) ? link[2] : undefined;
    parts.push({ text: link ? link[1] || link[2] : match[1], url });
    last = match.index + match[0].length;
  }
  if (last < text.length) parts.push({ text: text.slice(last) });
  return parts;
}

// 放送局ごとのコメント。先頭の「!」は本家の強調の印なので外し、URL はリンクにする。
const URL_TEXT = /(https?:\/\/[^\s<>"]+)/;
export const noteParts = (comment?: string | null): Part[] => segments((comment ?? "").replace(/^!+\s*/, "")).flatMap((part): Part[] => (part.url ? [part]
  : part.text.split(URL_TEXT).map((text, i) => (i % 2 ? { text, url: text } : { text })).filter((p) => p.text)));
// URL がそのまま書かれたリンクは、長くて読みにくいので行き先の名前で出す。名前の付いたリンクはそのまま。
const SITES: Record<string, string> = {
  "abema.tv": "ABEMA", "youtube.com": "YouTube", "youtu.be": "YouTube", "x.com": "X", "twitter.com": "X",
  "prtimes.jp": "PR TIMES", "nicovideo.jp": "ニコニコ", "live.nicovideo.jp": "ニコニコ生放送", "ch.nicovideo.jp": "ニコニコチャンネル",
};
export function linkLabel({ text, url }: Part): string {
  if (!url || text !== url) return text;
  try {
    const host = new URL(url).hostname.replace(/^www\./, "");
    return `${SITES[host] ?? host} ↗`;
  } catch {
    return text;
  }
}
// 番組表の枠には、URL を除いた文だけを出す。
export const noteText = (comment?: string | null) => noteParts(comment).map((p) => (p.url && p.url === p.text ? "" : p.text)).join("").trim();

export interface Line { key?: string; value?: Part[]; heading?: string; text?: Part[] }
export interface Section { title: string; lines: Line[] }

export function parseComment(comment?: string | null): Section[] {
  const sections: Section[] = [{ title: "", lines: [] }];
  for (const raw of (comment ?? "").split(/\r?\n/)) {
    const line = raw.trim();
    if (!line) continue;
    const current = sections[sections.length - 1];
    if (/^\*(?!\*)/.test(line)) sections.push({ title: line.slice(1).trim(), lines: [] });
    else if (line.startsWith("**")) current.lines.push({ heading: line.replace(/^\*+/, "").trim() });
    else {
      const pair = /^:([^:]*):(.*)$/.exec(line);
      current.lines.push(pair ? { key: pair[1].trim(), value: segments(pair[2].trim()) }
        : { text: segments(line.replace(/^-+/, "・")) });
    }
  }
  return sections.filter((section) => section.lines.length);
}
