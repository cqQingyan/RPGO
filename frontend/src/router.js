import { createRouter, createWebHistory } from 'vue-router';
import HomeView from './views/HomeView.vue';
import UserView from './views/UserView.vue';
import AdminView from './views/AdminView.vue';
import RoomView from './views/RoomView.vue';
export const router = createRouter({
    history: createWebHistory(),
    routes: [
        { path: '/', component: HomeView },
        { path: '/user', component: UserView },
        { path: '/admin', component: AdminView },
        { path: '/room/:id', component: RoomView, props: true },
    ],
});
