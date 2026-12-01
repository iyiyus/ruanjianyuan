<!-- 资源库管理：本地文件浏览、上传、新建文件夹、删除、全站图片库 -->
<template>
  <div class="art-full-height">
    <ElCard
      shadow="never"
      class="res-card"
      :class="{ 'is-dragging': dragging }"
      @dragover.prevent="onDragOver"
      @dragleave.prevent="dragging = false"
      @drop.prevent="onDrop"
    >
      <!-- 工具栏 -->
      <div class="flex flex-wrap items-center justify-between gap-2">
        <ElRadioGroup v-model="activeTab" size="small" @change="onTabChange">
          <ElRadioButton v-for="r in roots" :key="r.key" :value="r.key">{{ r.name }}</ElRadioButton>
          <ElRadioButton value="images">全站图片库</ElRadioButton>
        </ElRadioGroup>

        <div class="flex flex-wrap items-center gap-2">
          <template v-if="!isImageTab">
            <ElButton size="small" :disabled="!currentPath" @click="goUp">上级</ElButton>
            <ElButton size="small" type="primary" :disabled="readonly" :loading="uploading" @click="pickFiles">
              {{ uploading ? `上传中 ${uploadPercent}%` : '上传' }}
            </ElButton>
            <ElButton size="small" type="primary" plain :disabled="readonly" @click="handleMkdir">新建文件夹</ElButton>
          </template>
          <ElButton size="small" type="danger" plain :disabled="!deletableSelected.length" @click="handleDeleteSelected">
            删除选中{{ deletableSelected.length ? ` (${deletableSelected.length})` : '' }}
          </ElButton>
          <ElButton v-if="currentRoot?.clearable && !isImageTab" size="small" type="danger" @click="handleClear">
            一键清理
          </ElButton>
          <ElRadioGroup v-model="viewMode" size="small">
            <ElRadioButton value="grid">网格</ElRadioButton>
            <ElRadioButton value="list">列表</ElRadioButton>
          </ElRadioGroup>
          <ElButton size="small" :loading="loading" @click="refresh">刷新</ElButton>
        </div>
      </div>

      <!-- 当前位置 -->
      <div class="flex flex-wrap items-center justify-between gap-2 mt-3 text-sm">
        <div class="flex items-center gap-1 min-w-0">
          <span class="text-g-500 flex-shrink-0">当前位置：</span>
          <template v-if="isImageTab">
            <span>全站图片库</span>
            <span class="text-g-400 ml-2">共 {{ imageTotal }} 张</span>
          </template>
          <ElBreadcrumb v-else separator="/">
            <ElBreadcrumbItem>
              <a class="crumb" @click="openDir('')">{{ currentRoot?.name }}</a>
            </ElBreadcrumbItem>
            <ElBreadcrumbItem v-for="c in crumbs" :key="c.path">
              <a class="crumb" @click="openDir(c.path)">{{ c.name }}</a>
            </ElBreadcrumbItem>
          </ElBreadcrumb>
          <ElTag v-if="readonly && !isImageTab" size="small" type="info" class="ml-2">只读</ElTag>
        </div>
        <div class="flex items-center gap-3">
          <ElInput
            v-if="isImageTab"
            v-model="imageKeyword"
            size="small"
            clearable
            placeholder="按文件名搜索"
            style="width: 180px"
            @keyup.enter="loadImages(1)"
            @clear="loadImages(1)"
          />
          <ElCheckbox v-if="items.length" :model-value="allChecked" :indeterminate="someChecked" @change="toggleAll">
            全选
          </ElCheckbox>
          <span class="text-xs text-g-400 break-all">{{ absPath }}</span>
        </div>
      </div>

      <!-- 内容 -->
      <div v-loading="loading" class="res-body">
        <ElEmpty v-if="!loading && !items.length" :description="isImageTab ? '暂无图片' : '空文件夹，可拖拽文件到此处上传'" />

        <!-- 网格 -->
        <div v-else-if="viewMode === 'grid'" class="res-grid">
          <div
            v-for="it in items"
            :key="it.path"
            class="res-item"
            :class="{ 'is-checked': isChecked(it) }"
            @click="toggleCheck(it)"
            @dblclick="openItem(it)"
          >
            <ElCheckbox
              class="res-check"
              :model-value="isChecked(it)"
              :disabled="it.readonly"
              @click.stop
              @change="toggleCheck(it)"
            />
            <div class="res-thumb" @click.stop="openItem(it)">
              <img v-if="it.is_image && it.url" :src="it.url" loading="lazy" alt="" />
              <ArtSvgIcon v-else :icon="iconOf(it)" class="res-icon" :class="{ 'text-warning': it.is_dir }" />
            </div>
            <div class="res-name" :title="it.path">{{ it.name }}</div>
            <div class="res-meta">{{ it.is_dir ? '文件夹' : formatSize(it.size) }}</div>
            <div class="res-actions" @click.stop>
              <ElButton v-if="it.url" link size="small" @click="copyUrl(it)">链接</ElButton>
              <ElButton v-if="!it.readonly" link size="small" type="danger" @click="handleDelete([it])">删除</ElButton>
            </div>
          </div>
        </div>

        <!-- 列表 -->
        <ElTable v-else :data="items" size="small" row-key="path" @row-dblclick="openItem">
          <ElTableColumn width="44">
            <template #default="{ row }">
              <ElCheckbox :model-value="isChecked(row)" :disabled="row.readonly" @change="toggleCheck(row)" />
            </template>
          </ElTableColumn>
          <ElTableColumn label="名称" min-width="260">
            <template #default="{ row }">
              <div class="flex items-center gap-2 cursor-pointer" @click="openItem(row)">
                <img v-if="row.is_image && row.url" :src="row.url" class="list-thumb" loading="lazy" alt="" />
                <ArtSvgIcon v-else :icon="iconOf(row)" class="text-xl" :class="{ 'text-warning': row.is_dir }" />
                <span class="truncate">{{ isImageTab ? row.path : row.name }}</span>
                <ElTag v-if="row.readonly" size="small" type="info">只读</ElTag>
              </div>
            </template>
          </ElTableColumn>
          <ElTableColumn label="大小" width="110">
            <template #default="{ row }">{{ row.is_dir ? '-' : formatSize(row.size) }}</template>
          </ElTableColumn>
          <ElTableColumn label="修改时间" width="170">
            <template #default="{ row }">{{ formatTime(row.mod_time) }}</template>
          </ElTableColumn>
          <ElTableColumn label="操作" width="150" fixed="right">
            <template #default="{ row }">
              <ElButton v-if="row.url" link size="small" @click="copyUrl(row)">链接</ElButton>
              <ElButton v-if="row.url" link size="small" @click="download(row)">下载</ElButton>
              <ElButton v-if="!row.readonly" link size="small" type="danger" @click="handleDelete([row])">删除</ElButton>
            </template>
          </ElTableColumn>
        </ElTable>
      </div>

      <div v-if="isImageTab && imageTotal > imageSize" class="flex justify-end mt-3">
        <ElPagination
          :current-page="imagePage"
          :page-size="imageSize"
          :total="imageTotal"
          layout="total, prev, pager, next"
          background
          @current-change="loadImages"
        />
      </div>
      <div v-else-if="!isImageTab && items.length" class="text-xs text-g-400 mt-3">
        {{ folderCount }} 个文件夹，{{ fileCount }} 个文件，共 {{ formatSize(totalSize) }}
      </div>

      <input ref="fileInput" type="file" multiple class="hidden" @change="onFilePicked" />
    </ElCard>

    <ElImageViewer
      v-if="previewVisible"
      :url-list="previewList"
      :initial-index="previewIndex"
      hide-on-click-modal
      @close="previewVisible = false"
    />
  </div>
</template>

<script setup lang="ts">
  import {
    fetchFileRoots,
    fetchFileList,
    fetchImageLibrary,
    uploadFiles,
    createFolder,
    deleteFiles,
    clearFileRoot,
    type FileRoot,
    type FileItem
  } from '@/api/files'
  import { ElMessageBox } from 'element-plus'
  import { useClipboard } from '@vueuse/core'

  defineOptions({ name: 'ResourceLibrary' })

  const { copy } = useClipboard()

  const roots = ref<FileRoot[]>([])
  const activeTab = ref('uploads')
  const viewMode = ref<'grid' | 'list'>((localStorage.getItem('resViewMode') as any) || 'grid')
  watch(viewMode, (v) => localStorage.setItem('resViewMode', v))

  const loading = ref(false)
  const items = ref<FileItem[]>([])
  const currentPath = ref('')
  const parentPath = ref('')
  const absPath = ref('')
  const readonly = ref(false)
  const totalSize = ref(0)
  const checked = ref<Set<string>>(new Set())

  const imagePage = ref(1)
  const imageSize = 60
  const imageTotal = ref(0)
  const imageKeyword = ref('')

  const isImageTab = computed(() => activeTab.value === 'images')
  // 全站图片库的文件都在上传目录下，删除时按上传目录处理
  const currentRoot = computed(() =>
    roots.value.find((r) => r.key === (isImageTab.value ? 'uploads' : activeTab.value))
  )
  const crumbs = computed(() => {
    if (!currentPath.value) return []
    const parts = currentPath.value.split('/')
    return parts.map((name, i) => ({ name, path: parts.slice(0, i + 1).join('/') }))
  })
  const folderCount = computed(() => items.value.filter((i) => i.is_dir).length)
  const fileCount = computed(() => items.value.length - folderCount.value)

  const selectableItems = computed(() => items.value.filter((i) => !i.readonly))
  const deletableSelected = computed(() => selectableItems.value.filter((i) => checked.value.has(i.path)))
  const allChecked = computed(
    () => selectableItems.value.length > 0 && deletableSelected.value.length === selectableItems.value.length
  )
  const someChecked = computed(() => deletableSelected.value.length > 0 && !allChecked.value)

  function isChecked(it: FileItem) {
    return checked.value.has(it.path)
  }
  function toggleCheck(it: FileItem) {
    if (it.readonly) return
    const s = new Set(checked.value)
    s.has(it.path) ? s.delete(it.path) : s.add(it.path)
    checked.value = s
  }
  function toggleAll() {
    checked.value = allChecked.value ? new Set() : new Set(selectableItems.value.map((i) => i.path))
  }

  /* ---------- 加载 ---------- */
  async function openDir(path: string) {
    if (isImageTab.value) return
    loading.value = true
    try {
      const res = await fetchFileList(activeTab.value, path)
      items.value = res.items || []
      currentPath.value = res.path
      parentPath.value = res.parent
      absPath.value = res.abs_path
      readonly.value = res.readonly
      totalSize.value = res.total_size
      checked.value = new Set()
    } finally {
      loading.value = false
    }
  }

  async function loadImages(page = imagePage.value) {
    loading.value = true
    try {
      const res = await fetchImageLibrary({ current: page, size: imageSize, keyword: imageKeyword.value || undefined })
      items.value = res.records || []
      imageTotal.value = res.total || 0
      imagePage.value = page
      absPath.value = currentRoot.value?.abs_path || ''
      readonly.value = false
      checked.value = new Set()
    } finally {
      loading.value = false
    }
  }

  function refresh() {
    isImageTab.value ? loadImages() : openDir(currentPath.value)
  }

  function onTabChange() {
    currentPath.value = ''
    items.value = []
    isImageTab.value ? loadImages(1) : openDir('')
  }

  function goUp() {
    if (currentPath.value) openDir(parentPath.value)
  }

  /* ---------- 打开 / 预览 ---------- */
  const previewVisible = ref(false)
  const previewList = ref<string[]>([])
  const previewIndex = ref(0)

  function openItem(it: FileItem) {
    if (it.is_dir) {
      openDir(it.path)
      return
    }
    if (it.is_image && it.url) {
      const imgs = items.value.filter((i) => i.is_image && i.url)
      previewList.value = imgs.map((i) => i.url)
      previewIndex.value = Math.max(0, imgs.findIndex((i) => i.path === it.path))
      previewVisible.value = true
      return
    }
    if (it.url) window.open(it.url, '_blank')
  }

  function fullUrl(url: string) {
    return /^https?:\/\//i.test(url) ? url : window.location.origin + url
  }

  function copyUrl(it: FileItem) {
    const u = fullUrl(it.url)
    copy(u)
    ElMessage.success('已复制：' + u)
  }

  function download(it: FileItem) {
    const a = document.createElement('a')
    a.href = it.url
    a.download = it.name
    a.click()
  }

  /* ---------- 上传 ---------- */
  const fileInput = ref<HTMLInputElement>()
  const uploading = ref(false)
  const uploadPercent = ref(0)
  const dragging = ref(false)

  function pickFiles() {
    fileInput.value?.click()
  }

  function onFilePicked(e: Event) {
    const input = e.target as HTMLInputElement
    const files = Array.from(input.files || [])
    input.value = ''
    if (files.length) doUpload(files)
  }

  function onDragOver() {
    if (!isImageTab.value && !readonly.value) dragging.value = true
  }

  function onDrop(e: DragEvent) {
    dragging.value = false
    if (isImageTab.value || readonly.value) return
    const files = Array.from(e.dataTransfer?.files || []).filter((f) => f.size > 0 || f.type)
    if (files.length) doUpload(files)
  }

  async function doUpload(files: File[]) {
    if (readonly.value) {
      ElMessage.warning('该目录为只读目录')
      return
    }
    uploading.value = true
    uploadPercent.value = 0
    try {
      await uploadFiles(activeTab.value, currentPath.value, files, (p) => (uploadPercent.value = p))
      openDir(currentPath.value)
    } finally {
      uploading.value = false
    }
  }

  /* ---------- 新建 / 删除 / 清理 ---------- */
  async function handleMkdir() {
    const { value } = await ElMessageBox.prompt('请输入文件夹名称', '新建文件夹', {
      inputPattern: /^[^/\\:*?"<>|]+$/,
      inputErrorMessage: '名称不能包含 / \\ : * ? " < > |'
    })
    await createFolder(activeTab.value, currentPath.value, value.trim())
    ElMessage.success('创建成功')
    openDir(currentPath.value)
  }

  function handleDeleteSelected() {
    handleDelete(deletableSelected.value)
  }

  async function handleDelete(list: FileItem[]) {
    if (!list.length) return
    const hasDir = list.some((i) => i.is_dir)
    const target = list.length === 1 ? `「${list[0].name}」` : `选中的 ${list.length} 项`
    await ElMessageBox.confirm(
      `确定删除${target}吗？${hasDir ? '文件夹内的所有内容会一并删除，' : ''}删除后无法恢复。`,
      '删除确认',
      { type: 'warning' }
    )
    const rootKey = isImageTab.value ? 'uploads' : activeTab.value
    await deleteFiles(rootKey, list.map((i) => i.path))
    refresh()
  }

  async function handleClear() {
    await ElMessageBox.confirm(`确定清空「${currentRoot.value?.name}」下的全部文件吗？`, '一键清理', {
      type: 'warning'
    })
    await clearFileRoot(activeTab.value)
    openDir('')
  }

  /* ---------- 格式化 ---------- */
  const extIcons: Record<string, string> = {
    deb: 'ri:archive-2-line',
    ipa: 'ri:apple-line',
    zip: 'ri:file-zip-line',
    gz: 'ri:file-zip-line',
    zst: 'ri:file-zip-line',
    json: 'ri:braces-line',
    txt: 'ri:file-text-line',
    log: 'ri:file-text-line',
    mobileconfig: 'ri:settings-3-line',
    plist: 'ri:file-code-line',
    mp4: 'ri:film-line',
    mp3: 'ri:music-2-line',
    pdf: 'ri:file-pdf-2-line'
  }

  function iconOf(it: FileItem) {
    if (it.is_dir) return 'ri:folder-3-fill'
    if (it.is_image) return 'ri:image-line'
    return extIcons[it.ext] || 'ri:file-line'
  }

  function formatSize(n: number) {
    if (!n) return '0 B'
    const units = ['B', 'KB', 'MB', 'GB', 'TB']
    let i = 0
    let v = n
    while (v >= 1024 && i < units.length - 1) {
      v /= 1024
      i++
    }
    return `${v.toFixed(i ? 1 : 0)} ${units[i]}`
  }

  function formatTime(t: number) {
    return t ? new Date(t * 1000).toLocaleString('zh-CN') : '-'
  }

  onMounted(async () => {
    roots.value = (await fetchFileRoots()) || []
    if (!roots.value.find((r) => r.key === activeTab.value) && roots.value.length) {
      activeTab.value = roots.value[0].key
    }
    openDir('')
  })
</script>

<style scoped>
  .res-card {
    height: 100%;
    display: flex;
    flex-direction: column;
    transition: border-color 0.2s;
  }
  .res-card :deep(.el-card__body) {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .res-card.is-dragging {
    border: 2px dashed var(--el-color-primary);
  }
  .res-body {
    flex: 1;
    min-height: 240px;
    margin-top: 12px;
    overflow-y: auto;
  }
  .crumb {
    cursor: pointer;
  }
  .crumb:hover {
    color: var(--el-color-primary);
  }
  .res-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(132px, 1fr));
    gap: 12px;
  }
  .res-item {
    position: relative;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
    padding: 8px;
    cursor: pointer;
    user-select: none;
    transition: all 0.2s;
  }
  .res-item:hover {
    border-color: var(--el-color-primary-light-5);
    box-shadow: 0 2px 8px rgb(0 0 0 / 6%);
  }
  .res-item.is-checked {
    border-color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
  }
  .res-check {
    position: absolute;
    top: 2px;
    left: 8px;
    z-index: 1;
  }
  .res-thumb {
    height: 96px;
    border-radius: 6px;
    background: var(--el-fill-color-light);
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
  }
  .res-thumb img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }
  .res-icon {
    font-size: 44px;
    color: var(--el-text-color-secondary);
  }
  .res-name {
    margin-top: 6px;
    font-size: 12px;
    text-align: center;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .res-meta {
    font-size: 11px;
    text-align: center;
    color: var(--el-text-color-secondary);
  }
  .res-actions {
    display: none;
    justify-content: center;
    gap: 4px;
    margin-top: 2px;
  }
  .res-item:hover .res-actions {
    display: flex;
  }
  .list-thumb {
    width: 28px;
    height: 28px;
    object-fit: cover;
    border-radius: 4px;
  }
</style>
