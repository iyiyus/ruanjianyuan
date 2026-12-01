<template>
  <div class="art-full-height">
    <ArtSearchBar v-model="searchForm" :items="searchItems" @search="handleSearch" @reset="resetSearchParams" />

    <ElCard class="art-table-card" shadow="never">
      <ArtTableHeader v-model:columns="columnChecks" :loading="loading" @refresh="refreshData">
        <template #left>
          <ElButton type="primary" @click="openCreate" v-ripple>新建越狱源</ElButton>
          <ElButton plain :loading="building" @click="handleBuildAll" v-ripple>全部重构</ElButton>
        </template>
      </ArtTableHeader>

      <ArtTable
        :loading="loading"
        :data="data"
        :columns="columns"
        :pagination="pagination"
        @pagination:size-change="handleSizeChange"
        @pagination:current-change="handleCurrentChange"
      />
    </ElCard>

    <ElDialog
      v-model="dialogVisible"
      :title="form.id ? '编辑越狱源' : '新建越狱源'"
      width="720px"
      align-center
      destroy-on-close
    >
      <ElForm :model="form" label-width="96px">
        <ElRow :gutter="16">
          <ElCol :span="12">
            <ElFormItem label="源名称" required>
              <ElInput v-model="form.name" placeholder="如：Yuchen's Repo" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="路径标识">
              <ElInput v-model="form.slug" placeholder="留空自动生成，如 yuchen-repo" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="24">
            <ElFormItem label="描述">
              <ElInput v-model="form.description" type="textarea" :rows="2" placeholder="源的简介" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="维护者">
              <ElInput v-model="form.maintainer" placeholder="Release: Origin" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="作者">
              <ElInput v-model="form.author" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="源图标">
              <div class="flex gap-2 w-full items-center">
                <ElInput v-model="form.icon" placeholder="图标地址，或点右侧上传" />
                <img
                  v-if="form.icon"
                  :src="fullUrl(form.icon)"
                  class="jb-img-preview"
                  @error="onImgError"
                />
                <ElUpload
                  :action="uploadAction"
                  :headers="uploadHeaders"
                  :show-file-list="false"
                  :on-success="(r: any) => handleUploadSuccess(r, 'icon')"
                  :on-error="handleUploadError"
                  :before-upload="(f: any) => beforeImgUpload(f, 'icon')"
                  accept="image/*"
                  style="flex-shrink: 0"
                >
                  <ElButton plain :loading="uploadingField === 'icon'">
                    <el-icon><Upload /></el-icon>
                  </ElButton>
                </ElUpload>
              </div>
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="Sileo 横幅">
              <div class="flex gap-2 w-full items-center">
                <ElInput v-model="form.banner" placeholder="横幅地址，或点右侧上传" />
                <img
                  v-if="form.banner"
                  :src="fullUrl(form.banner)"
                  class="jb-img-preview jb-img-preview--wide"
                  @error="onImgError"
                />
                <ElUpload
                  :action="uploadAction"
                  :headers="uploadHeaders"
                  :show-file-list="false"
                  :on-success="(r: any) => handleUploadSuccess(r, 'banner')"
                  :on-error="handleUploadError"
                  :before-upload="(f: any) => beforeImgUpload(f, 'banner')"
                  accept="image/*"
                  style="flex-shrink: 0"
                >
                  <ElButton plain :loading="uploadingField === 'banner'">
                    <el-icon><Upload /></el-icon>
                  </ElButton>
                </ElUpload>
              </div>
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="主题色">
              <ElColorPicker v-model="form.tint_color" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="首页">
              <ElInput v-model="form.homepage" placeholder="https://..." />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="Suite">
              <ElInput v-model="form.suite" placeholder="stable" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="Codename">
              <ElInput v-model="form.codename" placeholder="ios" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="Components">
              <ElInput v-model="form.components" placeholder="main" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="架构">
              <ElInput v-model="form.architectures" placeholder="iphoneos-arm iphoneos-arm64（空格分隔）" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="版本">
              <ElInput v-model="form.version" placeholder="1.0.0" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="排序">
              <ElInputNumber v-model="form.weigh" :min="0" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="启用">
              <ElSwitch v-model="form.enabled" :active-value="1" :inactive-value="0" />
            </ElFormItem>
          </ElCol>
        </ElRow>
      </ElForm>
      <template #footer>
        <ElButton @click="dialogVisible = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="handleSubmit">保存</ElButton>
      </template>
    </ElDialog>

    <ElDialog v-model="buildVisible" title="构建结果" width="560px" align-center>
      <ElDescriptions :column="1" border size="small">
        <ElDescriptionsItem label="包数量">{{ buildResult?.package_count ?? 0 }}</ElDescriptionsItem>
        <ElDescriptionsItem label="跳过">{{ buildResult?.skipped_count ?? 0 }}</ElDescriptionsItem>
        <ElDescriptionsItem label="源地址">{{ buildResult?.source_url || '-' }}</ElDescriptionsItem>
        <ElDescriptionsItem label="输出目录">{{ buildResult?.dir }}</ElDescriptionsItem>
        <ElDescriptionsItem label="文件">
          <div class="flex flex-wrap gap-1">
            <ElTag v-for="f in buildResult?.files || []" :key="f" size="small">{{ f }}</ElTag>
          </div>
        </ElDescriptionsItem>
        <ElDescriptionsItem v-if="buildResult?.warnings?.length" label="警告">
          <div class="text-xs">
            <div v-for="(w, i) in buildResult?.warnings" :key="i">{{ w }}</div>
          </div>
        </ElDescriptionsItem>
      </ElDescriptions>
      <template #footer>
        <ElButton type="primary" @click="buildVisible = false">知道了</ElButton>
      </template>
    </ElDialog>
  </div>
</template>

<script setup lang="ts">
  import {
    fetchJbRepoList,
    fetchCreateJbRepo,
    fetchUpdateJbRepo,
    fetchDeleteJbRepo,
    fetchBuildJbRepo,
    fetchBuildAllJbRepos
  } from '@/api/jailbreak'
  import { useTable } from '@/hooks/core/useTable'
  import { ElTag, ElMessage, ElMessageBox } from 'element-plus'
  import { Upload } from '@element-plus/icons-vue'
  import ArtButtonTable from '@/components/core/forms/art-button-table/index.vue'
  import { useClipboard } from '@vueuse/core'
  import { useUserStore } from '@/store/modules/user'

  defineOptions({ name: 'JailbreakSources' })

  const { copy } = useClipboard()
  const userStore = useUserStore()

  const uploadAction = '/api/upload'
  const uploadHeaders = computed(() => ({ Authorization: userStore.accessToken }))
  const uploadingField = ref('')

  /** 相对路径补全为完整地址，便于预览本地 /uploads 下的图片 */
  function fullUrl(url: string) {
    if (!url) return ''
    if (/^https?:\/\//i.test(url)) return url
    return url.startsWith('/') ? window.location.origin + url : url
  }

  function onImgError(e: Event) {
    const el = e.target as HTMLImageElement
    el.style.display = 'none'
  }

  function beforeImgUpload(file: File, field: 'icon' | 'banner') {
    if (!file.type.startsWith('image/')) {
      ElMessage.error('只支持图片格式')
      return false
    }
    if (file.size / 1024 / 1024 > 5) {
      ElMessage.error('图片不能超过 5MB')
      return false
    }
    uploadingField.value = field
    return true
  }

  function handleUploadSuccess(res: any, field: 'icon' | 'banner') {
    uploadingField.value = ''
    if (res?.code === 200 && res?.data?.url) {
      form.value[field] = res.data.url
      ElMessage.success(field === 'icon' ? '图标已上传' : '横幅已上传')
      return
    }
    ElMessage.error(res?.msg || '上传失败')
  }

  function handleUploadError() {
    uploadingField.value = ''
    ElMessage.error('上传失败，请检查登录状态或文件大小')
  }

  const searchForm = ref({ name: '' })
  const searchItems = [
    { label: '源名称', key: 'name', type: 'input', props: { placeholder: '搜索源名称' } }
  ]

  const emptyForm = () => ({
    id: 0,
    name: '',
    slug: '',
    description: '',
    maintainer: '',
    author: '',
    icon: '',
    banner: '',
    tint_color: '#0A84FF',
    homepage: '',
    suite: 'stable',
    codename: 'ios',
    architectures: 'iphoneos-arm iphoneos-arm64',
    components: 'main',
    version: '1.0.0',
    enabled: 1,
    weigh: 0
  })
  const form = ref<any>(emptyForm())
  const dialogVisible = ref(false)
  const saving = ref(false)
  const building = ref(false)
  const buildVisible = ref(false)
  const buildResult = ref<any>(null)

  const { columns, columnChecks, data, loading, pagination, getData, searchParams, resetSearchParams, handleSizeChange, handleCurrentChange, refreshData } = useTable({
    core: {
      apiFn: fetchJbRepoList,
      apiParams: { current: 1, size: 20 },
      columnsFactory: () => [
        {
          prop: 'name', label: '源名称', minWidth: 200,
          formatter: (row: any) =>
            h('div', { class: 'flex flex-col' }, [
              h('span', { class: 'font-medium' }, row.name),
              h('span', { class: 'text-xs text-g-500' }, row.slug ? `/${row.slug}/` : '-')
            ])
        },
        {
          prop: 'url', label: '源地址', minWidth: 260,
          formatter: (row: any) =>
            row.url
              ? h(
                  'span',
                  {
                    class: 'cursor-pointer text-theme hover:underline break-all',
                    title: '点击复制',
                    onClick: () => {
                      copy(row.url)
                      ElMessage.success('已复制：' + row.url)
                    }
                  },
                  row.url
                )
              : h('span', { class: 'text-g-400' }, '未构建')
        },
        {
          prop: 'pkg_count', label: '包数', width: 80,
          formatter: (row: any) => h(ElTag, { type: row.pkg_count > 0 ? 'success' : 'info' }, () => String(row.pkg_count || 0))
        },
        {
          prop: 'enabled', label: '状态', width: 90,
          formatter: (row: any) =>
            h(ElTag, { type: row.enabled === 1 ? 'success' : 'danger' }, () => (row.enabled === 1 ? '已启用' : '已停用'))
        },
        {
          prop: 'build_time', label: '最近构建', width: 170,
          formatter: (row: any) => (row.build_time ? new Date(row.build_time * 1000).toLocaleString('zh-CN') : '-')
        },
        { prop: 'weigh', label: '排序', width: 80 },
        {
          prop: 'operation', label: '操作', width: 190, fixed: 'right',
          formatter: (row: any) =>
            h('div', { class: 'flex gap-2' }, [
              h(ArtButtonTable, { type: 'edit', onClick: () => openEdit(row) }),
              h(ArtButtonTable, { type: 'view', icon: 'ri:refresh-line', onClick: () => handleBuild(row) }),
              h(ArtButtonTable, { type: 'delete', onClick: () => handleDelete(row) })
            ])
        }
      ]
    }
  })

  function handleSearch(params: Record<string, any>) {
    Object.assign(searchParams, params)
    getData()
  }

  function openCreate() {
    form.value = emptyForm()
    dialogVisible.value = true
  }

  function openEdit(row: any) {
    form.value = { ...emptyForm(), ...row, tint_color: row.tint_color || '#0A84FF' }
    dialogVisible.value = true
  }

  async function handleSubmit() {
    if (!form.value.name) {
      ElMessage.warning('请填写源名称')
      return
    }
    saving.value = true
    try {
      const payload = { ...form.value }
      delete payload.id
      delete payload.url
      delete payload.pkg_count
      delete payload.build_time
      delete payload.createtime
      delete payload.updatetime
      if (form.value.id) {
        await fetchUpdateJbRepo(form.value.id, payload)
      } else {
        await fetchCreateJbRepo(payload)
      }
      ElMessage.success('保存成功')
      dialogVisible.value = false
      getData()
    } finally {
      saving.value = false
    }
  }

  async function handleBuild(row: any) {
    const res = await fetchBuildJbRepo(row.id)
    buildResult.value = res
    buildVisible.value = true
    getData()
  }

  async function handleBuildAll() {
    building.value = true
    try {
      await fetchBuildAllJbRepos()
      ElMessage.success('全部越狱源已重构')
      getData()
    } finally {
      building.value = false
    }
  }

  function handleDelete(row: any) {
    ElMessageBox.confirm(`确定删除越狱源「${row.name}」吗？其下插件包与仓库文件会一并删除。`, '删除确认', {
      type: 'warning'
    }).then(async () => {
      await fetchDeleteJbRepo(row.id)
      ElMessage.success('删除成功')
      getData()
    })
  }
</script>

<style scoped lang="scss">
  .jb-img-preview {
    width: 40px;
    height: 40px;
    object-fit: cover;
    border-radius: 8px;
    border: 1px solid var(--el-border-color);
    flex-shrink: 0;
    background: var(--el-fill-color-light);
  }

  .jb-img-preview--wide {
    width: 88px;
    height: 40px;
  }
</style>
