import request from '@/utils/http'

/* ===================== 数据导入 / 数据库修复 ===================== */

export interface ImportKind {
  kind: 'config' | 'category' | 'kami'
  label: string
  target: string
  found: boolean
  table?: string
  count?: number
  columns?: string[]
  sample?: Record<string, string>[]
  new?: number
  exist?: number
  skip?: number
  errors?: string[] | null
}

export interface ImportPreview {
  token: string
  filename: string
  size: number
  kinds: ImportKind[]
  ignored: { table: string; rows: number }[]
}

export interface ImportResult {
  kind: string
  label: string
  inserted: number
  updated: number
  skipped: number
  failed: number
  errors: string[]
}

export function previewSqlImport(file: File, onProgress?: (p: number) => void) {
  const fd = new FormData()
  fd.append('file', file)
  return request.post<ImportPreview>({
    url: '/api/data/import/preview',
    params: fd,
    timeout: 0,
    onUploadProgress: (e: any) => {
      if (onProgress && e.total) onProgress(Math.round((e.loaded / e.total) * 100))
    }
  })
}

export function runSqlImport(params: {
  token: string
  kinds: string[]
  modes: Record<string, string>
  config_overwrite: boolean
}) {
  return request.post<ImportResult[]>({ url: '/api/data/import/run', params, timeout: 0 })
}

export interface SchemaCheck {
  item: string
  status: 'ok' | 'missing' | 'warning'
  desc: string
  fixable: boolean
}

export interface StandardConfig {
  name: string
  group: string
  title: string
  type: string
  value: string
}

export interface RepairScan {
  summary: { standard: number; existing: number; missing: number }
  schema: SchemaCheck[]
  schema_fixes: string[]
  missing_configs: StandardConfig[]
  config_table_ok: boolean
}

export function scanDatabase() {
  return request.get<RepairScan>({ url: '/api/data/repair/scan' })
}

export function repairDatabase(params: { names: string[]; fix_schema: boolean }) {
  return request.post<any>({ url: '/api/data/repair/run', params, timeout: 0 })
}
