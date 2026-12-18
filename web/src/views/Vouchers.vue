<template>
  <div class="vouchers">
    <div class="page-header">
      <h2>凭证管理</h2>
      <div class="header-actions">
        <el-button type="primary" @click="showEditor = true" :disabled="!currentBook" v-if="canWrite">
          <el-icon><Plus /></el-icon>新增凭证
        </el-button>
      </div>
    </div>

    <!-- Filter bar -->
    <el-card shadow="never" style="margin-bottom: 12px" v-if="currentBook">
      <div :class="isMobile ? 'filter-mobile' : ''">
        <el-select v-model="filterPeriod" placeholder="账期" clearable @change="onPeriodChange" :style="{ width: isMobile ? '100%' : '120px', marginBottom: isMobile ? '8px' : '0' }">
          <el-option v-for="p in periodOptions" :key="p.value" :label="p.label" :value="p.value" />
        </el-select>
        <el-date-picker v-model="filterDateRange" type="daterange" range-separator="至"
          start-placeholder="开始" end-placeholder="结束" value-format="YYYY-MM-DD"
          @change="onDateRangeChange" :style="{ width: isMobile ? '100%' : '300px', marginBottom: isMobile ? '8px' : '0' }" />
        <el-select v-model="filterStatus" placeholder="状态" clearable @change="currentPage = 1; loadVouchers()" :style="{ width: isMobile ? '100%' : '120px', marginBottom: isMobile ? '8px' : '0' }">
          <el-option label="草稿" value="draft" />
          <el-option label="已审核" value="reviewed" />
          <el-option label="已记账" value="posted" />
          <el-option label="已作废" value="voided" />
        </el-select>
        <el-input v-if="!isMobile" v-model="filterKeyword" placeholder="搜索凭证号/摘要" clearable @change="currentPage = 1; loadVouchers()" style="width: 200px" />
      </div>
    </el-card>

    <!-- Voucher gap warning -->
    <el-alert
      v-if="gapInfo && gapInfo.has_gaps"
      type="warning"
      :closable="false"
      show-icon
      style="margin-bottom: 12px"
    >
      <template #title>
        本月凭证号存在 <strong>{{ gapInfo.gaps.length }}</strong> 个断号：{{ gapInfo.gaps.map(g => String(g).padStart(3, '0')).join('、') }}，可能是凭证被删除导致。
      </template>
    </el-alert>

    <!-- Voucher list -->
    <div class="table-wrapper">
      <el-table :data="vouchers" stripe v-if="currentBook" style="width: 100%"
        @selection-change="handleSelectionChange" empty-text="暂无凭证" :max-height="tableMaxHeight">
        <el-table-column type="selection" width="40" />
        <el-table-column prop="number" label="凭证字号" :width="isMobile ? 100 : 140" />
        <el-table-column prop="date" label="日期" :width="isMobile ? 90 : 110" />
        <el-table-column label="摘要" min-width="150">
          <template #default="{ row }">{{ getVoucherMemo(row) }}</template>
        </el-table-column>
        <el-table-column prop="total_debit" label="借方" :width="isMobile ? 100 : 120" align="right">
          <template #default="{ row }">{{ formatMoney(row.total_debit) }}</template>
        </el-table-column>
        <el-table-column prop="total_credit" label="贷方" :width="isMobile ? 100 : 120" align="right">
          <template #default="{ row }">{{ formatMoney(row.total_credit) }}</template>
        </el-table-column>
        <el-table-column prop="status" label="状态" :width="isMobile ? 70 : 90" align="center">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" :width="isMobile ? 150 : 220" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" link @click="viewVoucher(row)">查看</el-button>
            <el-button size="small" type="warning" link @click="editVoucher(row)" v-if="row.status === 'draft' && canWrite">编辑</el-button>
            <el-button size="small" type="success" link @click="reviewVoucher(row)" v-if="row.status === 'draft' && canWrite">审核</el-button>
            <el-button size="small" type="success" link @click="postVoucher(row)" v-if="(row.status === 'reviewed' || row.status === 'draft') && canWrite">记账</el-button>
            <el-button size="small" type="warning" link @click="unreviewVoucher(row)" v-if="row.status === 'reviewed' && canWrite">反审核</el-button>
            <el-button size="small" type="warning" link @click="unpostVoucher(row)" v-if="row.status === 'posted' && canWrite">反记账</el-button>
            <el-button size="small" type="danger" link @click="voidVoucher(row)" v-if="(row.status === 'draft' || row.status === 'reviewed') && canWrite">作废</el-button>
            <el-button size="small" type="info" link @click="restoreVoucher(row)" v-if="row.status === 'voided' && canWrite">恢复</el-button>
            <el-button size="small" type="danger" link @click="deleteVoucher(row)" v-if="row.status === 'draft' && canWrite">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- Pagination -->
    <div class="pagination-wrapper" v-if="totalVouchers > 0" style="margin-top: 12px; display: flex; justify-content: flex-end;">
      <el-pagination
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :page-sizes="[10, 20, 50, 100]"
        :total="totalVouchers"
        layout="total, sizes, prev, pager, next"
        @size-change="onPageSizeChange"
        @current-change="onPageChange"
      />
    </div>

    <!-- Batch actions -->
    <div class="batch-actions">
      <el-button v-if="selectedVouchers.length > 0 && canWrite" @click="batchReview" :disabled="!canBatchReview">批量审核</el-button>
      <el-button v-if="selectedVouchers.length > 0 && canWrite" @click="batchPost" :disabled="!canBatchPost">批量记账</el-button>
      <span v-if="selectedVouchers.length > 0" style="margin-left: 12px; color: #909399">已选 {{ selectedVouchers.length }} 条</span>
      <el-button style="margin-left: auto" size="small" @click="exportVouchers">
        <el-icon><Download /></el-icon>导出凭证
      </el-button>
    </div>

    <!-- Voucher Editor Dialog -->
    <el-dialog v-model="showEditor" :title="editingVoucher ? '编辑凭证' : '新增凭证'" :width="isMobile ? '98%' : '900px'" :close-on-click-modal="false" fullscreen @close="currentVoucherIndex = -1">
      <el-form :model="voucherForm" :label-width="isMobile ? '60px' : '80px'" size="small">
        <el-row :gutter="12">
          <el-col :xs="24" :sm="8">
            <el-form-item label="日期">
              <el-date-picker v-model="voucherForm.date" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :xs="24" :sm="8">
            <el-form-item label="类型">
              <el-select v-model="voucherForm.voucher_type" style="width: 100%">
                <el-option label="记账凭证" value="general" />
                <el-option label="收款凭证" value="receipt" />
                <el-option label="付款凭证" value="payment" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :xs="24" :sm="8">
            <el-form-item label="附件">
              <el-input-number v-model="voucherForm.attachments" :min="0" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <!-- Voucher items -->
      <div class="table-wrapper">
        <el-table :data="voucherForm.items" border size="small" style="margin: 8px 0">
          <el-table-column label="#" width="40" type="index" />
          <el-table-column label="摘要" min-width="120">
            <template #default="{ row, $index }">
              <el-input v-model="row.memo" placeholder="摘要" size="small" @keydown.enter.prevent="focusNext($index, 'account')" :ref="el => setFieldRef($index, 'memo', el)" />
            </template>
          </el-table-column>
          <el-table-column label="科目" min-width="160">
            <template #default="{ row, $index }">
              <el-select v-model="row.account_id" filterable placeholder="选择科目" @change="(val) => onAccountChange(val, $index)" @keydown.enter.prevent="focusNext($index, 'debit')" :ref="el => setFieldRef($index, 'account', el)" style="width: 100%">
                <el-option v-for="a in accounts" :key="a.id" :label="a.code + ' ' + a.name" :value="a.id" :disabled="!a.is_leaf" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="辅助核算" min-width="200">
            <template #default="{ row, $index }">
              <div v-if="getAccountAuxTypes(row.account_id).length > 0" style="display: flex; flex-wrap: wrap; gap: 4px">
                <el-select
                  v-for="auxType in getAccountAuxTypes(row.account_id)"
                  :key="auxType"
                  v-model="row[auxFieldMap[auxType]]"
                  :placeholder="auxLabelMap[auxType]"
                  filterable
                  clearable
                  size="small"
                  style="width: 120px"
                >
                  <el-option
                    v-for="item in getAuxItems(auxType)"
                    :key="item.id"
                    :label="item.name"
                    :value="item.id"
                  />
                </el-select>
              </div>
              <span v-else style="color: #c0c4cc; font-size: 12px">—</span>
            </template>
          </el-table-column>
          <el-table-column label="借方" width="110">
            <template #default="{ row, $index }">
              <el-input-number v-model="row.debit" :min="0" :precision="2" :controls="false" size="small" style="width: 100%" @change="calcTotal" @keydown.enter.prevent="focusNext($index, 'credit')" :ref="el => setFieldRef($index, 'debit', el)" />
            </template>
          </el-table-column>
          <el-table-column label="贷方" width="110">
            <template #default="{ row, $index }">
              <el-input-number v-model="row.credit" :min="0" :precision="2" :controls="false" size="small" style="width: 100%" @change="calcTotal" @keydown.enter.prevent="focusNext($index, 'next-row')" :ref="el => setFieldRef($index, 'credit', el)" />
            </template>
          </el-table-column>
          <el-table-column label="" width="70">
            <template #default="{ $index }">
              <el-button class="delete-row-btn" size="small" type="danger" link @click="removeItem($index)" :disabled="voucherForm.items.length <= 2">
                <el-icon><Delete /></el-icon><span class="delete-row-text">删除</span>
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </div>

      <el-button size="small" @click="addItem" style="margin-bottom: 8px">
        <el-icon><Plus /></el-icon>添加行
      </el-button>

      <!-- Totals -->
      <div class="totals-bar">
        <div><strong>借方：</strong><span :class="{ 'text-danger': totalDebit !== totalCredit }">{{ formatMoney(totalDebit) }}</span></div>
        <div><strong>贷方：</strong><span :class="{ 'text-danger': totalDebit !== totalCredit }">{{ formatMoney(totalCredit) }}</span></div>
        <div>
          <strong>差额：</strong>
          <span :class="{ 'text-danger': totalDebit !== totalCredit }">{{ formatMoney(totalDebit - totalCredit) }}</span>
          <el-icon v-if="totalDebit === totalCredit && totalDebit > 0" style="color: #67C23A; margin-left: 4px"><Check /></el-icon>
        </div>
      </div>

      <template #footer>
        <div class="editor-footer">
          <div class="editor-nav" v-if="editingVoucher">
            <el-button size="small" :disabled="!canNavigatePrev" @click="navigateVoucher(-1)">
              <el-icon><ArrowLeft /></el-icon> 上一张
            </el-button>
            <span class="nav-info" v-if="currentVoucherIndex >= 0">{{ currentVoucherIndex + 1 }} / {{ vouchers.length }}</span>
            <el-button size="small" :disabled="!canNavigateNext" @click="navigateVoucher(1)">
              下一张 <el-icon><ArrowRight /></el-icon>
            </el-button>
          </div>
          <div class="editor-actions">
            <el-button @click="showEditor = false">取消</el-button>
            <el-button @click="showSaveAsTemplate = true" :disabled="totalDebit === 0">存为模板</el-button>
            <el-dropdown @command="loadFromTemplate" v-if="templates.length > 0">
              <el-button>从模板加载 <el-icon><ArrowDown /></el-icon></el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item v-for="t in templates" :key="t.id" :command="t">
                    {{ t.category ? t.category + '/' : '' }}{{ t.name }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
            <el-button type="primary" @click="saveVoucher" :disabled="totalDebit !== totalCredit || totalDebit === 0">
              {{ editingVoucher ? '保存' : '保存' }}
            </el-button>
            <el-button type="success" @click="saveAndNew" v-if="!editingVoucher" :disabled="totalDebit !== totalCredit || totalDebit === 0">
              保存并新增
            </el-button>
          </div>
        </div>
      </template>
    </el-dialog>

    <!-- View Voucher Dialog -->
    <el-dialog v-model="showViewer" title="凭证详情" :width="isMobile ? '98%' : '800px'" @close="currentVoucherIndex = -1">
      <div v-if="viewingVoucher">
        <div class="voucher-nav">
          <el-button size="small" :disabled="!canNavigatePrev" @click="navigateVoucher(-1)">
            <el-icon><ArrowLeft /></el-icon> 上一张
          </el-button>
          <span class="nav-info" v-if="currentVoucherIndex >= 0">{{ currentVoucherIndex + 1 }} / {{ vouchers.length }}</span>
          <el-button size="small" :disabled="!canNavigateNext" @click="navigateVoucher(1)">
            下一张 <el-icon><ArrowRight /></el-icon>
          </el-button>
        </div>
        <el-descriptions :column="isMobile ? 1 : 3" border size="small">
          <el-descriptions-item label="凭证字号">{{ viewingVoucher.number }}</el-descriptions-item>
          <el-descriptions-item label="日期">{{ viewingVoucher.date }}</el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag :type="statusType(viewingVoucher.status)" size="small">{{ statusLabel(viewingVoucher.status) }}</el-tag>
          </el-descriptions-item>
        </el-descriptions>
        <div class="table-wrapper" style="margin-top: 12px">
          <el-table :data="viewingVoucher.items" border size="small">
            <el-table-column label="#" width="40" prop="line_no" />
            <el-table-column label="科目" min-width="150">
              <template #default="{ row }">{{ row.account_code }} {{ row.account_name }}</template>
            </el-table-column>
            <el-table-column label="辅助核算" min-width="120">
              <template #default="{ row }">{{ formatAuxDisplay(row) }}</template>
            </el-table-column>
            <el-table-column label="摘要" min-width="100" prop="memo" />
            <el-table-column label="借方" width="100" align="right">
              <template #default="{ row }">{{ row.debit ? formatMoney(row.debit) : '' }}</template>
            </el-table-column>
            <el-table-column label="贷方" width="100" align="right">
              <template #default="{ row }">{{ row.credit ? formatMoney(row.credit) : '' }}</template>
            </el-table-column>
          </el-table>
        </div>
      </div>
    </el-dialog>

    <!-- Save as template dialog -->
    <el-dialog v-model="showSaveAsTemplate" title="保存为凭证模板" :width="isMobile ? '90%' : '400px'">
      <el-form :model="templateForm" label-width="80px">
        <el-form-item label="模板名称" required>
          <el-input v-model="templateForm.name" placeholder="如：收货款、付工资" />
        </el-form-item>
        <el-form-item label="分类">
          <el-input v-model="templateForm.category" placeholder="如：收入、费用（可选）" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showSaveAsTemplate = false">取消</el-button>
        <el-button type="primary" @click="saveAsTemplate">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch, nextTick } from 'vue'
import { voucherApi, accountApi, voucherTemplateApi } from '../api'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useBookStore } from '../stores/book'
import { useMobile } from '../composables/useMobile'
import { useRoute } from 'vue-router'
import { ArrowDown, ArrowLeft, ArrowRight } from '@element-plus/icons-vue'

const { isMobile } = useMobile()
const tableMaxHeight = computed(() => isMobile.value ? 'calc(100vh - 300px)' : 'calc(100vh - 350px)')

const { currentBookId: currentBook, books, setCurrentBook, canWrite } = useBookStore()
const route = useRoute()
const vouchers = ref([])
const accounts = ref([])
const selectedVouchers = ref([])

// Auxiliary items cache: populated from accounts' aux_options
const auxItemsCache = ref({})

// Auxiliary type mapping
const auxFieldMap = {
  customer: 'aux_customer_id',
  supplier: 'aux_supplier_id',
  department: 'aux_department_id',
  project: 'aux_project_id',
  employee: 'aux_employee_id',
  warehouse: 'aux_warehouse_id',
  store: 'aux_store_id',
  bank_account: 'aux_bank_account_id',
  cash_flow: 'cash_flow_id',
  fixed_asset: 'aux_fixed_asset_id',
  vat_detail: 'aux_vat_detail_id',
  cost_object: 'aux_cost_object_id'
}
const auxLabelMap = {
  customer: '客户',
  supplier: '供应商',
  department: '部门',
  project: '项目',
  employee: '员工',
  warehouse: '仓库',
  store: '门店',
  bank_account: '银行账号',
  cash_flow: '现金流量项目',
  fixed_asset: '固定资产',
  vat_detail: '增值税明细',
  cost_object: '成本对象'
}

const filterDateRange = ref(null)
const filterStatus = ref('')
const filterKeyword = ref('')
const filterPeriod = ref('')

// Pagination
const currentPage = ref(1)
const pageSize = ref(20)
const totalVouchers = ref(0)

// Period options (last 12 months)
const periodOptions = computed(() => {
  const opts = []
  const now = new Date()
  for (let i = 0; i < 12; i++) {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1)
    const y = d.getFullYear()
    const m = String(d.getMonth() + 1).padStart(2, '0')
    opts.push({ label: `${y}-${m}`, value: `${y}-${m}` })
  }
  return opts
})

// Voucher gap detection
const gapInfo = ref(null)

const showEditor = ref(false)
const editingVoucher = ref(null)
const voucherForm = ref({ date: '', voucher_type: 'general', attachments: 0, items: [] })

const showViewer = ref(false)
const viewingVoucher = ref(null)

// Voucher navigation
const currentVoucherIndex = ref(-1)

const canNavigatePrev = computed(() => currentVoucherIndex.value > 0)
const canNavigateNext = computed(() => currentVoucherIndex.value >= 0 && currentVoucherIndex.value < vouchers.value.length - 1)

const navigateVoucher = async (direction) => {
  const newIndex = currentVoucherIndex.value + direction
  if (newIndex < 0 || newIndex >= vouchers.value.length) return
  const row = vouchers.value[newIndex]
  if (showEditor.value && editingVoucher.value) {
    try {
      await ElMessageBox.confirm('当前凭证有未保存的修改，确定切换？', '提示', { type: 'warning' })
    } catch { return }
  }
  currentVoucherIndex.value = newIndex
  if (showViewer.value) {
    try {
      const { data } = await voucherApi.get(currentBook.value, row.id)
      viewingVoucher.value = data.data
    } catch (e) { ElMessage.error('加载失败') }
  } else if (showEditor.value) {
    try {
      const { data } = await voucherApi.get(currentBook.value, row.id)
      editingVoucher.value = data.data
      voucherForm.value = {
        date: data.data.date,
        voucher_type: data.data.voucher_type || 'general',
        attachments: data.data.attachments || 0,
        items: data.data.items.map(i => ({
          account_id: i.account_id, account_code: i.account_code, account_name: i.account_name,
          debit: i.debit, credit: i.credit, memo: i.memo,
          aux_customer_id: i.aux_customer_id || null,
          aux_supplier_id: i.aux_supplier_id || null,
          aux_department_id: i.aux_department_id || null,
          aux_project_id: i.aux_project_id || null,
          aux_employee_id: i.aux_employee_id || null,
          aux_warehouse_id: i.aux_warehouse_id || null,
          aux_store_id: i.aux_store_id || null,
          aux_bank_account_id: i.aux_bank_account_id || null,
          cash_flow_id: i.cash_flow_id || null,
          aux_fixed_asset_id: i.aux_fixed_asset_id || null,
          aux_vat_detail_id: i.aux_vat_detail_id || null,
          aux_cost_object_id: i.aux_cost_object_id || null
        }))
      }
    } catch (e) { ElMessage.error('加载失败') }
  }
}

const totalDebit = computed(() => voucherForm.value.items.reduce((s, i) => s + (i.debit || 0), 0))
const totalCredit = computed(() => voucherForm.value.items.reduce((s, i) => s + (i.credit || 0), 0))

const canBatchReview = computed(() => selectedVouchers.value.some(v => v.status === 'draft'))
const canBatchPost = computed(() => selectedVouchers.value.some(v => v.status === 'reviewed' || v.status === 'draft'))

// Get auxiliary types for an account
const getAccountAuxTypes = (accountId) => {
  if (!accountId) return []
  const acct = accounts.value.find(a => a.id === accountId)
  if (!acct || !acct.aux_types) return []
  return acct.aux_types.split(',').filter(Boolean)
}

// Get auxiliary items for a type (from account's aux_options)
const getAuxItems = (type) => {
  return auxItemsCache.value[type] || []
}

// Build aux items cache from accounts' aux_options (loaded by backend)
const buildAuxCache = () => {
  const cache = {}
  for (const acct of accounts.value) {
    if (acct.aux_options) {
      for (const [type, items] of Object.entries(acct.aux_options)) {
        if (!cache[type]) cache[type] = items || []
      }
    }
  }
  auxItemsCache.value = cache
}

const loadVouchers = async () => {
  if (!currentBook.value) return
  try {
    const params = { page: currentPage.value, page_size: pageSize.value }
    if (filterStatus.value) params.status = filterStatus.value
    if (filterDateRange.value) {
      params.date_from = filterDateRange.value[0]
      params.date_to = filterDateRange.value[1]
    }
    if (filterKeyword.value) params.keyword = filterKeyword.value
    const { data } = await voucherApi.list(currentBook.value, params)
    vouchers.value = data.data || []
    totalVouchers.value = data.total || 0
    detectGaps()
  } catch (e) { console.error(e) }
}

const onPeriodChange = (val) => {
  if (val) {
    const [y, m] = val.split('-')
    const lastDay = new Date(parseInt(y), parseInt(m), 0).getDate()
    filterDateRange.value = [`${val}-01`, `${val}-${String(lastDay).padStart(2, '0')}`]
  } else {
    filterDateRange.value = null
  }
  currentPage.value = 1
  loadVouchers()
}

const onDateRangeChange = (val) => {
  filterPeriod.value = ''
  currentPage.value = 1
  loadVouchers()
}

const onPageSizeChange = (val) => {
  pageSize.value = val
  currentPage.value = 1
  loadVouchers()
}

const onPageChange = (val) => {
  currentPage.value = val
  loadVouchers()
}

const detectGaps = async () => {
  if (!currentBook.value) return
  // Detect gaps for current month
  const now = new Date()
  const period = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  try {
    const { data } = await voucherApi.detectGaps(currentBook.value, period)
    gapInfo.value = data
  } catch (e) { gapInfo.value = null }
}

const loadAccounts = async () => {
  if (!currentBook.value) return
  try {
    const { data } = await accountApi.list(currentBook.value)
    accounts.value = data.data || []
    buildAuxCache()
  } catch (e) { console.error(e) }
}

const viewVoucher = async (row) => {
  try {
    const { data } = await voucherApi.get(currentBook.value, row.id)
    viewingVoucher.value = data.data
    currentVoucherIndex.value = vouchers.value.findIndex(v => v.id === row.id)
    showViewer.value = true
  } catch (e) { ElMessage.error('加载失败') }
}

const editVoucher = async (row) => {
  try {
    const { data } = await voucherApi.get(currentBook.value, row.id)
    editingVoucher.value = data.data
    voucherForm.value = {
      date: data.data.date,
      voucher_type: data.data.voucher_type || 'general',
      attachments: data.data.attachments || 0,
      items: data.data.items.map(i => ({
        account_id: i.account_id, account_code: i.account_code, account_name: i.account_name,
        debit: i.debit, credit: i.credit, memo: i.memo,
        aux_customer_id: i.aux_customer_id || null,
        aux_supplier_id: i.aux_supplier_id || null,
        aux_department_id: i.aux_department_id || null,
        aux_project_id: i.aux_project_id || null,
        aux_employee_id: i.aux_employee_id || null,
        aux_warehouse_id: i.aux_warehouse_id || null,
        aux_store_id: i.aux_store_id || null,
        aux_bank_account_id: i.aux_bank_account_id || null,
        cash_flow_id: i.cash_flow_id || null,
        aux_fixed_asset_id: i.aux_fixed_asset_id || null,
        aux_vat_detail_id: i.aux_vat_detail_id || null,
        aux_cost_object_id: i.aux_cost_object_id || null
      }))
    }
    currentVoucherIndex.value = vouchers.value.findIndex(v => v.id === row.id)
    showEditor.value = true
  } catch (e) { ElMessage.error('加载失败') }
}

const reviewVoucher = async (row) => {
  try {
    await voucherApi.review(currentBook.value, row.id)
    ElMessage.success('审核成功')
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '审核失败') }
}

const postVoucher = async (row) => {
  try {
    await voucherApi.post(currentBook.value, row.id)
    ElMessage.success('记账成功')
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '记账失败') }
}

const deleteVoucher = async (row) => {
  await ElMessageBox.confirm('确定删除？', '确认')
  try {
    await voucherApi.delete(currentBook.value, row.id)
    ElMessage.success('已删除')
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '删除失败') }
}

const unreviewVoucher = async (row) => {
  try {
    await voucherApi.unreview(currentBook.value, row.id)
    ElMessage.success('反审核成功')
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '反审核失败') }
}

const unpostVoucher = async (row) => {
  try {
    await voucherApi.unpost(currentBook.value, row.id)
    ElMessage.success('反记账成功')
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '反记账失败') }
}

const voidVoucher = async (row) => {
  await ElMessageBox.confirm('确定作废该凭证？', '确认', { type: 'warning' })
  try {
    await voucherApi.void(currentBook.value, row.id)
    ElMessage.success('已作废')
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '作废失败') }
}

const restoreVoucher = async (row) => {
  try {
    await voucherApi.restore(currentBook.value, row.id)
    ElMessage.success('已恢复')
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '恢复失败') }
}

const handleSelectionChange = (rows) => { selectedVouchers.value = rows }

const batchReview = async () => {
  const ids = selectedVouchers.value.filter(v => v.status === 'draft').map(v => v.id)
  if (!ids.length) return
  try {
    await voucherApi.batchReview(currentBook.value, ids)
    ElMessage.success('批量审核成功')
    loadVouchers()
  } catch (e) { ElMessage.error('批量审核失败') }
}

const batchPost = async () => {
  const ids = selectedVouchers.value.filter(v => v.status === 'reviewed' || v.status === 'draft').map(v => v.id)
  if (!ids.length) return
  try {
    await voucherApi.batchPost(currentBook.value, ids)
    ElMessage.success('批量记账成功')
    loadVouchers()
  } catch (e) { ElMessage.error('批量记账失败') }
}

const newItem = () => ({
  account_id: null, account_code: '', account_name: '', debit: 0, credit: 0, memo: '',
  aux_customer_id: null, aux_supplier_id: null, aux_department_id: null,
  aux_project_id: null, aux_employee_id: null, aux_warehouse_id: null,
  aux_store_id: null, aux_bank_account_id: null, cash_flow_id: null,
  aux_fixed_asset_id: null, aux_vat_detail_id: null, aux_cost_object_id: null
})

const addItem = () => { voucherForm.value.items.push(newItem()) }
const removeItem = (index) => { voucherForm.value.items.splice(index, 1) }

const onAccountChange = (val, index) => {
  const acct = accounts.value.find(a => a.id === val)
  if (acct) {
    voucherForm.value.items[index].account_code = acct.code
    voucherForm.value.items[index].account_name = acct.name
    // Clear auxiliary fields that don't apply to the new account
    const auxTypes = acct.aux_types ? acct.aux_types.split(',').filter(Boolean) : []
    const allAuxFields = Object.values(auxFieldMap)
    const activeAuxFields = auxTypes.map(t => auxFieldMap[t])
    allAuxFields.forEach(field => {
      if (!activeAuxFields.includes(field)) {
        voucherForm.value.items[index][field] = null
      }
    })
  }
}

// Field refs for Enter navigation
const fieldRefs = {}
const setFieldRef = (rowIndex, field, el) => {
  const key = `${rowIndex}_${field}`
  if (el) fieldRefs[key] = el
}

const focusNext = (rowIndex, field) => {
  if (field === 'next-row') {
    const nextKey = `${rowIndex + 1}_memo`
    if (fieldRefs[nextKey]) {
      fieldRefs[nextKey].focus?.() || fieldRefs[nextKey].$el?.querySelector('input')?.focus()
    } else {
      addItem()
      nextTick(() => {
        setTimeout(() => {
          const newKey = `${voucherForm.value.items.length - 1}_account`
          fieldRefs[newKey]?.focus?.() || fieldRefs[newKey]?.$el?.querySelector('input')?.focus()
        }, 100)
      })
    }
  } else {
    const key = `${rowIndex}_${field}`
    const ref = fieldRefs[key]
    if (ref) {
      ref.focus?.() || ref.$el?.querySelector('input')?.focus()
    }
  }
}

const calcTotal = () => {}

const exportVouchers = () => {
  const token = localStorage.getItem('token')
  window.open(`${voucherApi.exportUrl(currentBook.value)}?token=${token}`, '_blank')
}

const saveVoucher = async () => {
  try {
    const payload = { ...voucherForm.value }
    if (editingVoucher.value) {
      await voucherApi.update(currentBook.value, editingVoucher.value.id, payload)
      ElMessage.success('修改成功')
    } else {
      await voucherApi.create(currentBook.value, payload)
      ElMessage.success('保存成功')
    }
    showEditor.value = false
    editingVoucher.value = null
    loadVouchers()
  } catch (e) { ElMessage.error(e.response?.data?.error || '保存失败') }
}

const saveAndNew = async () => {
  try {
    await voucherApi.create(currentBook.value, voucherForm.value)
    ElMessage.success('保存成功')
    resetForm()
  } catch (e) { ElMessage.error(e.response?.data?.error || '保存失败') }
}

const resetForm = () => {
  editingVoucher.value = null
  let defaultDate = new Date().toISOString().slice(0, 10)
  if (filterPeriod.value) {
    const [y, m] = filterPeriod.value.split('-')
    const lastDay = new Date(parseInt(y), parseInt(m), 0).getDate()
    defaultDate = `${filterPeriod.value}-${String(lastDay).padStart(2, '0')}`
  }
  voucherForm.value = {
    date: defaultDate,
    voucher_type: 'general', attachments: 0,
    items: [newItem(), newItem()]
  }
}

const formatMoney = (v) => {
  if (!v && v !== 0) return ''
  return v.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

const statusType = (s) => ({ draft: 'info', reviewed: 'warning', posted: 'success', voided: 'danger' }[s] || 'info')
const statusLabel = (s) => ({ draft: '草稿', reviewed: '已审核', posted: '已记账', voided: '已作废' }[s] || s)
const getVoucherMemo = (row) => {
  if (row.memo) return row.memo
  if (row.items && row.items.length > 0) return row.items[0].memo || ''
  return ''
}

// Format auxiliary display for view dialog
const formatAuxDisplay = (item) => {
  const parts = []
  if (item.aux_customer_id) { const i = auxItemsCache.value.customer?.find(x => x.id === item.aux_customer_id); if (i) parts.push('客户:' + i.name) }
  if (item.aux_supplier_id) { const i = auxItemsCache.value.supplier?.find(x => x.id === item.aux_supplier_id); if (i) parts.push('供应商:' + i.name) }
  if (item.aux_department_id) { const i = auxItemsCache.value.department?.find(x => x.id === item.aux_department_id); if (i) parts.push('部门:' + i.name) }
  if (item.aux_project_id) { const i = auxItemsCache.value.project?.find(x => x.id === item.aux_project_id); if (i) parts.push('项目:' + i.name) }
  if (item.aux_employee_id) { const i = auxItemsCache.value.employee?.find(x => x.id === item.aux_employee_id); if (i) parts.push('员工:' + i.name) }
  if (item.aux_warehouse_id) { const i = auxItemsCache.value.warehouse?.find(x => x.id === item.aux_warehouse_id); if (i) parts.push('仓库:' + i.name) }
  if (item.aux_store_id) { const i = auxItemsCache.value.store?.find(x => x.id === item.aux_store_id); if (i) parts.push('门店:' + i.name) }
  if (item.aux_bank_account_id) { const i = auxItemsCache.value.bank_account?.find(x => x.id === item.aux_bank_account_id); if (i) parts.push('银行:' + i.name) }
  return parts.join(', ') || '—'
}

watch(showEditor, (val) => { if (val && !editingVoucher.value) resetForm() })

// Templates
const showSaveAsTemplate = ref(false)
const templateForm = ref({ name: '', category: '' })
const templates = ref([])

const loadTemplates = async () => {
  if (!currentBook.value) return
  try {
    const { data } = await voucherTemplateApi.list(currentBook.value)
    templates.value = data.data || []
  } catch (e) { console.error(e) }
}

const saveAsTemplate = async () => {
  if (!templateForm.value.name) { ElMessage.warning('请输入模板名称'); return }
  try {
    const items = voucherForm.value.items.map(i => ({
      account_id: i.account_id, account_code: i.account_code, account_name: i.account_name,
      memo: i.memo
    }))
    await voucherTemplateApi.create(currentBook.value, {
      name: templateForm.value.name,
      category: templateForm.value.category,
      items: JSON.stringify(items)
    })
    ElMessage.success('模板保存成功')
    showSaveAsTemplate.value = false
    templateForm.value = { name: '', category: '' }
    loadTemplates()
  } catch (e) { ElMessage.error('保存失败') }
}

const loadFromTemplate = (tpl) => {
  try {
    const items = JSON.parse(tpl.items)
    voucherForm.value.items = items.map(i => ({
      account_id: i.account_id || null, account_code: i.account_code || '',
      account_name: i.account_name || '', debit: 0, credit: 0, memo: i.memo || '',
      aux_customer_id: null, aux_supplier_id: null, aux_department_id: null,
      aux_project_id: null, aux_employee_id: null, aux_warehouse_id: null,
      aux_store_id: null, aux_bank_account_id: null, cash_flow_id: null,
      aux_fixed_asset_id: null, aux_vat_detail_id: null, aux_cost_object_id: null
    }))
    ElMessage.success(`已加载模板: ${tpl.name}`)
  } catch (e) { ElMessage.error('模板格式错误') }
}

// Route param support
const bookIdFromRoute = Number(route.query.book)
if (!isNaN(bookIdFromRoute) && bookIdFromRoute > 0) {
  setCurrentBook(bookIdFromRoute)
}

watch(currentBook, () => {
  loadVouchers()
  loadAccounts()
  loadTemplates()
})

onMounted(() => {
  if (currentBook.value) {
    loadVouchers()
    loadAccounts()
    loadTemplates()
  }
})
</script>

<style scoped>
.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 12px;
  flex-wrap: wrap;
  gap: 8px;
}

.page-header h2 { color: #303133; font-size: 18px; }

.header-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.filter-mobile {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.table-wrapper {
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
}

.batch-actions {
  margin-top: 12px;
  padding: 12px;
  background: #f5f7fa;
  border-radius: 4px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.totals-bar {
  display: flex;
  gap: 16px;
  padding: 10px 12px;
  background: #f5f7fa;
  border-radius: 4px;
  font-size: 14px;
  flex-wrap: wrap;
}

.editor-footer {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
}

.editor-nav {
  display: flex;
  align-items: center;
  gap: 8px;
}

.voucher-nav {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  margin-bottom: 12px;
  padding: 8px;
  background: #f5f7fa;
  border-radius: 4px;
}

.nav-info {
  font-size: 13px;
  color: #606266;
  min-width: 60px;
  text-align: center;
}

.editor-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.text-danger { color: #f56c6c; font-weight: bold; }

.delete-row-btn { display: inline-flex; align-items: center; gap: 2px; }
.delete-row-text { display: none; font-size: 12px; }
.delete-row-btn:hover .delete-row-text { display: inline; }

@media (max-width: 767px) {
  .page-header {
    flex-direction: column;
  }
  .header-actions {
    width: 100%;
  }
}
</style>
