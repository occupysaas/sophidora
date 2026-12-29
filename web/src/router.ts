import { createRouter, createWebHistory, type RouteMeta, type RouteRecordRaw } from 'vue-router'
import NotFoundPage from './pages/NotFoundPage.vue'
import SignInPage from './pages/SignInPage.vue'
import { useSessionStore } from './stores/session'

declare module 'vue-router' {
  interface RouteMeta {
    /** Message key of the page's name, for its heading and the browser tab. */
    title: string
    /** Can be opened without signing in. */
    public?: boolean
    /** Only in the navigation of administrators. */
    administrators?: boolean
  }
}

/** Pages in the navigation, in order. */
export const navigation: (RouteRecordRaw & { meta: RouteMeta })[] = [
  { path: '/', meta: { title: 'nav.home' }, component: () => import('./pages/HomePage.vue') },
  { path: '/spaces', meta: { title: 'nav.spaces' }, component: () => import('./spaces/SpacesPage.vue') },
  { path: '/search', meta: { title: 'search.title' }, component: () => import('./search/SearchPage.vue') },
  { path: '/groups', meta: { title: 'nav.groups', administrators: true }, component: () => import('./groups/GroupsPage.vue') },
  { path: '/templates', meta: { title: 'templates.title', administrators: true }, component: () => import('./templates/TemplatesPage.vue') },
  { path: '/imports', meta: { title: 'imports.title', administrators: true }, component: () => import('./import/ImportsPage.vue') },
  { path: '/imported-people', meta: { title: 'nav.importedPeople', administrators: true }, component: () => import('./import/PeoplePage.vue') },
]

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...navigation,
    { path: '/spaces/:key', meta: { title: 'space.title' }, component: () => import('./spaces/SpacePage.vue') },
    { path: '/spaces/:key/removed', meta: { title: 'removed.title' }, component: () => import('./spaces/RemovedPage.vue') },
    { path: '/spaces/:key/templates', meta: { title: 'templates.title' }, component: () => import('./templates/TemplatesPage.vue') },
    // The addresses of pages in Confluence, which programs write into links.
    { path: '/:wiki(wiki)?/spaces/:key/pages/:id(\\d+)/:title?', redirect: (to) => ({ path: `/pages/${String(to.params.id)}`, query: to.query, hash: to.hash }) },
    { path: '/pages/:id', meta: { title: 'page.page' }, component: () => import('./pages/PagePage.vue') },
    { path: '/notifications', meta: { title: 'notifications.title' }, component: () => import('./notifications/NotificationsPage.vue') },
    { path: '/email/stop/:token', meta: { title: 'email.stop', public: true }, component: () => import('./notifications/StopEmailsPage.vue') },
    { path: '/account', meta: { title: 'account.title' }, component: () => import('./pages/AccountPage.vue') },
    { path: '/sign-in', meta: { title: 'signIn.title', public: true }, component: SignInPage },
    { path: '/:path(.*)*', meta: { title: 'notFound.title' }, component: NotFoundPage },
  ],
  scrollBehavior: (to, from, saved) => saved ?? (to.path === from.path ? false : { top: 0 }),
})

/** The page to open after signing in: the `to` in the address, if it is one of ours. */
export const afterSignIn = (to: unknown) => (typeof to === 'string' && /^\/(?![/\\])/.test(to) ? to : '/')

router.beforeEach(async (to) => {
  const session = useSessionStore()
  if (session.status === 'unknown') await session.load()
  if (session.status === 'signedOut' && !to.meta.public) return { path: '/sign-in', query: to.fullPath === '/' ? {} : { to: to.fullPath } }
  if (session.status === 'signedIn' && to.path === '/sign-in') return afterSignIn(to.query.to)
})
