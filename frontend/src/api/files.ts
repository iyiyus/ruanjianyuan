import request from '@/utils/http'

/* ===================== 资源库管理（本地文件） ===================== */

export interface FileRoot {
  key: string
  name: string
  abs_path: string
  readonly: boolean
  clearable: boolean
}

export interface FileItem {
  name: string
  path: string
  is_dir: boolean
  size: number
  mod_time: number
  ext: string
  url: string
  is_image: boolean
  readonly: boolean
}

export interface FileListResult {
  root: string
  path: string
  parent: string
  abs_path: string
  readonly: boolean
  clearable: boolean
  items: FileItem[]
  total_size: number
}

export function fetchFileRoots() {
  return request.get<FileRoot[]>({ url: '/api/files/roots' })
}

export function fetchFileList(root: string, path = '') {
  return request.get<FileListResult>({ url: '/api/files/list', params: { root, path } })
}

export function fetchImageLibrary(params: { current: number; size: number; keyword?: string }) {
  return request.get<any>({ url: '/api/files/images', params })
}

export function uploadFiles(
  root: string,
  path: string,
  files: File[],
  onProgress?: (percent: number) => void
) {
  const fd = new FormData()
  fd.append('root', root)
  fd.append('path', path)
  files.forEach((f) => fd.append('files', f))
  return request.post<any>({
    url: '/api/files/upload',
    params: fd,
    timeout: 0,
    showSuccessMessage: true,
    onUploadProgress: (e: any) => {
      if (onProgress && e.total) onProgress(Math.round((e.loaded / e.total) * 100))
    }
  })
}

export function createFolder(root: string, path: string, name: string) {
  return request.post<any>({ url: '/api/files/mkdir', params: { root, path, name } })
}

export function deleteFiles(root: string, paths: string[]) {
  return request.post<any>({ url: '/api/files/delete', params: { root, paths }, showSuccessMessage: true })
}

export function clearFileRoot(root: string) {
  return request.post<any>({ url: '/api/files/clear', params: { root }, showSuccessMessage: true })
}
