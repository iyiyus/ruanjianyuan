<template>
  <div class="art-full-height">
    <ArtSearchBar v-model="searchForm" :items="searchItems" @search="handleSearch" @reset="resetSearchParams" />

    <ElCard class="art-table-card" shadow="never">
      <ArtTableHeader v-model:columns="columnChecks" :loading="loading" @refresh="refreshData">
        <template #left>
          <ElSelect v-model="uploadRepoId" placeholder="上传目标源" class="mr-2" style="width: 180px">
            <ElOption v-for="r in repoOptions" :key="r.id" :label="r.name" :value="r.id" />
          </ElSelect>
          <ElButton type="primary" :loading="uploading" @click="pickFile" v-ripple>上传 deb</ElButton>
          <ElButton plain @click="openCreate" v-ripple>手工新增</ElButton>
          <ElButton v-if="selectedIds.length > 0" type="danger" plain @click="handleBatchDelete" v-ripple>
            删除选中 ({{ selectedIds.length }})
          </ElButton>
          <input ref="fileInput" type="file" accept=".deb" class="hidden" @change="handleFileChange" />
        </template>
      </ArtTableHeader>

      <ArtTable
        :loading="loading"
        :data="data"
        :columns="columns"
        :pagination="pagination"
        @selection-change="handleSelectionChange"
        @pagination:size-change="handleSizeChange"
        @pagination:current-change="handleCurrentChange"
      />
    </ElCard>

    <ElDialog
      v-model="dialogVisible"
      :title="form.id ? '编辑插件包' : '新增插件包'"
      width="760px"
      align-center
      destroy-on-close
    >
      <ElForm :model="form" label-width="100px">
        <ElRow :gutter="16">
          <ElCol :span="12">
            <ElFormItem label="所属源" required>
              <ElSelect v-model="form.repo_id" placeholder="选择越狱源" style="width: 100%">
                <ElOption v-for="r in repoOptions" :key="r.id" :label="r.name" :value="r.id" />
              </ElSelect>
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="包标识" required>
              <ElInput v-model="form.package" placeholder="com.example.tweak" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="显示名称">
              <ElInput v-model="form.name" placeholder="Name:" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="版本" required>
              <ElInput v-model="form.version" placeholder="1.0.0" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="架构">
              <ElInput v-model="form.architecture" placeholder="iphoneos-arm64" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="分类">
              <ElInput v-model="form.section" placeholder="Tweaks" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="标签">
              <ElInput v-model="form.tag" placeholder="Purpose::Extension" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="维护者">
              <ElInput v-model="form.maintainer" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="作者">
              <ElInput v-model="form.author" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="24">
            <ElFormItem label="依赖">
              <ElInput v-model="form.depends" placeholder="mobilesubstrate (>= 0.9.5000)" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="冲突">
              <ElInput v-model="form.conflicts" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="提供">
              <ElInput v-model="form.provides" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="24">
            <ElFormItem label="描述">
              <ElInput v-model="form.description" type="textarea" :rows="3" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="Depiction">
              <ElInput v-model="form.depiction" placeholder="https://..." />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="Sileo 描述">
              <ElInput v-model="form.sileo_depiction" placeholder="https://..." />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="图标">
              <ElInput v-model="form.icon" placeholder="https://.../icon.png" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="首页">
              <ElInput v-model="form.homepage" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="24">
            <ElFormItem label="精选横幅">
              <ElInput v-model="form.banner" placeholder="Sileo 精选横幅图片地址，建议 1280x720；留空用源横幅或图标" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="24">
            <ElFormItem label="deb 文件">
              <ElInput
                v-model="form.filename"
                :disabled="!!form.upload_token"
                placeholder="./debs/xxx.deb，上传 deb 后自动填充"
              />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="大小(字节)">
              <ElInputNumber v-model="form.size" :min="0" style="width: 100%" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="安装大小">
              <ElInputNumber v-model="form.installed_size" :min="0" style="width: 100%" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="8">
            <ElFormItem label="排序">
              <ElInputNumber v-model="form.weigh" :min="0" style="width: 100%" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="状态">
              <ElRadioGroup v-model="form.status">
                <ElRadio value="active">上架</ElRadio>
                <ElRadio value="hidden">隐藏</ElRadio>
              </ElRadioGroup>
            </ElFormItem>
          </ElCol>
          <ElCol :span="12">
            <ElFormItem label="Sileo 精选">
              <ElSwitch v-model="form.featured" :active-value="1" :inactive-value="0" />
            </ElFormItem>
          </ElCol>
          <ElCol :span="24">
            <ElFormItem label="校验值">
              <div class="text-xs text-g-500 break-all">
                <div>MD5: {{ form.md5 || '-' }}</div>
                <div>SHA1: {{ form.sha1 || '-' }}</div>
                <div>SHA256: {{ form.sha256 || '-' }}</div>
              </div>
            </ElFormItem>
          </ElCol>
        </ElRow>
      </ElForm>
      <template #footer>
        <ElButton @click="dialogVisible = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="handleSubmit">保存</ElButton>
      </template>
    </ElDialog>
  </div>
</template>

<script setup lang="ts">
  import {
    fetchJbPackageList,
    fetchJbPackageDetail,
    fetchCreateJbPackage,
    fetchUpdateJbPackage,
    fetchDeleteJbPackage,
    batchDeleteJbPackage,
    uploadDebFile,
    fetchJbRepoList
  } from '@/api/jailbreak'
  import { useTable } from '@/hooks/core/useTable'
  import { ElTag, ElMessageBox } from 'element-plus'
  import ArtButtonTable from '@/components/core/forms/art-button-table/index.vue'

  defineOptions({ name: 'JailbreakPackages' })

  const repoOptions = ref<any[]>([])
  const uploadRepoId = ref<number | undefined>()
  const fileInput = ref<HTMLInputElement>()
  const uploading = ref(false)

  const searchForm = ref({ keyword: '', repo_id: '', status: '' })
  const searchItems = computed(() => [
    { label: '关键字', key: 'keyword', type: 'input', props: { placeholder: '包名 / 名称 / 版本' } },
    {
      label: '所属源',
      key: 'repo_id',
      type: 'select',
      props: {
        placeholder: '全部源',
        options: repoOptions.value.map((r) => ({ label: r.name, value: String(r.id) }))
      }
    },
    {
      label: '状态',
      key: 'status',
      type: 'select',
      props: {
        placeholder: '全部状态',
        options: [
          { label: '上架', value: 'active' },
          { label: '隐藏', value: 'hidden' }
        ]
      }
    }
  ])

  const emptyForm = () => ({
    id: 0,
    repo_id: undefined as number | undefined,
    package: '',
    name: '',
    version: '',
    architecture: 'iphoneos-arm64',
    section: '',
    maintainer: '',
    author: '',
    depends: '',
    conflicts: '',
    provides: '',
    replaces: '',
    description: '',
    depiction: '',
    sileo_depiction: '',
    tag: '',
    icon: '',
    banner: '',
    homepage: '',
    filename: '',
    size: 0,
    installed_size: 0,
    md5: '',
    sha1: '',
    sha256: '',
    status: 'active',
    featured: 0,
    weigh: 0,
    upload_token: ''
  })
  const form = ref<any>(emptyForm())
  const dialogVisible = ref(false)
  const saving = ref(false)
  const selectedIds = ref<number[]>([])

  const { columns, columnChecks, data, loading, pagination, getData, searchParams, resetSearchParams, handleSizeChange, handleCurrentChange, refreshData } = useTable({
    core: {
      apiFn: fetchJbPackageList,
      apiParams: { current: 1, size: 20 },
      columnsFactory: () => [
        { type: 'selection' },
        {
          prop: 'name', label: '插件', minWidth: 220,
          formatter: (row: any) =>
            h('div', { class: 'flex flex-col' }, [
              h('span', { class: 'font-medium' }, row.name || row.package),
              h('span', { class: 'text-xs text-g-500' }, row.package)
            ])
        },
        { prop: 'version', label: '版本', width: 110 },
        { prop: 'architecture', label: '架构', width: 130 },
        { prop: 'repo_name', label: '所属源', width: 140, formatter: (row: any) => row.repo_name || '-' },
        {
          prop: 'size', label: '大小', width: 100,
          formatter: (row: any) => (row.size ? (row.size / 1024).toFixed(0) + ' KB' : '-')
        },
        {
          prop: 'status', label: '状态', width: 90,
          formatter: (row: any) =>
            h(ElTag, { type: row.status === 'active' ? 'success' : 'info' }, () => (row.status === 'active' ? '上架' : '隐藏'))
        },
        {
          prop: 'featured', label: '精选', width: 80,
          formatter: (row: any) => (row.featured === 1 ? h(ElTag, { type: 'warning' }, () => '精选') : h('span', { class: 'text-g-400' }, '-'))
        },
        {
          prop: 'operation', label: '操作', width: 110, fixed: 'right',
          formatter: (row: any) =>
            h('div', { class: 'flex gap-2' }, [
              h(ArtButtonTable, { type: 'edit', onClick: () => openEdit(row) }),
              h(ArtButtonTable, { type: 'delete', onClick: () => handleDelete(row) })
            ])
        }
      ]
    }
  })

  onMounted(async () => {
    const res = await fetchJbRepoList({ current: 1, size: 200 })
    repoOptions.value = res.records || []
    if (repoOptions.value.length && !uploadRepoId.value) {
      uploadRepoId.value = repoOptions.value[0].id
    }
  })

  function handleSearch(params: Record<string, any>) {
    Object.assign(searchParams, params)
    getData()
  }

  function handleSelectionChange(rows: any[]) {
    selectedIds.value = rows.map((r) => r.id)
  }

  function openCreate() {
    form.value = { ...emptyForm(), repo_id: uploadRepoId.value }
    dialogVisible.value = true
  }

  function openEdit(row: any) {
    form.value = { ...emptyForm(), ...row }
    dialogVisible.value = true
  }

  function pickFile() {
    if (!uploadRepoId.value) {
      ElMessage.warning('请先选择上传目标源')
      return
    }
    fileInput.value?.click()
  }

  async function handleFileChange(e: Event) {
    const input = e.target as HTMLInputElement
    const file = input.files?.[0]
    if (!file || !uploadRepoId.value) return
    uploading.value = true
    try {
      const res = await uploadDebFile(uploadRepoId.value, file)
      // 同源已有同版本：改为编辑原记录，只替换 deb 相关字段，保留原有配置
      if (res.exists_id) {
        const existing = await fetchJbPackageDetail(res.exists_id)
        form.value = {
          ...emptyForm(),
          ...existing,
          filename: res.filename || existing.filename,
          size: res.size || 0,
          installed_size: res.installed_size || existing.installed_size || 0,
          md5: res.md5 || '',
          sha1: res.sha1 || '',
          sha256: res.sha256 || '',
          upload_token: res.upload_token || ''
        }
        dialogVisible.value = true
        ElMessage.warning('该版本已存在，保存后将替换原 deb 文件')
        return
      }
      form.value = {
        ...emptyForm(),
        repo_id: uploadRepoId.value,
        package: res.package || '',
        name: res.name || res.package || '',
        version: res.version || '',
        architecture: res.architecture || 'iphoneos-arm64',
        section: res.section || '',
        maintainer: res.maintainer || '',
        author: res.author || '',
        depends: res.depends || '',
        conflicts: res.conflicts || '',
        provides: res.provides || '',
        replaces: res.replaces || '',
        description: res.description || '',
        depiction: res.depiction || '',
        sileo_depiction: res.sileo_depiction || '',
        tag: res.tag || '',
        icon: res.icon || '',
        homepage: res.homepage || '',
        filename: res.filename || '',
        size: res.size || 0,
        installed_size: res.installed_size || 0,
        md5: res.md5 || '',
        sha1: res.sha1 || '',
        sha256: res.sha256 || '',
        status: 'active',
        featured: 0,
        weigh: 0,
        upload_token: res.upload_token || ''
      }
      dialogVisible.value = true
      ElMessage.success('deb 解析成功，请确认信息后保存')
    } finally {
      uploading.value = false
      input.value = ''
    }
  }

  async function handleSubmit() {
    if (!form.value.repo_id) {
      ElMessage.warning('请选择所属源')
      return
    }
    if (!form.value.package) {
      ElMessage.warning('请填写包标识')
      return
    }
    if (!form.value.version) {
      ElMessage.warning('请填写版本号')
      return
    }
    saving.value = true
    try {
      const payload = { ...form.value }
      const id = payload.id
      delete payload.id
      delete payload.repo_name
      delete payload.createtime
      delete payload.updatetime
      if (!payload.upload_token) delete payload.upload_token
      if (id) {
        await fetchUpdateJbPackage(id, payload)
      } else {
        await fetchCreateJbPackage(payload)
      }
      ElMessage.success('保存成功')
      dialogVisible.value = false
      getData()
    } finally {
      saving.value = false
    }
  }

  function handleDelete(row: any) {
    ElMessageBox.confirm(`确定删除插件包「${row.name || row.package}」吗？`, '删除确认', { type: 'warning' }).then(async () => {
      await fetchDeleteJbPackage(row.id)
      ElMessage.success('删除成功')
      getData()
    })
  }

  function handleBatchDelete() {
    ElMessageBox.confirm(`确定删除选中的 ${selectedIds.value.length} 个插件包吗？`, '批量删除', { type: 'warning' }).then(async () => {
      await batchDeleteJbPackage(selectedIds.value)
      ElMessage.success('删除成功')
      selectedIds.value = []
      getData()
    })
  }
</script>
