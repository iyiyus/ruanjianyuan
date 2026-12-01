import request from '@/utils/http'

/* ===================== 越狱源（独立模块） ===================== */

export interface JbRepo {
  id: number
  name: string
  slug: string
  url?: string
  description: string
  maintainer: string
  author: string
  icon: string
  banner: string
  tint_color: string
  homepage: string
  suite: string
  codename: string
  architectures: string
  components: string
  version: string
  enabled: number
  weigh: number
  pkg_count: number
  build_time: number
  createtime: number
  updatetime: number
}

export interface JbPackage {
  id: number
  repo_id: number
  repo_name?: string
  package: string
  name: string
  version: string
  architecture: string
  section: string
  maintainer: string
  author: string
  depends: string
  conflicts: string
  provides: string
  replaces: string
  description: string
  depiction: string
  sileo_depiction: string
  tag: string
  icon: string
  banner: string
  homepage: string
  filename: string
  size: number
  installed_size: number
  md5: string
  sha1: string
  sha256: string
  status: string
  featured: number
  weigh: number
  createtime: number
  updatetime: number
  /** 上传 deb 返回的暂存凭证，保存时提交 */
  upload_token?: string
}

export interface JbBuildResult {
  dir: string
  files: string[]
  package_count: number
  skipped_count: number
  warnings: string[] | null
  source_url: string
}

/* ---------- 源 ---------- */
export function fetchJbRepoList(params: any) {
  return request.get<any>({ url: '/api/jb/repos', params })
}
export function fetchCreateJbRepo(params: Partial<JbRepo>) {
  return request.post<any>({ url: '/api/jb/repos', params })
}
export function fetchUpdateJbRepo(id: number, params: Partial<JbRepo>) {
  return request.put<any>({ url: `/api/jb/repos/${id}`, params })
}
export function fetchDeleteJbRepo(id: number) {
  return request.del<any>({ url: `/api/jb/repos/${id}` })
}
export function fetchBuildJbRepo(id: number) {
  return request.post<any>({ url: `/api/jb/repos/${id}/build` })
}
export function fetchBuildAllJbRepos() {
  return request.post<any>({ url: '/api/jb/build-all' })
}
export function fetchJbSummary() {
  return request.get<any>({ url: '/api/jb/summary' })
}

/* ---------- 包 ---------- */
export function fetchJbPackageList(params: any) {
  return request.get<any>({ url: '/api/jb/packages', params })
}
export function fetchJbPackageDetail(id: number) {
  return request.get<any>({ url: `/api/jb/packages/${id}` })
}
export function fetchCreateJbPackage(params: Partial<JbPackage>) {
  return request.post<any>({ url: '/api/jb/packages', params })
}
export function fetchUpdateJbPackage(id: number, params: Partial<JbPackage>) {
  return request.put<any>({ url: `/api/jb/packages/${id}`, params })
}
export function fetchDeleteJbPackage(id: number) {
  return request.del<any>({ url: `/api/jb/packages/${id}` })
}
export function batchDeleteJbPackage(ids: number[]) {
  return request.post<any>({ url: '/api/jb/packages/batch-delete', params: { ids } })
}

/* ---------- deb 上传解析 ---------- */
export function uploadDebFile(repoId: number, file: File) {
  const fd = new FormData()
  fd.append('repo_id', String(repoId))
  fd.append('file', file)
  return request.post<any>({ url: '/api/jb/upload/deb', params: fd })
}
