<script setup lang="ts">
import { ref, watch, computed } from "vue";
import { KeyRound, ShieldCheck, Copy, Check, X } from "lucide-vue-next";
const props = defineProps<{
  version: string;
  port: number;
  online: boolean;
  schema?: string;
}>();
const emit = defineEmits<{ changed: [] }>();
const status = ref(""),
  mode = ref(""),
  pass = ref(""),
  repeat = ref(""),
  message = ref(""),
  problem = ref(""),
  pending = ref(false),
  agree = ref(false);
const key = computed(() => "ds.heidi." + props.version + "." + props.port);
const session = ref("DevStack"),
  auto = ref(false);
function persist() {
  localStorage.setItem(key.value, auto.value ? session.value : "");
}
async function command(op: string, p = "") {
  const x = JSON.parse(
    await window.go.main.App.Command(["mysql-access", props.version, op, p]),
  );
  if (x.Error) throw new Error(x.Error);
  return x.Text;
}
async function run(fn: () => Promise<void>) {
  if (pending.value) return;
  pending.value = true;
  problem.value = message.value = "";
  try {
    await fn();
  } catch (e) {
    problem.value = String(e);
  } finally {
    pending.value = false;
  }
}
async function check() {
  status.value = await command("check");
}
watch(
  () => [props.version, props.port, props.online],
  () => {
    const v = localStorage.getItem(key.value);
    auto.value = !!v;
    session.value = v || "DevStack";
    status.value = "";
    problem.value = message.value = "";
    close();
    if (props.online) void run(check);
  },
  { immediate: true },
);
function close() {
  mode.value = pass.value = repeat.value = "";
  agree.value = false;
}
async function save() {
  if (!agree.value || pending.value) return;
  const choice = mode.value,
    secret = pass.value;
  close();
  await run(async () => {
    message.value = await command(choice, secret);
    auto.value = false;
    persist();
    await check();
    emit("changed");
  });
}
async function copy() {
  await run(async () => {
    const result = JSON.parse(
      await window.go.main.App.Database(
        JSON.stringify({ Action: "env", Schema: props.schema }),
      ),
    );
    message.value = result.Text;
  });
}
</script>
<template>
  <details class="panel mt-3 px-4 py-3" :open="!!problem || !!message">
    <summary class="cursor-pointer font-semibold">
      Mật khẩu & kết nối · MySQL {{ version }}
      <span
        class="badge ml-2"
        style="display: inline-flex"
        :style="
          status === 'empty' ? { background: '#fff0cc', color: '#805307' } : {}
        "
        >{{
          !online
            ? "Đang tắt"
            : status === "empty"
              ? "Không mật khẩu"
              : status === "protected"
                ? "Có mật khẩu"
                : "Chưa xác minh"
        }}</span
      >
    </summary>
    <p class="mt-3">
      <code>root@127.0.0.1</code> · cổng {{ port }}. Chỉ thay đổi cho MySQL cục
      bộ của DevStack.
    </p>
    <fieldset :disabled="!online || pending" class="flex flex-wrap gap-2">
      <button
        class="outline"
        @click="
          run(async () => {
            await check();
            message = 'Đăng nhập thành công';
          })
        "
      >
        <ShieldCheck />Kiểm tra
      </button>
      <button class="primary" @click="mode = 'set'">
        <KeyRound />{{ status === "empty" ? "Bật mật khẩu" : "Đổi mật khẩu" }}
      </button>
      <button class="outline" @click="mode = 'generate'">Tạo ngẫu nhiên</button>
      <button
        v-if="status === 'protected'"
        class="plain text-red-700"
        @click="mode = 'disable-local-confirmed'"
      >
        Tắt mật khẩu
      </button>
      <button
        v-if="schema"
        title="Chép cả mật khẩu root vào clipboard"
        class="outline"
        @click="mode = 'copy'"
      >
        <Copy />Sao chép .env
      </button>
    </fieldset>
    <p v-if="status === 'empty'" class="result warn">
      Ứng dụng khác trên máy có thể đăng nhập root mà không cần mật khẩu.
    </p>
    <label class="flex items-center gap-2 mt-4"
      ><input type="checkbox" v-model="auto" @change="persist" />Tự kết nối khi
      mở HeidiSQL</label
    >
    <template v-if="auto && status !== 'empty'">
      <label class="mt-2"
        >Tên phiên đã lưu trong HeidiSQL<input
          maxlength="48"
          v-model.trim="session"
          @change="persist"
          placeholder="DevStack"
      /></label>
      <p class="mt-2">
        Lưu phiên trong HeidiSQL một lần với đúng cổng và mật khẩu. Dùng tên gồm
        chữ Latin, số, dấu _. Khi đổi mật khẩu hãy cập nhật phiên này.
      </p>
    </template>
    <p class="result warn" v-if="problem">{{ problem }}</p>
    <p v-if="message" class="result">{{ message }}</p>
  </details>
  <div class="shade" v-if="mode">
    <form
      class="modal"
      @submit.prevent="mode === 'copy' ? (close(), copy()) : save()"
    >
      <div class="heading">
        <h2>
          {{
            mode === "copy"
              ? "Sao chép .env"
              : mode === "set"
                ? "Đặt mật khẩu root"
                : mode === "generate"
                  ? "Tạo mật khẩu mới"
                  : "Tắt mật khẩu root"
          }}
        </h2>
        <button class="icon" type="button" @click="close"><X /></button>
      </div>
      <p v-if="mode === 'copy'">
        Clipboard và lịch sử đồng bộ có thể lưu mật khẩu root. Chỉ dán vào dự án
        cục bộ tin cậy.
      </p>
      <template v-else>
        <p class="mt-3">
          MySQL {{ version }} · 127.0.0.1:{{ port }}. Thay đổi có hiệu lực ngay.
          Hãy cập nhật các ứng dụng đang kết nối.
        </p>
        <template v-if="mode === 'set'"
          ><label
            >Mật khẩu mới<input
              type="password"
              v-model="pass"
              required
              autocomplete="new-password"
              minlength="12"
              maxlength="64"
          /></label>
          <p>12–64 ký tự gồm chữ Latin, số hoặc !@%_.+=:-</p>
          <label
            >Nhập lại<input
              type="password"
              v-model="repeat"
              autocomplete="new-password"
              required
          /></label>
          <p v-if="repeat && repeat !== pass" class="text-red-700">
            Hai mật khẩu chưa khớp.
          </p></template
        >
        <p v-if="mode === 'disable-local-confirmed'" class="result warn mb-4">
          Mọi chương trình trên máy có thể đọc, sửa hoặc xóa toàn bộ dữ liệu
          MySQL. Chỉ dùng trên máy phát triển riêng.
        </p>
        <label
          ><input type="checkbox" required v-model="agree" /> Tôi xác nhận thay
          đổi tài khoản root</label
        >
      </template>
      <div class="flex justify-end gap-2">
        <button class="plain" type="button" @click="close">Hủy</button
        ><button
          :disabled="pending || (mode === 'set' && repeat !== pass)"
          class="primary"
        >
          <Check />Xác nhận
        </button>
      </div>
    </form>
  </div>
</template>
