import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      name: 'home',
      component: () => import('../pages/HomePage.vue'),
    },
    {
      path: '/replays',
      name: 'replays',
      component: () => import('../pages/ReplaysPage.vue'),
      meta: { hidePlayer: true },
    },
  ],
})

export default router
