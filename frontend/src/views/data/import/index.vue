<!-- 数据导入：上传 MySQL 备份，预览后导入系统配置 / 应用软件 / 卡密 -->
<template>
  <div class="art-full-height" style="overflow-y: auto">
    <ElCard shadow="never">
      <template #header><span class="font-medium">导入 SQL 数据</span></template>
      <p class="text-sm text-g-600 mb-3">
        上传 MySQL 备份文件（.sql），可导入 <b>系统配置</b>、<b>应用软件</b>、<b>卡密</b>。支持单独勾选某一类数据，预览确认后再执行导入。
      </p>

      <div
        class="drop-zone"
        :class="{ 'is-dragging': dragging }"
        @click="pickFile"
        @dragover.prevent="dragging = true"
        @dragleave.prevent="dragging = false"
        @drop.prevent="onDrop"
      >
        <template v-if="file">
          <ArtSvgIcon icon="ri:file-code-line" class="text-3xl text-theme" />
          <div class="mt-2 font-medium">{{ file.name }}</div>
          <div class="text-xs text-g-500 mt-1">{{ formatSize(file.size) }}，点击可重新选择</div>
        </template>
        <template v-else>
          <div class="font-medium">将 SQL 文件拖到此处，或点击选择</div>
          <div class="text-xs text-g-500 mt-1">参考格式：phpMyAdmin / mysqldump 导出的 fa_config、fa_category、fa_kami</div>
        </template>
      </div>
      <input ref="fileInput" type="file" accept=".sql" class="hidden" @change="onPicked" />

      <ElButton class="mt-4" type="primary" :disabled="!file" :loading="parsing" @click="handlePreview" v-ripple>
        {{ parsing ? (uploadPercent < 100 ? `上传中 ${uploadPercent}%` : '解析中...') : '解析并预览' }}
      </ElButton>
    </ElCard>

    <!-- 预览 -->
    <ElCard v-if="preview" shadow="never" class="mt-4">
      <template #header>
        <div class="flex items-center justify-between">
          <span class="font-medium">解析结果：{{ preview.filename }}</span>
          <span class="text-xs text-g-500">解析结果保留 30 分钟</span>
        </div>
      </template>

      <ElAlert v-if="!foundKinds.length" type="warning" :closable="false" show-icon class="mb-3"
        title="备份中没有找到 config / category / kami 表的数据" />

      <div v-for="k in preview.kinds" :key="k.kind" class="kind-block">
        <div class="flex flex-wrap items-center gap-3">
          <ElCheckbox v-model="selected[k.kind]" :disabled="!k.found">
            <span class="font-medium">{{ k.label }}</span>
          </ElCheckbox>
          <template v-if="k.found">
            <ElTag size="small" type="info">{{ k.table }} → {{ k.target }}</ElTag>
            <span class="text-sm">共 {{ k.count }} 条</span>
            <ElTag size="small" type="success">新增 {{ k.new }}</ElTag>
            <ElTag size="small" :type="k.kind === 'config' ? 'warning' : 'info'">
              {{ k.kind === 'config' ? '同名' : '重复' }} {{ k.exist }}
            </ElTag>
            <ElTag v-if="k.skip" size="small" type="info">跳过 {{ k.skip }}</ElTag>
          </template>
          <span v-else class="text-sm text-g-400">备份中未找到</span>
        </div>

        <div v-if="k.found && selected[k.kind]" class="mt-2 ml-6 text-sm">
          <template v-if="k.kind === 'config'">
            <ElRadioGroup v-model="configOverwrite" size="small">
              <ElRadio :value="true">同名配置用备份中的值覆盖</ElRadio>
              <ElRadio :value="false">同名配置保留当前值</ElRadio>
            </ElRadioGroup>
            <div class="text-xs text-g-400 mt-1">admin_path、go_project_name 与当前部署相关，始终不覆盖</div>
          </template>
          <ElRadioGroup v-else v-model="modes[k.kind]" size="small">
            <ElRadio value="append">追加导入（重复的{{ k.kind === 'kami' ? '卡密' : '应用' }}跳过）</ElRadio>
            <ElRadio value="replace">
              <span class="text-danger">清空现有{{ k.label }}后导入</span>
            </ElRadio>
          </ElRadioGroup>
        </div>

        <ElAlert v-for="(e, i) in k.errors || []" :key="i" :title="e" type="warning" :closable="false" class="mt-2" />

        <ElCollapse v-if="k.found && k.sample?.length" class="mt-2">
          <ElCollapseItem :title="`预览前 ${k.sample.length} 条`">
            <ElTable :data="k.sample" size="small" max-height="300" border>
              <ElTableColumn
                v-for="col in sampleColumns(k)"
                :key="col"
                :prop="col"
                :label="col"
                min-width="120"
                show-overflow-tooltip
              />
            </ElTable>
          </ElCollapseItem>
        </ElCollapse>
      </div>

      <div v-if="preview.ignored.length" class="text-xs text-g-400 mt-3">
        已忽略的表：{{ preview.ignored.map((t) => `${t.table}(${t.rows})`).join('、') }}
      </div>

      <div class="flex justify-end gap-2 mt-4">
        <ElButton @click="reset">取消</ElButton>
        <ElButton type="primary" :disabled="!selectedKinds.length" :loading="importing" @click="handleImport" v-ripple>
          导入选中数据
        </ElButton>
      </div>
    </ElCard>

    <!-- 导入结果 -->
    <ElCard v-if="results.length" shadow="never" class="mt-4">
      <template #header><span class="font-medium">导入结果</span></template>
      <ElTable :data="results" size="small" border>
        <ElTableColumn prop="label" label="数据类型" width="120" />
        <ElTableColumn prop="inserted" label="新增" width="90" />
        <ElTableColumn prop="updated" label="更新" width="90" />
        <ElTableColumn prop="skipped" label="跳过" width="90" />
        <ElTableColumn prop="failed" label="失败" width="90">
          <template #default="{ row }">
            <span :class="{ 'text-danger': row.failed }">{{ row.failed }}</span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="说明" min-width="260">
          <template #default="{ row }">
            <div v-for="(e, i) in row.errors" :key="i" class="text-xs text-danger break-all">{{ e }}</div>
            <span v-if="!row.errors?.length" class="text-xs text-g-400">-</span>
          </template>
        </ElTableColumn>
      </ElTable>
    </ElCard>
  </div>
</template>

<script setup lang="ts">
  import { previewSqlImport, runSqlImport, type ImportPreview, type ImportKind, type ImportResult } from '@/api/data'
  import { ElMessageBox } from 'element-plus'

  defineOptions({ name: 'DataImport' })

  const fileInput = ref<HTMLInputElement>()
  const file = ref<File | null>(null)
  const dragging = ref(false)
  const parsing = ref(false)
  const uploadPercent = ref(0)
  const importing = ref(false)
  const preview = ref<ImportPreview | null>(null)
  const results = ref<ImportResult[]>([])

  const selected = reactive<Record<string, boolean>>({ config: false, category: false, kami: false })
  const modes = reactive<Record<string, string>>({ category: 'append', kami: 'append' })
  const configOverwrite = ref(true)

  const foundKinds = computed(() => preview.value?.kinds.filter((k) => k.found) || [])
  const selectedKinds = computed(() => foundKinds.value.filter((k) => selected[k.kind]).map((k) => k.kind))

  function pickFile() {
    fileInput.value?.click()
  }

  function setFile(f?: File | null) {
    if (!f) return
    if (!f.name.toLowerCase().endsWith('.sql')) {
      ElMessage.warning('仅支持 .sql 格式的 MySQL 备份文件')
      return
    }
    file.value = f
    preview.value = null
    results.value = []
  }

  function onPicked(e: Event) {
    const input = e.target as HTMLInputElement
    setFile(input.files?.[0])
    input.value = ''
  }

  function onDrop(e: DragEvent) {
    dragging.value = false
    setFile(e.dataTransfer?.files?.[0])
  }

  async function handlePreview() {
    if (!file.value) return
    parsing.value = true
    uploadPercent.value = 0
    results.value = []
    try {
      const res = await previewSqlImport(file.value, (p) => (uploadPercent.value = p))
      preview.value = res
      res.kinds.forEach((k) => (selected[k.kind] = k.found))
      modes.category = 'append'
      modes.kami = 'append'
      configOverwrite.value = true
    } finally {
      parsing.value = false
    }
  }

  function sampleColumns(k: ImportKind) {
    const cols = k.columns || []
    // 字段太多时只展示前 12 列
    return cols.slice(0, 12)
  }

  async function handleImport() {
    if (!preview.value) return
    const replaceKinds = selectedKinds.value.filter((k) => k !== 'config' && modes[k] === 'replace')
    const labels = foundKinds.value.filter((k) => selectedKinds.value.includes(k.kind)).map((k) => k.label)
    let msg = `确定导入：${labels.join('、')}？`
    if (replaceKinds.length) {
      const names = foundKinds.value.filter((k) => replaceKinds.includes(k.kind)).map((k) => k.label)
      msg += `\n注意：将先清空现有的 ${names.join('、')}，此操作不可恢复，建议先备份数据库。`
    }
    await ElMessageBox.confirm(msg, '导入确认', { type: replaceKinds.length ? 'warning' : 'info' })
    importing.value = true
    try {
      results.value = await runSqlImport({
        token: preview.value.token,
        kinds: selectedKinds.value,
        modes: { ...modes },
        config_overwrite: configOverwrite.value
      })
      ElMessage.success('导入完成')
      preview.value = null
    } finally {
      importing.value = false
    }
  }

  function reset() {
    preview.value = null
    file.value = null
  }

  function formatSize(n: number) {
    if (n < 1024) return `${n} B`
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
    return `${(n / 1024 / 1024).toFixed(1)} MB`
  }
</script>

<style scoped>
  .drop-zone {
    border: 1px dashed var(--el-border-color);
    border-radius: 8px;
    padding: 36px 16px;
    text-align: center;
    cursor: pointer;
    transition: all 0.2s;
    display: flex;
    flex-direction: column;
    align-items: center;
  }
  .drop-zone:hover,
  .drop-zone.is-dragging {
    border-color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
  }
  .kind-block {
    padding: 12px 0;
    border-bottom: 1px solid var(--el-border-color-lighter);
  }
  .kind-block:last-of-type {
    border-bottom: none;
  }
</style>
