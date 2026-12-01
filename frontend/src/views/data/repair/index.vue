<!-- 数据库修复：扫描缺失配置项与表结构，一键补齐（不覆盖已有值） -->
<template>
  <div class="art-full-height" style="overflow-y: auto">
    <ElCard shadow="never">
      <template #header><span class="font-medium">数据库修复</span></template>
      <p class="text-sm text-g-600 mb-3">
        迁移或导入旧数据后，<code>fa_config</code> 可能缺少新版用到的配置项，导致保存时报错或保存不生效（如云存储配置保存后不变）。点击下方按钮扫描差异，确认后一键补充缺失项。
      </p>
      <ElButton type="primary" :loading="scanning" @click="handleScan" v-ripple>
        {{ scan ? '重新扫描' : '扫描数据库' }}
      </ElButton>
    </ElCard>

    <template v-if="scan">
      <ElCard shadow="never" class="mt-4">
        <template #header><span class="font-medium">扫描摘要</span></template>
        <div class="flex gap-12">
          <div>
            <div class="text-xs text-g-500">标准配置项</div>
            <div class="stat">{{ scan.summary.standard }}</div>
          </div>
          <div>
            <div class="text-xs text-g-500">库中已有</div>
            <div class="stat text-success">{{ scan.summary.existing }}</div>
          </div>
          <div>
            <div class="text-xs text-g-500">缺失待补</div>
            <div class="stat" :class="scan.summary.missing ? 'text-warning' : 'text-g-400'">{{ scan.summary.missing }}</div>
          </div>
          <div>
            <div class="text-xs text-g-500">结构问题</div>
            <div class="stat" :class="schemaIssues ? 'text-danger' : 'text-g-400'">{{ schemaIssues }}</div>
          </div>
        </div>
      </ElCard>

      <ElCard shadow="never" class="mt-4">
        <template #header><span class="font-medium">表结构检查</span></template>
        <ElTable :data="scan.schema" size="small" border>
          <ElTableColumn prop="item" label="检查项" min-width="180" />
          <ElTableColumn label="状态" width="100">
            <template #default="{ row }">
              <ElTag size="small" :type="statusType(row.status)">{{ statusText(row.status) }}</ElTag>
            </template>
          </ElTableColumn>
          <ElTableColumn prop="desc" label="说明" min-width="320" />
        </ElTable>
      </ElCard>

      <ElCard shadow="never" class="mt-4">
        <template #header><span class="font-medium">缺失配置项</span></template>
        <ElAlert type="warning" :closable="false" show-icon class="mb-3">
          <template #title>勾选需要补齐的项后执行修复。仅插入缺失项，<b>不会覆盖</b>已有配置的值。</template>
        </ElAlert>

        <div class="flex flex-wrap items-center gap-4 mb-3">
          <ElCheckbox
            :model-value="allChecked"
            :indeterminate="someChecked"
            :disabled="!scan.missing_configs.length"
            @change="toggleAll"
          >
            全选
          </ElCheckbox>
          <ElCheckbox v-model="fixSchema" :disabled="!scan.schema_fixes.length">
            同时修复表结构（{{ scan.schema_fixes.length ? `${scan.schema_fixes.length} 项：创建缺失表、补字段、字段扩容` : '无需修复' }}）
          </ElCheckbox>
        </div>

        <ElEmpty v-if="!scan.missing_configs.length" description="配置项完整，无需补充" :image-size="80" />
        <ElTable
          v-else
          ref="tableRef"
          :data="scan.missing_configs"
          size="small"
          border
          row-key="name"
          max-height="420"
          @selection-change="onSelectionChange"
        >
          <ElTableColumn type="selection" width="44" reserve-selection />
          <ElTableColumn prop="name" label="配置名" min-width="170" />
          <ElTableColumn prop="title" label="说明" min-width="150" />
          <ElTableColumn prop="group" label="分组" width="90" />
          <ElTableColumn prop="type" label="类型" width="90" />
          <ElTableColumn label="默认值" min-width="140">
            <template #default="{ row }">
              <span v-if="row.value">{{ row.value }}</span>
              <span v-else class="text-g-400">（空）</span>
            </template>
          </ElTableColumn>
        </ElTable>

        <div v-if="fixSchema && scan.schema_fixes.length" class="text-xs text-g-500 mt-3">
          将执行：{{ scan.schema_fixes.join('；') }}
        </div>

        <div class="flex justify-end mt-4">
          <ElButton
            type="primary"
            :disabled="!selectedNames.length && !(fixSchema && scan.schema_fixes.length)"
            :loading="repairing"
            @click="handleRepair"
            v-ripple
          >
            一键修复
          </ElButton>
        </div>
      </ElCard>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { scanDatabase, repairDatabase, type RepairScan, type StandardConfig } from '@/api/data'
  import { ElMessageBox } from 'element-plus'

  defineOptions({ name: 'DataRepair' })

  const scanning = ref(false)
  const repairing = ref(false)
  const scan = ref<RepairScan | null>(null)
  const tableRef = ref<any>()
  const selectedNames = ref<string[]>([])
  const fixSchema = ref(true)

  const schemaIssues = computed(() => scan.value?.schema.filter((s) => s.status !== 'ok').length || 0)
  const allChecked = computed(
    () => !!scan.value?.missing_configs.length && selectedNames.value.length === scan.value.missing_configs.length
  )
  const someChecked = computed(() => selectedNames.value.length > 0 && !allChecked.value)

  function statusType(s: string) {
    return s === 'ok' ? 'success' : s === 'missing' ? 'danger' : 'warning'
  }
  function statusText(s: string) {
    return s === 'ok' ? '正常' : s === 'missing' ? '缺失' : '警告'
  }

  function onSelectionChange(rows: StandardConfig[]) {
    selectedNames.value = rows.map((r) => r.name)
  }

  function toggleAll() {
    const t = tableRef.value
    if (!t || !scan.value) return
    if (allChecked.value) {
      t.clearSelection()
    } else {
      scan.value.missing_configs.forEach((r) => t.toggleRowSelection(r, true))
    }
  }

  async function handleScan() {
    scanning.value = true
    try {
      scan.value = await scanDatabase()
      selectedNames.value = []
      fixSchema.value = scan.value.schema_fixes.length > 0
      // 默认全选缺失项
      await nextTick()
      scan.value.missing_configs.forEach((r) => tableRef.value?.toggleRowSelection(r, true))
    } finally {
      scanning.value = false
    }
  }

  async function handleRepair() {
    if (!scan.value) return
    const parts: string[] = []
    if (selectedNames.value.length) parts.push(`补充 ${selectedNames.value.length} 个配置项`)
    if (fixSchema.value && scan.value.schema_fixes.length) parts.push(`执行 ${scan.value.schema_fixes.length} 项表结构修复`)
    await ElMessageBox.confirm(
      `确定${parts.join('，并')}吗？表结构修复会执行 ALTER TABLE，建议先备份数据库。`,
      '一键修复',
      { type: 'warning' }
    )
    repairing.value = true
    try {
      const res = await repairDatabase({ names: selectedNames.value, fix_schema: fixSchema.value })
      if (res?.failed?.length) {
        ElMessageBox.alert(res.failed.join('<br>'), '部分修复失败', { dangerouslyUseHTMLString: false, type: 'warning' })
      } else {
        ElMessage.success('修复完成')
      }
      await handleScan()
    } finally {
      repairing.value = false
    }
  }

  onMounted(handleScan)
</script>

<style scoped>
  .stat {
    font-size: 28px;
    font-weight: 700;
    line-height: 1.4;
  }
  code {
    padding: 1px 4px;
    border-radius: 4px;
    background: var(--el-fill-color);
    font-size: 12px;
  }
</style>
