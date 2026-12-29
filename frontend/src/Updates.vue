<script lang="ts">
export type UpdateInfo = {
  Current: string; Tag: string; Notes: string; Digest: string; Size: number; Available: boolean;
};
</script>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { CheckCircle, CircleAlert, Download, LoaderCircle, RefreshCw, ShieldCheck } from "lucide-vue-next";
defineProps<{ result: string; busy: boolean }>();
const emit = defineEmits<{ available: [tag: string]; installing: [active: boolean] }>();
const api = window.go.main.App;
const channel = ref(localStorage.getItem("ds-channel") || "");
const automatic = ref(localStorage.getItem("ds-auto-check") !== "off");
const version = ref(""), checked = ref(""), error = ref("");
const info = ref<UpdateInfo>();
const notes = computed(() => (info.value?.Notes || "").split("\nTải **")[0]
  .replace(/^#+\s+/gm, "").replace(/\*\*|\x60/g, "").trim());
const checking = ref(false), confirming = ref(false), installing = ref(false);
let timer: number;
async function check() {
  if (checking.value || installing.value || confirming.value) return;
  checking.value = true;
  error.value = "";
  info.value = undefined;
  emit("available", "");
  try {
    const data = await api.CheckUpdate(channel.value);
    info.value = data;
    checked.value = new Date().toLocaleString("vi-VN");
    emit("available", data.Available ? data.Tag : "");
  } catch (e) { error.value = String(e); }
  finally { checking.value = false; }
}
function choose() {
  localStorage.setItem("ds-channel", channel.value);
  void check();
}
function toggle() {
  localStorage.setItem("ds-auto-check", automatic.value ? "on" : "off");
  if (automatic.value) void check();
}
onMounted(async () => {
  version.value = await api.UpdateVersion();
  if (!["stable", "beta"].includes(channel.value))
    channel.value = version.value.includes("-") ? "beta" : "stable";
  if (automatic.value) void check();
  timer = window.setInterval(() => { if (automatic.value) void check(); }, 6 * 3600 * 1000);
});
onBeforeUnmount(() => clearInterval(timer));
async function install() {
  if (!info.value?.Available || installing.value) return;
  confirming.value = false;
  installing.value = true;
  emit("installing", true);
  error.value = "";
  try {
    await api.InstallUpdate(channel.value, info.value.Tag, info.value.Digest);
  } catch (e) {
    error.value = String(e);
    installing.value = false;
    emit("installing", false);
  }
}
</script>

<template>
  <div class="updates">
    <p class="result mb-4" v-if="result">{{ result }}</p>
    <div class="panel pad">
      <div class="flex flex-wrap gap-5 items-center">
        <div class="mr-auto">
          <div class="sub">Phiên bản hiện tại · Windows x64</div>
          <h2 class="mt-1">DevStack {{ version }}</h2>
        </div>
        <div>
          <div class="sub">Kênh phát hành</div>
          <select v-model="channel" aria-label="Kênh phát hành" @change="choose" :disabled="checking || installing">
            <option value="stable">Stable · Chính thức</option>
            <option value="beta">Beta · Gồm bản thử nghiệm</option>
          </select>
        </div>
        <button class="outline self-end" @click="check" :disabled="checking || installing">
          <RefreshCw :class="{ 'animate-spin': checking }"/> {{ checking ? "Đang kiểm tra…" : "Kiểm tra ngay" }}
        </button>
      </div>
      <label class="flex items-center gap-2 mt-5">
        <input type="checkbox" v-model="automatic" @change="toggle" :disabled="installing"/>
        Tự kiểm tra khi mở ứng dụng và mỗi 6 giờ
      </label>
      <p class="sub mt-2">Chỉ cài đặt khi bạn xác nhận. Chuyển kênh không hạ phiên bản.</p>
    </div>
    <div class="panel pad mt-4" aria-live="polite">
      <div v-if="error" class="result warn"><CircleAlert /> {{ error }}</div>
      <div v-else-if="checking" class="flex items-center gap-2"><LoaderCircle class="animate-spin"/> Đang đọc GitHub Releases…</div>
      <div v-else-if="!info">Chọn “Kiểm tra ngay” để tìm bản cập nhật.</div>
      <template v-if="info">
        <div class="flex items-center gap-3 flex-wrap">
          <span class="badge" :class="info.Available ? 'missing' : 'running'">
            <Download v-if="info.Available"/><CheckCircle v-else/>
            {{ info.Available ? "Có bản mới" : info.Tag ? "Không có bản mới hơn" : "Chưa có bản phát hành trên kênh này" }}
          </span>
          <strong>{{ info.Tag }}</strong>
          <span v-if="info.Size" class="sub">{{ (info.Size / 1048576).toFixed(2) }} MiB</span>
          <button v-if="info.Available" class="primary ml-auto" :disabled="busy || installing" @click="confirming = true">
            <Download/> Cập nhật ngay
          </button>
        </div>
        <p class="sub mt-3">Đã kiểm tra lúc {{ checked }} · Hac-Phong/DevStack</p>
        <div v-if="notes" class="notes">{{ notes }}</div>
      </template>
    </div>
    <p class="sub flex items-center gap-2 mt-4"><ShieldCheck/> Xác minh SHA-256 trước khi cài. Bản cũ được lưu trong thư mục updates.</p>
    <div class="shade" v-if="confirming || installing">
      <div class="modal panel" role="dialog" aria-modal="true" aria-label="Xác nhận cập nhật">
        <h2>DevStack {{ info?.Tag }}</h2>
        <p v-if="installing" class="flex items-center gap-3 mt-4"><LoaderCircle class="animate-spin"/> Đang tải và xác minh bản cập nhật. Vui lòng giữ ứng dụng mở.</p>
        <template v-else>
          <p class="mt-4">Hãy lưu công việc trong Terminal. DevStack sẽ dừng dịch vụ, đóng các tab Terminal, sao lưu tệp ứng dụng rồi mở lại theo chính sách khởi động.</p>
          <p class="mt-3 sub">Dự án, dữ liệu, cấu hình và gói đã cài được giữ nguyên. Nếu cài đặt thất bại, DevStack sẽ thử khôi phục bản trước.</p>
          <div class="flex justify-end gap-2 mt-5">
            <button class="plain" @click="confirming = false">Để sau</button>
            <button class="primary" @click="install" :disabled="busy">Cài đặt và mở lại</button>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
.notes { margin-top: 16px; border-top: 1px solid #91a6ab55; padding-top: 16px; line-height: 1.65; font-size: 13px; white-space: pre-wrap; overflow-wrap: anywhere; }
.updates p { overflow-wrap: anywhere; }
.updates svg { width: 17px; height: 17px; flex-shrink: 0; }
</style>
