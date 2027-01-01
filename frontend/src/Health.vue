<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { ArrowUpRight, CircleAlert, CircleCheck, Download, LoaderCircle, RefreshCw, TriangleAlert } from "lucide-vue-next";

type Check = {
  Kind: string;
  Version: string;
  Service: string;
  Status: "ok" | "warning" | "error";
  Code: string;
  Detail: string;
};
const emit = defineEmits<{
  nav: [page: number];
  log: [name: string];
  open: [target: string];
}>();
const rows = ref<Check[]>([]);
const busy = ref(false), saving = ref(false), issuesOnly = ref(false);
const message = ref(""), error = ref(""), stamp = ref("");
const statuses = {
  error: { icon: CircleAlert, label: "Lỗi", rank: 0 },
  warning: { icon: TriangleAlert, label: "Cảnh báo", rank: 1 },
  ok: { icon: CircleCheck, label: "Đạt", rank: 2 },
};
const names: Record<string,string> = { config: "Cấu hình", folders: "Quyền thư mục", disk: "Dung lượng trống" };
function title(c: Check) {
  if (c.Kind === "upload") return ["Tải tệp PHP", c.Version, c.Service].filter(Boolean).join(" · ");
  if (c.Kind === "domain") return "Tên miền cục bộ";
  if (c.Kind === "tls") return "Chứng chỉ HTTPS";
  if (names[c.Kind]) return names[c.Kind];
  if (c.Kind === "php" && !["running","stopped","conflict","unhealthy"].includes(c.Code)) {
    return ["PHP", c.Version, "·", c.Service || "Cấu hình chung"].join(" ");
  }
  return c.Service + " " + c.Version;
}
const issues = computed(() => rows.value.filter(c => c.Status !== "ok"));
const visible = computed(() => issuesOnly.value ? issues.value : rows.value);
async function check() {
  busy.value = true;
  error.value = message.value = "";
  try {
    const result = JSON.parse(await window.go.main.App.Command(["health"]));
    if (!result.Checks?.length) throw Error(result.Error || "Hãy khởi động lại bộ quản lý ds.exe.");
    rows.value = (result.Checks as Check[]).sort((a,b) => statuses[a.Status].rank - statuses[b.Status].rank);
    stamp.value = new Date().toLocaleTimeString("vi-VN");
    if (!issues.value.length) issuesOnly.value = false;
  } catch (e) {
    error.value = String(e);
    rows.value = [];
  } finally { busy.value = false; }
}
async function save() {
  saving.value = true;
  message.value = error.value = "";
  try {
    if (await window.go.main.App.SaveHealthReport()) message.value = "Đã lưu báo cáo JSON.";
  } catch (e) { error.value = String(e); }
  finally { saving.value = false; }
}
onMounted(check);
</script>

<template>
  <div class="panel pad">
    <div class="flex items-center flex-wrap gap-3">
      <div class="mr-auto" aria-live="polite">
        <strong v-if="busy">Đang kiểm tra hệ thống…</strong>
        <strong v-else-if="rows.length">{{ rows.length - issues.length }}/{{ rows.length }} đạt · {{ issues.length }} cần chú ý</strong>
        <div class="sub mt-1" v-if="stamp && rows.length">Lần kiểm tra gần nhất · {{ stamp }}</div>
      </div>
      <button class="outline" @click="save" :disabled="busy || saving || !rows.length"><Download/>Xuất JSON</button>
      <button class="primary" @click="check" :disabled="busy || saving"><LoaderCircle v-if="busy" class="animate-spin"/><RefreshCw v-else/>Kiểm tra lại</button>
    </div>
    <p class="sub mt-3">Báo cáo chỉ ghi loại thành phần, phiên bản, trạng thái và mã kiểm tra. Tên dự án, đường dẫn và nhật ký được loại bỏ.</p>
    <p v-if="error || message" class="result mt-3" :class="{ warn: error }">{{ error || message }}</p>
  </div>
  <template v-if="rows.length">
    <div class="flex gap-2 my-4">
      <button :class="!issuesOnly ? 'primary' : 'outline'" @click="issuesOnly = false">Tất cả · {{ rows.length }}</button>
      <button :class="issuesOnly ? 'primary' : 'outline'" @click="issuesOnly = true" :disabled="!issues.length">Cần chú ý · {{ issues.length }}</button>
    </div>
    <div class="panel">
      <div v-for="(c,i) in visible" :key="i" class="row check">
        <span class="badge" :class="c.Status"><component :is="statuses[c.Status].icon" :size="14" />{{ statuses[c.Status].label }}</span>
        <div class="info">
          <strong>{{ title(c) }}</strong>
          <div class="sub mt-1">{{ c.Detail }}</div>
        </div>
        <div v-if="c.Status !== 'ok'" class="flex flex-wrap gap-2">
          <button v-if="['runtime','dll'].includes(c.Code)" class="outline" @click="emit('open','vc-runtime')" title="Tải từ Microsoft, sau đó chạy bộ cài và kiểm tra lại">Tải VC++ x64<ArrowUpRight/></button>
          <button v-else-if="c.Code === 'missing'" class="outline" @click="emit('nav',2)">Kho gói</button>
          <button v-else-if="c.Code === 'conflict' || c.Code === 'unhealthy'" class="outline" @click="emit('nav',7)">Dịch vụ</button>
          <button v-else-if="c.Kind === 'php' || c.Kind === 'upload'" class="outline" @click="emit('nav',10)">Cấu hình PHP</button>
          <button v-if="c.Kind==='domain'" class="plain" @click="emit('nav',1)">Dự án</button>
          <button v-if="c.Kind==='tls'" class="plain" @click="emit('nav',4)">Cài đặt HTTPS</button>
          <button v-if="c.Service" class="plain" @click="emit('log',c.Service)">Nhật ký</button>
        </div>
      </div>
    </div>
  </template>
</template>

<style scoped>
.check { padding: 15px 18px; gap: 14px; flex-wrap: wrap; }
.info { flex: 1 0 210px; overflow-wrap: anywhere; }
.badge { width: 102px; justify-content: center; gap: 5px; }
.ok { color: #096b51; background: #dff7ed; }
.warning { color: #995009; background: #fff1d9; }
.error { color: #ae2836; background: #ffe5e8; }
</style>
