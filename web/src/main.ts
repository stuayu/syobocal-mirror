import { createApp } from 'vue';
import { createRouter, createWebHistory } from 'vue-router';
import App from './App.vue';
import AboutView from './views/AboutView.vue';
import ChannelView from './views/ChannelView.vue';
import ChannelsView from './views/ChannelsView.vue';
import NotFoundView from './views/NotFoundView.vue';
import ScheduleView from './views/ScheduleView.vue';
import TitleView from './views/TitleView.vue';
import TitlesView from './views/TitlesView.vue';
import './style.css';

const date = ':date(\\d{4}-\\d\\d-\\d\\d)';
const area = ':area([a-z_]+)';
const schedule = (path: string, view: string) => ({ path, component: ScheduleView, meta: { view } });

const router = createRouter({
  history: createWebHistory(),
  routes: [
    schedule('/', 'week'),
    schedule(`/week/${date}`, 'week'),
    schedule(`/week/${date}/areas/${area}`, 'week'),
    schedule(`/week/${date}/time`, 'hours'),
    schedule(`/week/${date}/areas/${area}/time`, 'hours'),
    schedule(`/schedule/${date}`, 'grid'),
    schedule(`/schedule/${date}/areas/${area}`, 'grid'),
    schedule(`/schedule/${date}/groups/:group(\\d+)`, 'grid'),
    schedule(`/schedule/${date}/list`, 'list'),
    schedule(`/schedule/${date}/areas/${area}/list`, 'list'),
    schedule(`/schedule/${date}/groups/:group(\\d+)/list`, 'list'),
    { path: '/titles', component: TitlesView },
    { path: '/titles/season/:year(\\d{4})/:season([1-4])', component: TitlesView },
    { path: '/titles/:tid(\\d+)', component: TitleView },
    { path: '/channels', component: ChannelsView },
    { path: `/channels/:id(\\d+)/${date}`, component: ChannelView },
    { path: '/about', component: AboutView },
    { path: '/:rest(.*)*', component: NotFoundView },
  ],
  scrollBehavior: (to, from) => (to.path === from.path ? undefined : { top: 0 }),
});

const root = document.querySelector<HTMLElement>('#root')!;
createApp(App, { defaultArea: root.dataset.defaultArea || undefined }).use(router).mount(root);
