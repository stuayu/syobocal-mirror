import { onUnmounted, shallowRef, watchEffect } from 'vue';

/** 30 秒ごとに進む現在時刻。放送中の印や現在時刻の線に使う。 */
export const now = shallowRef(Date.now());
setInterval(() => (now.value = Date.now()), 30000);

export function useTitle(title: () => string | undefined) {
  watchEffect(() => {
    const text = title();
    document.title = text ? `${text} | 番組暦` : '番組暦';
  });
}

export function useBodyClass(name: () => string) {
  let added = '';
  watchEffect(() => {
    if (added) document.body.classList.remove(added);
    added = name();
    if (added) document.body.classList.add(added);
  });
  onUnmounted(() => added && document.body.classList.remove(added));
}
