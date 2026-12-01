import { AppRouteRecord } from '@/types/router'

export const sourceRoutes: AppRouteRecord[] = [
  {
    path: '/source/apps',
    name: 'Apps',
    component: '/source/apps',
    meta: {
      title: 'App管理',
      icon: 'ri:app-store-line',
      keepAlive: true,
      roles: ['R_SUPER', 'R_ADMIN']
    }
  },
  {
    path: '/source/config',
    name: 'SourceConfig',
    component: '/source/config',
    meta: {
      title: '系统配置',
      icon: 'ri:settings-3-line',
      keepAlive: true,
      roles: ['R_SUPER']
    }
  }
]

export const kamiRoutes: AppRouteRecord[] = [
  {
    path: '/kami/list',
    name: 'KamiList',
    component: '/kami/list',
    meta: {
      title: '卡密管理',
      icon: 'ri:key-2-line',
      keepAlive: true,
      roles: ['R_SUPER']
    }
  }
]

export const securityRoutes: AppRouteRecord[] = [
  {
    path: '/security/black',
    name: 'Black',
    component: '/security/black',
    meta: {
      title: 'UDID黑名单',
      icon: 'ri:forbid-line',
      keepAlive: true,
      roles: ['R_SUPER']
    }
  },
  {
    path: '/security/monitor',
    name: 'Monitor',
    component: '/security/monitor',
    meta: {
      title: 'UDID监控',
      icon: 'ri:eye-line',
      keepAlive: true,
      roles: ['R_SUPER']
    }
  }
]

export const apiDocRoute: AppRouteRecord = {
  path: '/api-doc',
  name: 'ApiDoc',
  component: '/api-doc/index',
  meta: {
    title: '接口文档',
    icon: 'ri:file-list-3-line',
    keepAlive: true,
    roles: ['R_SUPER']
  }
}

export const dataToolRoutes: AppRouteRecord[] = [
  {
    path: '/data',
    name: 'DataTools',
    component: '/index/index',
    meta: {
      title: '数据维护',
      icon: 'ri:database-line',
      roles: ['R_SUPER']
    },
    children: [
      {
        path: 'import',
        name: 'DataImport',
        component: '/data/import',
        meta: {
          title: '数据导入',
          icon: 'ri:upload-cloud-2-line',
          keepAlive: true,
          roles: ['R_SUPER']
        }
      },
      {
        path: 'repair',
        name: 'DataRepair',
        component: '/data/repair',
        meta: {
          title: '数据库修复',
          icon: 'ri:tools-line',
          keepAlive: true,
          roles: ['R_SUPER']
        }
      }
    ]
  }
]

export const resourceLibraryRoute: AppRouteRecord = {
  path: '/resource/library',
  name: 'ResourceLibrary',
  component: '/resource/library',
  meta: {
    title: '资源库管理',
    icon: 'ri:folder-open-line',
    keepAlive: true,
    roles: ['R_SUPER']
  }
}

export const importSourceRoute: AppRouteRecord = {
  path: '/import-source',
  name: 'ImportSource',
  component: '/import-source/index',
  meta: {
    title: '软件源搬运',
    icon: 'ri:download-cloud-line',
    keepAlive: true,
    roles: ['R_SUPER']
  }
}
