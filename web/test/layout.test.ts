import { expect, test } from 'vitest';
import { addDays, clock, dayOf, delay, label, linkLabel, noteParts, noteText, parseComment, place, range, startOf } from '../src/lib/layout';

const at = (text: string) => Date.parse(`${text}+09:00`);

test("broadcast day starts at 5:00 JST", () => {
  expect(dayOf(at("2026-01-02T04:59:00"))).toEqual("2026-01-01");
  expect(dayOf(at("2026-01-02T05:00:00"))).toEqual("2026-01-02");
  expect(startOf("2026-01-01")).toEqual(at("2026-01-01T05:00:00"));
  expect(clock(at("2026-01-02T01:30:00"), "2026-01-01")).toEqual({ hour: 25, minute: 30 });
  expect(addDays("2026-12-31", 1)).toEqual("2027-01-01");
  expect(label("2026-12-24", "ja-JP")).toMatch(/^12月24日\s*\(木\)$/);
  expect(label("2026-12-24", "en-US")).toEqual("Thu, December 24");
  expect(range(at("2026-12-25T00:56:00"), at("2026-12-25T01:26:00"), "ja-JP")).toMatch(/^2026\/12\/25\(金\) 00:56〜01:26$/);
});

test("overlapping programs share the width and are clipped to the day", () => {
  const from = startOf("2026-01-01");
  const program = (pid: number, a: number, b: number) => ({ pid, start: from + a * 60000, end: from + b * 60000 });
  const items = place([program(1, -30, 30), program(2, 0, 60), program(3, 30, 60), program(4, 60, 90), program(5, 1430, 1500)], from);
  expect(items.map((i) => [i.start, i.length, i.lane, i.lanes])).toEqual([[0, 30, 0, 2], [0, 60, 1, 2], [30, 30, 0, 2], [60, 30, 0, 1], [1430, 10, 0, 1]]);
});

test("comment is split into sections; only http links survive", () => {
  const sections = parseComment("*リンク\r\n-[[公式 https://example.com/a?x=1]]\r\n-[[悪い javascript://x]]\r\n*スタッフ\r\n:監督:山田\r\n**地上波\r\nメモ\r\n*空\r\n");
  expect(sections.map((s) => s.title)).toEqual(["リンク", "スタッフ"]);
  expect(sections[0].lines[0].text).toEqual([{ text: "・" }, { text: "公式", url: "https://example.com/a?x=1" }]);
  expect(sections[0].lines[1].text![1].url).toEqual(undefined);
  expect(sections[1].lines).toEqual([{ key: "監督", value: [{ text: "山田" }] }, { heading: "地上波" }, { text: [{ text: "メモ" }] }]);
});

test("delay is shown in minutes with its direction", () => {
  expect([delay(1500), delay(-1260), delay(0), delay(undefined)]).toEqual(["25分繰り下げ", "21分繰り上げ", "", ""]);
});

test("station comment drops the emphasis mark and links URLs", () => {
  const comment = "!中継延長のため繰り下げ https://example.com/news [[公式 https://example.com/]]";
  expect(noteText(comment)).toEqual("中継延長のため繰り下げ  公式");
  expect(noteParts(comment).filter((p) => p.url).map((p) => p.url)).toEqual(["https://example.com/news", "https://example.com/"]);
  expect(noteText(undefined)).toEqual("");
});

test('そのまま書かれた URL は行き先の名前で出す', () => {
  const show = (text: string) => noteParts(text).map(linkLabel).join('');
  expect(show('https://abema.tv/channels/anime-live/slots/8fr (無料TS1週間)')).toEqual('ABEMA ↗ (無料TS1週間)');
  expect(show('[[公式 https://example.com/]] https://www.example.org/a/b')).toEqual('公式 example.org ↗');
});
