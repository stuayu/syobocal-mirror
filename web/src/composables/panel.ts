import { shallowRef } from 'vue';
import type { Selection } from '../lib/types';

/** 右側の詳細に出している内容。 */
export const selection = shallowRef<Selection | null>(null);

export const close = () => (selection.value = null);

/** 左クリックだけを詳細の表示にする。別タブで開く操作はそのまま通す。 */
export function open(event: MouseEvent, value: Selection) {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  selection.value = value;
}
