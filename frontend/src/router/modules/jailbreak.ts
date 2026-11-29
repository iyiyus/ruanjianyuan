import { AppRouteRecord } from '@/types/router'

/**
 * 越狱源管理（独立模块，不与普通软件源混用）
 * 对应后端：/api/jb/*、公开仓库目录 /jb/<slug>/
 */
export const jailbreakRoutes: AppRouteRecord[] = [
  {
    path: '/jailbreak',
    name: 'Jailbreak',
    component: '/index/index',
    meta: {
      title: '越狱源管理',
      icon: 'ri:terminal-box-line',
      keepAlive: false,
      roles: ['R_SUPER', 'R_ADMIN']
    },
    children: [
      {
        path: 'sources',
        name: 'JailbreakSources',
        component: '/jailbreak/sources',
        meta: {
          title: '越狱源',
          icon: 'ri:database-2-line',
          keepAlive: true,
          roles: ['R_SUPER', 'R_ADMIN']
        }
      },
      {
        path: 'packages',
        name: 'JailbreakPackages',
        component: '/jailbreak/packages',
        meta: {
          title: '插件包管理',
          icon: 'ri:archive-2-line',
          keepAlive: true,
          roles: ['R_SUPER', 'R_ADMIN']
        }
      }
    ]
  }
]
