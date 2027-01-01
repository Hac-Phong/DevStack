<script setup lang="ts">
import { phpSites, sharedPHP, groupPrompt } from "./phpGroup";
import { ref, computed, onMounted } from "vue";
import {
  Play,
  Square,
  ScrollText,
  ArrowRight,
  Check,
  Download,
} from "lucide-vue-next";
const props = defineProps<{
  page: number;
  data: any;
  running: number;
  busy: string;
  act: (title: string, ...args: string[]) => Promise<boolean>;
}>();
const emit = defineEmits<{ nav: [page: number]; log: [id: string] }>();
const api = window.go.main.App,
  c = props.data.Config;
const packages = (k: string) =>
  props.data.Packages.filter((p: any) => p.Kind === k);
const installed = (k: string) => packages(k).filter((p: any) => p.Installed);
const saved: string[] = props.data.Policy?.Auto || [];
const auto = ref<string[]>(props.data.Services?.filter((s: any) =>
  saved.includes(s.ID) || s.Members?.some((name: string) => saved.includes("php-" + name))
).map((s: any) => s.ID) || []),
  resume = ref(!!props.data.Policy?.Resume),
  recover = ref(!!props.data.Policy?.Recover);
const pending = ref(false),
  info = ref(""),
  problem = ref(""),
  startup = ref(""),
  q = ref(""),
  grid = ref<any>({}),
  dbName = ref(""),
  db = ref(""),
  confirm = ref(""),
  confirmation = ref<() => Promise<void>>();
const blocked = computed(() => !!props.busy || pending.value);
function toggleService(s: any) {
  if (s.State === "missing") return emit("nav", 2);
  const toggle = async () => {
    await props.act("Dịch vụ " + s.ID, s.PID ? "stop" : "start", s.ID);
  };
  if (s.PID && sharedPHP(s)) return ask(groupPrompt(s, "stop"), toggle);
  return toggle();
}
function ask(text: string, action: () => Promise<void>) {
  confirmation.value = action;
  confirm.value = text;
}
async function run(fn: () => Promise<string>) {
  if (blocked.value) return;
  pending.value = true;
  info.value = "";
  problem.value = "";
  try {
    info.value = await fn();
  } catch (e) {
    problem.value = String(e);
  } finally {
    pending.value = false;
  }
}
const dbs = [
  ["mariadb", "MariaDB", 3307],
  ["postgres", "PostgreSQL", 5432],
  ["redis", "Redis", 6379],
  ["mongodb", "MongoDB", 27017],
] as const;
const engines = ref<Record<string, { Version: string; Port: number }>>({});
for (const [k, _, port] of dbs)
  engines.value[k] = { ...(c.Engines?.[k] || { Version: "", Port: port }) };
const active = computed(() =>
  dbs.filter(([k]) => props.data.Config.Engines?.[k]?.Version),
);
db.value = active.value[0]?.[0] || "";
const current = computed(() =>
  props.data.Services?.find((s: any) => s.ID === db.value),
);
async function saveDB() {
  const Engines = Object.fromEntries(
    Object.entries(engines.value).filter(([_, v]) => v.Version),
  );
  if (await props.act("Lưu dịch vụ", "settings", JSON.stringify({ Engines })))
    db.value = Object.keys(Engines)[0] || "";
}
function client() {
  const kind = db.value;
  run(async () => {
    if (kind === "mariadb")
      return (
        JSON.parse(await api.Database(JSON.stringify({ Action: "heidi" })))
          .Text || "Đã mở HeidiSQL"
      );
    const err = await api.Open("pgadmin");
    if (err) throw Error(err);
    return "Đã mở pgAdmin. Kết nối 127.0.0.1 theo cổng đã chọn.";
  });
}
function tool(op: string) {
  const kind = db.value,
    name = kind === "redis" ? "" : dbName.value.trim();
  const execute = () =>
    run(async () => (await api.DBTools(kind, op, name)) || "Hoàn tất");
  if (op === "restore")
    ask(
      "Phục hồi " +
        kind +
        " " +
        name +
        " có thể thay đổi dữ liệu. Hãy sao lưu trước và chỉ chọn tệp tin cậy.",
      execute,
    );
  else if (op === "env")
    ask(
      "Chép cấu hình có mật khẩu quản trị vào clipboard của Windows? Chỉ dùng trên máy phát triển riêng.",
      execute,
    );
  else void execute();
}
function sqlite(choose: boolean) {
  run(async () => {
    const g = JSON.parse(await api.SQLite(choose, choose ? "" : q.value));
    if (g.Text) {
      grid.value = g;
      if (choose) q.value = "";
    }
    return "";
  });
}
const web = ref(c.Web || "caddy"),
  upstream = ref(c.Upstream || 19080),
  ip = ref(c.LANIP || ""),
  lanPort = ref(c.LANPort || 8088),
  project = ref(c.LANProject || "");
const version = computed(() =>
  web.value === "caddy" ? c.Caddy : packages(web.value)[0]?.Version || "",
);
function saveWeb() {
  const params = {
    Web: web.value,
    WebVersion: web.value === "caddy" ? "" : version.value,
    Upstream: upstream.value,
    LANProject: project.value,
    LANIP: project.value ? ip.value.trim() : "",
    LANPort: lanPort.value,
  };
  const save = async () => {
    await props.act("Lưu máy chủ web", "settings", JSON.stringify(params));
  };
  if (project.value)
    ask(
      "Cho phép thiết bị truy cập " +
        project.value +
        " qua HTTP tại " +
        params.LANIP +
        ":" +
        lanPort.value +
        "? Chỉ bật trên mạng riêng tin cậy.",
      save,
    );
  else void save();
}
const php = ref(
    installed("php").find((p: any) => p.Version === c.LocalPHP)?.Version ||
      installed("php")[0]?.Version ||
      "",
  ),
  opts = ref<any>(),
  dll = ref("redis");
async function loadPHP() {
  opts.value = undefined;
  if (!php.value) return;
  await run(async () => {
    const r = JSON.parse(await api.Command(["php-settings", php.value]));
    if (r.Error) throw Error(r.Error);
    const o = JSON.parse(r.Text);
    o.Extensions ??= [];
    o.Available ??= [];
    opts.value = o;
    return "";
  });
}
async function store(reset = false) {
  if (
    await props.act(
      "Kiểm tra và lưu PHP",
      "php-settings",
      php.value,
      reset ? "reset" : JSON.stringify(opts.value),
    )
  )
    await loadPHP();
}
async function addDLL() {
  await run(() => api.Extension(php.value, dll.value));
  if (!problem.value) {
    const msg = info.value;
    await loadPHP();
    info.value = msg;
  }
}
function setStartup(mode: string) {
  run(async () => {
    startup.value = await api.Startup(mode);
    return "";
  });
}
function elapsed(t: number) {
  return (
    Math.floor(t / 3600) +
    "h " +
    Math.floor((t % 3600) / 60) +
    "m " +
    (t % 60) +
    "s"
  );
}
onMounted(() => {
  if (props.page === 7) setStartup("status");
  if (props.page === 10) void loadPHP();
});
</script>
<template>
  <div class="manage">
    <div class="flex items-center gap-2 mb-4">
      <span class="sub" v-if="page === 7"
        >Tự chạy khi mở DevStack · CPU tính theo một lõi</span
      >
      <span class="sub" v-else-if="page === 10"
        >PHP mặc định · {{ data.Config.LocalPHP }}</span
      >
      <span class="sub" v-else
        >Dừng dịch vụ trước khi đổi cấu hình. Cài các gói đã chọn bằng “Chạy tất
        cả”.</span
      >
      <button class="outline ml-auto" @click="emit('nav', 2)">
        <Download />Kho gói
      </button>
    </div>
    <template v-if="page === 7">
      <div class="panel">
        <div class="px-4 py-3 border-b" v-for="s in data.Services" :key="s.ID">
          <div class="flex gap-3 items-center">
            <input
              type="checkbox"
              v-model="auto"
              :value="s.ID"
              :aria-label="'Tự chạy ' + s.ID"
              :disabled="resume"
            />
            <div class="min-w-0 grow">
              <strong>{{ s.ID }}</strong> · {{ s.Version }}
              <details v-if="sharedPHP(s)" class="sub break-words">
                <summary class="cursor-pointer">PHP dùng chung · {{ phpSites(s).length }} site</summary>
                {{ phpSites(s).join(", ") }}
              </details>
              <div v-if="s.Kind === 'php'" class="sub">
                {{ s.PIDs?.length || 0 }}/{{ s.MaxWorkers }} worker · {{ s.BusyWorkers }} bận ·
                {{ s.Requests }} yêu cầu · {{ s.Restarts }} lần khôi phục
                <div v-if="s.Detail">{{ s.Detail }}</div>
              </div>
              <div class="sub">
                Cổng {{ s.Ports.join(" / ") }}
                {{ s.PID ? " · PID " + s.PIDs.join(" / ") : "" }}
              </div>
            </div>
            <div v-if="s.PID" class="mono text-right">
              CPU {{ (s.CPU || 0).toFixed(1) }}% ·
              {{ (s.RAM / 1048576).toFixed(1) }} MB
              <div class="sub">{{ elapsed(s.Seconds) }}</div>
            </div>
            <span v-else class="badge" :class="s.State">{{
              s.State === "missing"
                ? "Thiếu gói"
                : s.State === "conflict"
                  ? "Trùng cổng"
                  : "Đã dừng"
            }}</span>
            <button class="icon" title="Nhật ký" @click="emit('log', s.ID)">
              <ScrollText />
            </button>
            <button
              class="outline"
              :disabled="blocked"
              @click="toggleService(s)"
            >
              <Square v-if="s.PID" /><Download
                v-else-if="s.State === 'missing'"
              /><Play v-else />
            </button>
          </div>
          <div v-if="s.Detail" class="mt-2 text-sm break-words">
            {{ s.Detail }} {{ s.Owner }}
          </div>
          <button
            class="outline mt-2"
            v-if="s.Suggest"
            :disabled="blocked"
            @click="
              act(
                'Đổi cổng',
                'port',
                s.ID,
                String(s.BusyPort),
                String(s.Suggest),
              )
            "
          >
            Đổi {{ s.BusyPort }} <ArrowRight /> {{ s.Suggest }}
          </button>
        </div>
      </div>
      <h3>Khởi động và phục hồi</h3>
      <div class="panel pad">
        <label class="flex items-center gap-2"
          ><input type="checkbox" v-model="resume" />Mở lại các dịch vụ chạy khi
          thoát lần trước thay cho danh sách đã chọn</label
        >
        <label class="flex items-center gap-2"
          ><input type="checkbox" v-model="recover" />Thử chạy lại tối đa 3 lần
          khi tiến trình thoát bất ngờ</label
        >
        <p v-if="data.AutoMySQL && !resume">
          MySQL cũng tự chạy theo tùy chọn trong Cài đặt.
        </p>
        <div class="flex gap-2 flex-wrap">
          <button
            class="primary"
            :disabled="blocked"
            @click="
              act(
                'Lưu chính sách',
                'policy',
                JSON.stringify({
                  Auto: auto,
                  Resume: resume,
                  Recover: recover,
                }),
              )
            "
          >
            <Check />Lưu chính sách
          </button>
          <button
            class="outline"
            :disabled="blocked || !startup"
            @click="setStartup(startup === 'on' ? 'off' : 'on')"
          >
            {{ startup === "on" ? "Tắt" : "Bật" }} mở DevStack cùng Windows
          </button>
        </div>
      </div>
    </template>
    <template v-if="page === 8">
      <div class="panel pad">
        <div v-for="[k, label] in dbs" :key="k" class="engineRow">
          <strong>{{ label }}</strong>
          <select v-model="engines[k].Version" :aria-label="label">
            <option value="">Không dùng</option>
            <option v-for="p in packages(k)" :value="p.Version">
              {{ p.Version }} · {{ p.Installed ? "đã cài" : "cần tải" }}
            </option>
          </select>
          <input
            type="number"
            v-model.number="engines[k].Port"
            min="1"
            max="65535"
            :aria-label="'Cổng ' + label"
            :disabled="!engines[k].Version"
          />
        </div>
        <div class="flex gap-2 mt-3">
          <button
            class="primary"
            :disabled="blocked || !!running"
            @click="saveDB"
          >
            Lưu dịch vụ</button
          ><button class="outline" @click="emit('nav', 6)">
            Quản lý MySQL
          </button>
        </div>
      </div>
      <template v-if="active.length">
        <h3>Công cụ dữ liệu</h3>
        <div class="panel pad">
          <div class="grid grid-cols-2 gap-3">
            <select
              v-model="db"
              @change="
                info = '';
                problem = '';
                dbName = '';
              "
            >
              <option v-for="[k, label] in active" :value="k">
                {{ label }} · {{ data.Config.Engines[k].Port }}
              </option>
            </select>
            <input
              v-if="db !== 'redis'"
              v-model="dbName"
              placeholder="Tên database ứng dụng"
            />
          </div>
          <p v-if="db === 'redis'">
            Dừng Redis trước khi phục hồi snapshot RDB.
          </p>
          <p v-else>
            Nhập tên database khi tạo, sao lưu hoặc phục hồi. Nên phục hồi vào
            database trống.
          </p>
          <div class="flex gap-2 flex-wrap">
            <button
              v-for="[op, label] in [
                ['ping', 'Kiểm tra'],
                ['list', 'Danh sách'],
                ['create', 'Tạo'],
                ['env', 'Chép .env'],
                ['backup', 'Sao lưu'],
                ['restore', 'Phục hồi'],
              ]"
              v-show="db !== 'redis' || op !== 'create'"
              class="outline"
              :disabled="
                blocked ||
                (db === 'redis' && op === 'restore'
                  ? !!current?.PID
                  : !current?.PID)
              "
              @click="tool(op)"
            >
              {{ label }}
            </button>
            <button
              v-if="db === 'postgres' || db === 'mariadb'"
              @click="client"
              class="outline"
              :disabled="blocked"
            >
              {{ db === "postgres" ? "Mở pgAdmin" : "Mở HeidiSQL" }}
            </button>
            <button
              class="primary"
              v-if="!current?.PID"
              @click="emit('nav', 0)"
            >
              Tổng quan
            </button>
          </div>
        </div></template
      >
      <h3>SQLite · chỉ đọc</h3>
      <div class="panel pad">
        <div class="flex gap-2 items-center">
          <button class="outline" @click="sqlite(true)" :disabled="blocked">
            Mở SQLite</button
          >{{ grid.Text }}
        </div>
        <template v-if="grid.Text"
          ><div class="flex gap-2 mt-3">
            <input
              v-model="q"
              placeholder="SELECT … · để trống để xem danh mục"
              @keyup.enter="sqlite(false)"
            /><button
              class="primary"
              @click="sqlite(false)"
              :disabled="blocked"
            >
              Đọc
            </button>
          </div>
          <div class="overflow-auto max-h-80 mt-3">
            <table>
              <thead>
                <tr>
                  <th v-for="col in grid.Columns">{{ col }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in grid.Rows">
                  <td v-for="v in row">{{ v ?? "NULL" }}</td>
                </tr>
              </tbody>
            </table>
          </div></template
        >
      </div>
    </template>
    <template v-if="page === 9">
      <div class="panel pad">
        <label
          >Máy chủ HTTP · cổng {{ c.HTTP
          }}<select v-model="web">
            <option value="caddy">Caddy</option>
            <option value="nginx">Nginx</option>
            <option value="apache">Apache</option>
          </select></label
        >
        <label v-if="web !== 'caddy'"
          >Cổng Caddy nội bộ<input
            type="number"
            min="1"
            max="65535"
            v-model.number="upstream"
        /></label>
        <p>
          {{
            web === "caddy"
              ? "Caddy trực tiếp phục vụ HTTP và HTTPS."
              : "HTTP qua " +
                web +
                " " +
                version +
                " rồi chuyển tiếp tới Caddy. HTTPS và định tuyến dự án vẫn do Caddy xử lý."
          }}
        </p>
        <button class="outline" @click="emit('nav', 1)">
          Tên miền và đường dẫn localhost
        </button>
      </div>
      <h3>Chia sẻ trong mạng LAN</h3>
      <div class="panel pad">
        <label
          >Dự án cho phép truy cập<select v-model="project">
            <option value="">Tắt chia sẻ</option>
            <option v-for="p in c.Projects" :value="p.Name">
              {{ p.Name }}
            </option>
          </select></label
        >
        <div class="grid grid-cols-2 gap-3" v-if="project">
          <label
            >IPv4 riêng của máy<input
              v-model="ip"
              placeholder="192.168.1.12" /></label
          ><label
            >Cổng HTTP<input type="number" v-model.number="lanPort"
          /></label>
        </div>
        <p>
          Không tự mở tường lửa. Chỉ chia sẻ ứng dụng thử nghiệm trên mạng tin
          cậy. Tránh để lộ trang debug hoặc dữ liệu thật.
        </p>
        <button
          class="primary"
          :disabled="blocked || !!running"
          @click="saveWeb"
        >
          Lưu máy chủ web
        </button>
      </div>
    </template>
    <template v-if="page === 10">
      <div v-if="!php" class="panel empty">
        Cài PHP trong Kho gói để cấu hình.
      </div>
      <template v-else>
        <div class="panel pad">
          <div class="flex gap-3">
            <select v-model="php" @change="loadPHP" :disabled="blocked">
              <option v-for="p in installed('php')" :value="p.Version">
                PHP {{ p.Version }}
              </option>
            </select>
            <button
              class="primary shrink-0"
              :disabled="blocked || php === data.Config.LocalPHP"
              @click="act('Đổi PHP', 'switch-php', php)"
            >
              Đặt mặc định
            </button>
          </div>
          <p>
            Áp dụng cho localhost và terminal mới. Dự án giữ phiên bản riêng.
            PHP dùng thư mục <code>DevStack/tmp</code> cho tệp tải lên.
            Sau khi cập nhật, khởi động lại cả <code>php artisan serve</code> nếu đang chạy.
          </p>
          <template v-if="opts">
            <div class="grid grid-cols-3 gap-3">
              <label
                v-for="[key, label] in [
                  ['Memory', 'Bộ nhớ'],
                  ['Upload', 'Tải lên'],
                  ['Post', 'POST'],
                  ['Zone', 'Múi giờ'],
                ]"
                >{{ label }}<input v-model="opts[key]"
              /></label>
              <label
                >Thời gian chạy (giây)<input
                  type="number"
                  v-model.number="opts.Seconds"
              /></label>
            </div>
            <div class="flex gap-5">
              <label class="flex items-center gap-2"
                ><input type="checkbox" v-model="opts.Show" />Hiện lỗi</label
              ><label class="flex items-center gap-2"
                ><input type="checkbox" v-model="opts.Cache" />OPcache</label
              >
            </div>
            <h3>Extension</h3>
            <div class="grid grid-cols-3 gap-1">
              <label
                class="flex items-center gap-2"
                v-for="x in opts.Available.filter(
                  (x: string) => x !== 'opcache',
                )"
                ><input
                  type="checkbox"
                  v-model="opts.Extensions"
                  :value="x"
                />{{ x }}</label
              >
            </div>
            <p>Lưu rồi khởi động lại các dịch vụ PHP dùng phiên bản này.</p>
            <div class="flex gap-2">
              <button class="primary" :disabled="blocked" @click="store()">
                Kiểm tra và lưu
              </button>
              <button
                class="outline"
                :disabled="blocked"
                @click="
                  ask('Khôi phục thiết lập PHP mặc định cho ' + php + '?', () =>
                    store(true),
                  )
                "
              >
                Khôi phục mặc định
              </button>
            </div>
          </template>
        </div>
        <h3>Thêm DLL x64 NTS</h3>
        <div class="panel pad">
          <p>
            Chỉ chọn DLL tin cậy tương thích PHP {{ php }}. Việc thêm DLL sẽ nạp
            lại biểu mẫu. Lưu chỉnh sửa trước.
          </p>
          <div class="flex gap-2">
            <select v-model="dll">
              <option>redis</option>
              <option>imagick</option>
              <option>xdebug</option></select
            ><button
              class="outline shrink-0"
              :disabled="blocked"
              @click="addDLL"
            >
              Chọn DLL
            </button>
          </div>
        </div>
      </template>
    </template>
    <div
      v-if="pending || info || problem"
      class="feedback panel pad"
      :class="{ warn: problem }"
    >
      <button
        v-if="!pending"
        class="plain float-right"
        @click="
          problem = '';
          info = '';
        "
      >
        Đóng</button
      >{{ pending ? "Đang xử lý…" : problem || info }}
    </div>
    <div class="shade" v-if="confirm">
      <div class="modal">
        <h2>Xác nhận</h2>
        <p>{{ confirm }}</p>
        <div class="flex gap-2 justify-end">
          <button class="outline" @click="confirm = ''">Hủy</button
          ><button
            class="primary"
            @click="
              confirm = '';
              confirmation?.();
            "
          >
            Đồng ý
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
<style scoped>
.engineRow {
  display: grid;
  grid-template-columns: 1fr 1.6fr 110px;
  gap: 14px;
  align-items: center;
  margin-bottom: 12px;
}
.feedback {
  position: sticky;
  bottom: 8px;
  margin-top: 14px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 240px;
  overflow: auto;
  box-shadow: 0 4px 24px #08263722;
  border-left: 4px solid #14b8a6;
}
.feedback.warn {
  border-color: #c6432e;
}
th,
td {
  text-align: left;
  white-space: pre;
  padding: 6px 12px;
  border-bottom: 1px solid #819ba755;
}
.manage input:not([type="checkbox"]),
.manage select {
  width: 100%;
  min-width: 0;
}
</style>
