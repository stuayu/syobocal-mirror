export interface Master {
  updated_at: string | null;
  areas: [string, string][];
  categories: { id: string; name: string; ch_ids: number[] }[];
  channels: { id: number; name: string; ch_gid: number | null; number: number | null; logo: string | null }[];
  stations: StationEntry[];
}

export interface StationEntry {
  id: number;
  ch_id: number | null;
  affiliation: string | null;
  name: string;
  number: number | null;
  logo: string | null;
  area: string | null;
}

/** 放送表の列や行に出す局。本家に局の無い地方局の id は `s{局 ID}`。 */
export interface ChannelInfo {
  id: number | string;
  name: string;
  number: number | null;
  logo: string | null;
}

export interface ApiProgram {
  pid: number | string;
  tid: number;
  title: string | null;
  ch_id: number;
  start: string;
  end: string;
  count: number | null;
  subtitle: string | null;
  comment: string;
  flag: number | null;
  offset: number;
  cat: number | null;
  relay?: string;
  /** サブタイトルを番組名にした放送 (本家の「^」)。 */
  special?: boolean;
}

export interface Program extends Omit<ApiProgram, 'start' | 'end' | 'ch_id'> {
  ch_id: number | string;
  start: number;
  end: number;
  relayed?: boolean;
  annict?: boolean;
  epg?: boolean;
  /** 同じ放送を流す地方局の名前 (「すべて」の画面)。 */
  locals?: string[];
}

export interface Slot extends Omit<Program, 'ch_id' | 'count' | 'subtitle' | 'comment'> {
  station: number;
}

export interface TitleDetail {
  tid: number;
  title: string;
  yomi: string;
  en: string;
  category: number | null;
  first_year: number | null;
  first_month: number | null;
  first_end_year: number | null;
  first_end_month: number | null;
  first_channel: string;
  comment: string;
  subtitles: { count: number; subtitle: string }[];
  annict_id: number | null;
  short_title: string;
  keywords: string;
  rank: number | null;
  related: { tid: number; title: string; first_year: number | null; first_month: number | null }[];
}

export interface ChannelList {
  groups: { ch_gid: number; name: string }[];
  channels: { ch_id: number; ch_gid: number | null; number: number | null; name: string; url: string; source: string }[];
}

/** 詳細パネルに出す内容。start が無いのは作品だけを指すとき。 */
export interface Selection {
  key: string;
  tid: number;
  title: string;
  channel: string;
  count?: number | null;
  sub: string;
  note: string;
  flag: number;
  time: string;
  start?: number;
  end?: number;
  offset?: number;
  relayed?: string;
  annict?: boolean;
  epg?: boolean;
}
