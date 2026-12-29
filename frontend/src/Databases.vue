<script setup lang="ts">
import MySQLAccess from "./MySQLAccess.vue";
import { ref, watch, onBeforeUnmount, nextTick } from "vue";
import { EditorView, basicSetup } from "codemirror";
import { sql, MySQL } from "@codemirror/lang-sql";
import {
  Database,
  RotateCw,
  Pencil,
  Trash2,
  Plus,
  ArrowUpRight,
  ShieldCheck,
  ChevronRight,
  ChevronLeft,
  Play,
  Table2,
  X,
} from "lucide-vue-next";
const props = defineProps<{
  server: string;
  initial: string;
  online: boolean;
  heidi: boolean;
  mysqlVersion: string;
  mysqlPort: number;
  installHeidi: () => Promise<boolean>;
}>();
defineEmits(["packages", "services"]);
type Val = string | null;
type Grid = {
  Columns: string[] | null;
  Rows: Val[][] | null;
  More: boolean;
  Primary: string[] | null;
  Text: string;
  Canceled?: boolean;
};
const schema = ref(""),
  table = ref(""),
  dbs = ref<string[]>([]),
  tables = ref<string[]>([]),
  mode = ref("rows"),
  grid = ref<Grid>(),
  write = ref(false),
  err = ref(""),
  msg = ref(""),
  busy = ref(false),
  filter = ref(""),
  page = ref(0),
  sort = ref(""),
  desc = ref(false),
  editor = ref<HTMLElement>(),
  name = ref(""),
  format = ref("csv"),
  action = ref(""),
  row = ref<Val[]>(),
  fields = ref<{ key: string; value: string; nil: boolean; use: boolean }[]>(
    [],
  ),
  question = ref(""),
  sqlText = ref("SELECT VERSION() AS mysql_version;");
let view: EditorView | undefined;
const history = ref<string[]>([]),
  daily = ref(false),
  accounts = ref<Val[][]>([]),
  user = ref(""),
  pwd = ref(""),
  manage = ref(false);
async function schedule(op: string) {
  const db = schema.value;
  if (!db) return;
  const r = JSON.parse(
    await window.go.main.App.Command(["daily", props.mysqlVersion, db, op]),
  );
  if (db !== schema.value) return;
  if (r.Error) throw new Error(r.Error);
  daily.value = r.Text === "on";
  if (op !== "status")
    msg.value = daily.value
      ? "Sao lưu hằng ngày vào backups/" +
        props.mysqlVersion +
        "/" +
        db +
        " khi MySQL chạy. Tệp cũ được giữ lại."
      : "Đã tắt sao lưu tự động";
}
watch(schema, () => {
  daily.value = false;
  history.value = [];
  manage.value = false;
  accounts.value = [];
  if (schema.value && props.server === "mysql") schedule("status").catch((e) => (err.value = String(e)));
});
async function getUsers() {
  accounts.value = (await call("accounts")).Rows || [];
}
function users() {
  manage.value = !manage.value;
  if (manage.value) task(getUsers);
}
function setSQL(q: string) {
  if (mode.value !== "query") {
    sqlText.value = q;
    selectMode("query");
  } else if (view)
    view.dispatch({
      changes: { from: 0, to: view.state.doc.length, insert: q },
    });
}
function templateSQL(kind: string) {
  const ident = (v: string) =>
    String.fromCharCode(96) +
    v.replaceAll(String.fromCharCode(96), String.fromCharCode(96, 96)) +
    String.fromCharCode(96);
  const t = ident(table.value);
  const q =
    kind === "create-table"
      ? "CREATE TABLE new_table (\n  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,\n  name VARCHAR(255) NOT NULL,\n  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;"
      : kind === "add-column"
        ? "ALTER TABLE " + t + " ADD COLUMN new_column VARCHAR(255) NULL;"
        : "ALTER TABLE " + t + " RENAME COLUMN old_name TO new_name;";
  setSQL(q);
}
const modes = [
  ["rows", "Dữ liệu"],
  ["structure", "Cấu trúc"],
  ["keys", "Khóa"],
  ["query", "SQL"],
];
async function call(
  op: string,
  opts: Record<string, unknown> = {},
): Promise<Grid> {
  const payload = {
    Server: props.server,
    Action: op,
    Schema: schema.value,
    Table: table.value,
    Write: write.value,
    Page: page.value,
    Sort: sort.value,
    Desc: desc.value,
    Filter: filter.value,
    Format: format.value,
    ...opts,
  };
  const result = JSON.parse(
    await window.go.main.App.Database(JSON.stringify(payload)),
  );
  if (
    op === "query" &&
    sqlText.value.length < 8192 &&
    !/password|identified|secret|token|credential/i.test(sqlText.value)
  ) {
    history.value = [
      sqlText.value,
      ...history.value.filter((q) => q !== sqlText.value),
    ].slice(0, 30);
  }
  return result;
}
async function task(fn: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  err.value = "";
  msg.value = "";
  try {
    await fn();
  } catch (e) {
    err.value = String(e);
  } finally {
    busy.value = false;
  }
}
async function read() {
  grid.value = undefined;
  if (table.value && mode.value !== "query")
    grid.value = await call(mode.value);
}
function reset() {
  filter.value = "";
  sort.value = "";
  desc.value = false;
  page.value = 0;
  grid.value = undefined;
}
async function list() {
  reset();
  tables.value = [];
  table.value = "";
  if (!schema.value) return;
  const g = await call("tables");
  tables.value = (g.Rows || []).map((r) => String(r[0]));
  table.value = tables.value[0] || "";
  await read();
}
async function load() {
  const r = await call("schemas");
  dbs.value = (r.Rows || []).map((v) => String(v[0]));
  if (!dbs.value.includes(schema.value))
    schema.value = dbs.value.includes(props.initial)
      ? props.initial
      : dbs.value[0] || "";
  await list();
}
watch(
  () => props.online,
  (on) => {
    write.value = false;
    if (on) {
      mode.value = "rows";
      task(load);
    } else {
      reset();
      dbs.value = [];
      tables.value = [];
      schema.value = "";
      table.value = "";
    }
  },
  { immediate: true },
);
function switchTable(t: string) {
  table.value = t;
  mode.value = "rows";
  reset();
  task(read);
}
function selectMode(k: string) {
  if (mode.value === k) return;
  mode.value = k;
  reset();
  task(read);
}
watch(mode, async (m) => {
  if (view) {
    sqlText.value = view.state.doc.toString();
    view.destroy();
    view = undefined;
  }
  if (m === "query") {
    await nextTick();
    if (editor.value)
      view = new EditorView({
        doc: sqlText.value,
        extensions: [basicSetup, sql({ dialect: MySQL })],
        parent: editor.value,
      });
  }
});
onBeforeUnmount(() => view?.destroy());
function order(c: string) {
  if (mode.value !== "rows") return;
  desc.value = sort.value === c ? !desc.value : false;
  sort.value = c;
  page.value = 0;
  task(read);
}
function ask(op: string, q: string, r?: Val[]) {
  action.value = op;
  row.value = r;
  question.value = q;
  if (op === "insert" || op === "update")
    fields.value = (grid.value?.Columns || [])
      .map((k, i) => ({
        key: k,
        value: r?.[i] ?? "",
        nil: r?.[i] === null,
        use: false,
      }))
      .filter((f) => op === "insert" || !grid.value?.Primary?.includes(f.key));
  if (op === "new-user") {
    user.value = "ds_";
    pwd.value = "";
  }
  if (op === "create") name.value = props.initial || "";
}
function runQuery() {
  if (busy.value || action.value || !props.online) return;
  const state = view?.state;
  const selection = state?.selection.main;
  sqlText.value = state && selection && !selection.empty
    ? state.sliceDoc(selection.from, selection.to)
    : state?.doc.toString() || "";
  if (write.value)
    ask(
      "query",
      "Thực thi SQL với quyền ghi trên " +
        schema.value +
        "? Lệnh có thể thay đổi dữ liệu.",
    );
  else
    task(async () => {
      grid.value = undefined;
      grid.value = await call("query", { SQL: sqlText.value });
    });
}
function confirm() {
  const op = action.value;
  action.value = "";
  if (op === "unlock") {
    write.value = true;
    return;
  }
  task(async () => {
    if (op === "new-user" || op === "lock-user" || op === "unlock-user") {
      const secret = pwd.value;
      pwd.value = "";
      msg.value = (await call(op, { User: user.value, Password: secret })).Text;
      await getUsers();
      return;
    }
    const g = grid.value;
    const Key = Object.fromEntries(
      (g?.Primary || []).map((k) => [
        k,
        row.value?.[g?.Columns?.indexOf(k) ?? -1],
      ]),
    );
    const Values = Object.fromEntries(
      fields.value
        .filter((f) => f.use)
        .map((f) => [f.key, f.nil ? null : f.value]),
    );
    const result = await call(op, {
      Key,
      Values,
      Schema: op === "create" ? name.value : schema.value,
      SQL: op === "query" ? sqlText.value : "",
    });
    if (result.Canceled) return;
    msg.value = result.Text;
    if (op === "query") {
      if (/^\s*(create|alter|drop|rename)\s/i.test(sqlText.value)) await list();
      grid.value = result;
      return;
    }
    if (op === "create") {
      schema.value = name.value;
      await load();
      return;
    }
    if (op === "restore") {
      await list();
      return;
    }
    await read();
  });
}
const heidiBusy = ref(false),
  heidiNote = ref(""),
  heidiError = ref(false);
async function showPasswordFile() {
  heidiError.value = false;
  try {
    const error = await window.go.main.App.Open(
      "mysql-password:" + props.mysqlVersion,
    );
    if (error) throw new Error(error);
    heidiNote.value =
      "Sao chép nội dung từ Notepad vào ô Password của HeidiSQL. Đóng tệp mà không sửa hoặc lưu lại.";
  } catch (e) {
    heidiError.value = true;
    heidiNote.value = String(e);
  }
}
async function openHeidi(manual = false) {
  if (heidiBusy.value) return;
  heidiBusy.value = true;
  heidiError.value = false;
  heidiNote.value = "";
  try {
    if (!props.heidi && !(await props.installHeidi())) return;
    const session =
      !manual && props.online
        ? localStorage.getItem(
            "ds.heidi." + props.mysqlVersion + "." + props.mysqlPort,
          )
        : "";
    const payload = JSON.stringify(
      session
        ? { Action: "connect-heidi", Session: session, Schema: schema.value }
        : { Action: "heidi", Schema: schema.value },
    );
    const result: Grid = JSON.parse(await window.go.main.App.Database(payload));
    heidiNote.value = result.Text;
  } catch (e) {
    heidiError.value = true;
    heidiNote.value = String(e);
  } finally {
    heidiBusy.value = false;
  }
}
function file(op: string) {
  task(async () => {
    const g = grid.value;
    const result = await call(
      op,
      op === "export" ? { Columns: g?.Columns, Rows: g?.Rows } : {},
    );
    msg.value = result.Text;
  });
}
</script>
<template>
  <div class="dbhead">
    <button v-if="server === 'mysql'" class="outline" @click="openHeidi()" :disabled="heidiBusy">
      {{ heidiBusy ? "Đang mở…" : heidi ? "Mở HeidiSQL" : "Cài và mở HeidiSQL"
      }}<ArrowUpRight />
    </button>
    <button
      class="ml-auto"
      :class="write ? 'danger' : 'outline'"
      :disabled="busy || !online"
      @click="
        write
          ? (write = false)
          : ask(
              'unlock',
              'Cho phép ghi dữ liệu trong phiên này? Chỉ chạy SQL và tệp nhập từ nguồn tin cậy.',
            )
      "
    >
      <ShieldCheck />{{
        write ? "Đang cho phép ghi · Khóa lại" : "Chỉ đọc · Mở khóa"
      }}
    </button>
  </div>
  <MySQLAccess
    v-if="mysqlVersion"
    :version="mysqlVersion"
    :port="mysqlPort"
    :schema="schema"
    :online="online"
    @changed="
      write = false;
      task(load);
    "
  />
  <details v-if="mysqlVersion" class="panel mt-3 px-4 py-3" :open="heidiError">
    <summary class="cursor-pointer font-semibold">
      Kết nối HeidiSQL · Hướng dẫn và tệp mật khẩu
    </summary>
    <p class="mt-3">
      Trong HeidiSQL, chọn phiên MySQL hoặc bấm <b>New</b>. Dùng máy chủ
      <code>127.0.0.1</code>, cổng <code>{{ mysqlPort }}</code> và tài khoản
      <code>root</code>. Nếu đã bật mật khẩu, điền ô <b>Password</b> trước khi
      bấm <b>Open</b>.
    </p>
    <div class="flex flex-wrap gap-2">
      <button class="plain" @click="openHeidi(true)">Mở quản lý phiên</button
      ><button class="outline" @click="showPasswordFile">
        Xem tệp mật khẩu trong Notepad
      </button>
    </div>
    <div class="sub mt-2">
      Tệp sẽ hiện mật khẩu trên màn hình. Hãy đóng tệp sau khi dùng.
    </div>
  </details>
  <p
    v-if="heidiNote"
    role="status"
    class="result"
    :class="{ warn: heidiError }"
  >
    {{ heidiNote }}
  </p>
  <p v-if="err || msg" class="result" :class="{ warn: err }">
    {{ err || msg }}
  </p>
  <div v-if="!online" class="panel pad mt-4">
    <Database class="text-teal-700" />
    <h3>{{ server === "mysql" ? "MySQL" : "MariaDB" }} chưa sẵn sàng</h3>
    <p v-if="server === 'mariadb'">Chọn phiên bản MariaDB trong Dữ liệu mở rộng, cài gói rồi khởi động dịch vụ.</p>
    <p v-else>
      Bạn vẫn có thể mở HeidiSQL để kết nối máy chủ khác. Để dùng MySQL của
      DevStack, hãy cài gói, chọn phiên bản trong Cài đặt rồi khởi động ở Tổng
      quan.
    </p>
    <div class="flex gap-2">
      <button class="primary" @click="$emit('services')">Tổng quan</button
      ><button class="outline" @click="$emit('packages')">Kho gói</button>
    </div>
  </div>
  <fieldset v-else :disabled="busy" class="min-w-0">
    <div class="dbhead mt-3">
      <select
        v-model="schema"
        @change="
          write = false;
          task(list);
        "
        class="dbselect"
      >
        <option disabled value="">Chưa có database</option>
        <option v-for="db in dbs" :key="db">{{ db }}</option>
      </select>
      <button title="Tải lại" class="icon" @click="task(load)">
        <RotateCw class="shrink-0" :class="{ 'animate-spin': busy }" />
      </button>
      <button
        class="outline"
        :disabled="!write"
        @click="ask('create', 'Tạo cơ sở dữ liệu')"
      >
        <Plus />Tạo
      </button>
      <button class="plain ml-auto" :disabled="!schema" @click="file('backup')">
        Sao lưu SQL
      </button>
      <button
        class="plain"
        :disabled="!schema || !write"
        @click="
          ask(
            'restore',
            'Nhập tệp SQL vào ' +
              schema +
              '? Các lệnh trong tệp sẽ chạy với quyền root, có thể ghi đè hoặc xóa dữ liệu. Hãy sao lưu trước.',
          )
        "
      >
        Nhập SQL
      </button>
    </div>
    <div v-if="schema" class="dbhead mt-2">
      <button
        class="outline"
        :disabled="!write"
        @click="templateSQL('create-table')"
      >
        + Bảng mới
      </button>
      <button v-if="server === 'mysql'" class="plain" @click="users">Tài khoản cục bộ</button>
      <label v-if="server === 'mysql'" class="ml-auto" title="Mỗi ngày một tệp SQL khi MySQL chạy"
        ><input
          type="checkbox"
          :checked="daily"
          @change="task(() => schedule(daily ? 'off' : 'on'))"
        />
        Sao lưu hằng ngày</label
      >
    </div>
    <div v-if="schema && manage" class="panel mt-3 px-4 py-3">
      <div class="dbhead">
        <strong>Tài khoản ds_ · localhost</strong
        ><button
          class="outline ml-auto"
          :disabled="!write"
          @click="ask('new-user', 'Tạo tài khoản cho ' + schema)"
        >
          Thêm tài khoản
        </button>
      </div>
      <p v-if="!accounts.length">Chưa có tài khoản ds_.</p>
      <div v-for="a in accounts" :key="String(a[0])" class="dbhead">
        <code>{{ a[0] }}</code
        ><span class="sub">{{ a[2] === "Y" ? "Đã khóa" : "Đang bật" }}</span>
        <button
          class="plain ml-auto"
          :disabled="!write"
          @click="
            user = String(a[0]);
            ask(
              a[2] === 'Y' ? 'unlock-user' : 'lock-user',
              (a[2] === 'Y' ? 'Mở khóa ' : 'Khóa ') +
                a[0] +
                ' trên toàn bộ máy chủ?',
            );
          "
        >
          {{ a[2] === "Y" ? "Mở khóa" : "Khóa" }}
        </button>
      </div>
    </div>
    <div v-if="!schema" class="panel empty mt-4">
      Chưa có database ứng dụng. Mở khóa rồi bấm Tạo.
    </div>
    <div v-else class="dbgrid panel mt-4">
      <div class="tree">
        <strong>Bảng & view</strong>
        <button
          :class="{ pick: t === table }"
          v-for="t in tables"
          :key="t"
          @click="switchTable(t)"
          :title="t"
        >
          <Table2 /><span class="truncate">{{ t }}</span>
        </button>
        <p v-if="!tables.length">Chưa có bảng</p>
      </div>
      <div class="min-w-0">
        <div class="dbtabs">
          <button
            v-for="[k, l] in modes"
            :class="{ pick: k === mode }"
            :key="k"
            @click="selectMode(k)"
          >
            {{ l }}
          </button>
        </div>
        <div class="dbhead px-3 py-2" v-if="mode === 'structure' && table">
          <button
            class="outline"
            :disabled="!write"
            @click="templateSQL('add-column')"
          >
            Thêm cột</button
          ><button
            class="outline"
            :disabled="!write"
            @click="templateSQL('rename')"
          >
            Đổi tên cột
          </button>
        </div>
        <template v-if="mode === 'query'"
          ><div ref="editor" class="editor" @keydown.ctrl.enter.prevent="runQuery"></div>
          <div class="dbhead px-3 py-2">
            <select
              v-if="history.length"
              class="dbselect"
              value=""
              @change="
                setSQL(($event.target as HTMLSelectElement).value);
                ($event.target as HTMLSelectElement).value = '';
              "
            >
              <option disabled value="">
                Lịch sử phiên ({{ history.length }})
              </option>
              <option v-for="q in history" :key="q" :value="q">
                {{ q.slice(0, 75) }}
              </option>
            </select>
            <span class="sub">Ctrl+Enter · chạy vùng chọn hoặc cả lệnh · 500 dòng</span
            ><button class="primary ml-auto" @click="runQuery">
              <Play />Chạy
            </button>
          </div></template
        >
        <div v-if="mode === 'rows' && table" class="dbhead px-3 py-2">
          <input
            v-model="filter"
            placeholder="Lọc dữ liệu, Enter để tìm"
            class="filter"
            @keydown.enter="
              page = 0;
              task(read);
            "
          /><button
            class="outline"
            @click="
              page = 0;
              task(read);
            "
          >
            Lọc</button
          ><button
            :disabled="!write"
            class="icon ml-auto"
            title="Thêm dòng"
            @click="ask('insert', 'Thêm dòng vào ' + table)"
          >
            <Plus />
          </button>
        </div>
        <div v-if="grid?.Columns" class="gridscroll">
          <table>
            <thead>
              <tr>
                <th v-if="mode === 'rows' && write">Sửa</th>
                <th v-for="(k, i) in grid.Columns" :key="i" @click="order(k)">
                  {{ k }}{{ sort === k ? (desc ? " ↓" : " ↑") : "" }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in grid.Rows" :key="i">
                <td v-if="mode === 'rows' && write">
                  <div class="flex">
                    <button
                      class="icon"
                      :disabled="!grid.Primary?.length"
                      @click="ask('update', 'Sửa dòng · ' + table, r)"
                    >
                      <Pencil /></button
                    ><button
                      class="icon"
                      :disabled="!grid.Primary?.length"
                      @click="
                        ask(
                          'delete',
                          'Xóa dòng đã chọn khỏi ' +
                            table +
                            '? Không thể hoàn tác.',
                          r,
                        )
                      "
                    >
                      <Trash2 />
                    </button>
                  </div>
                </td>
                <td v-for="(v, j) in r" :key="j" :title="v ?? 'NULL'">
                  <em v-if="v === null">NULL</em><span v-else>{{ v }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="!grid?.Rows?.length && mode !== 'query'" class="empty">
          {{ busy ? "Đang tải…" : "Không có dữ liệu" }}
        </div>
        <div class="dbhead px-3 py-2" v-if="grid?.Columns">
          <span class="sub"
            >{{ grid.Rows?.length || 0 }} dòng{{
              grid.More ? " · còn nữa" : ""
            }}</span
          ><template v-if="mode === 'rows'"
            ><button
              class="icon"
              :disabled="!page"
              @click="
                page--;
                task(read);
              "
            >
              <ChevronLeft /></button
            >{{ page + 1
            }}<button
              class="icon"
              :disabled="!grid.More"
              @click="
                page++;
                task(read);
              "
            >
              <ChevronRight /></button
          ></template>
        </div>
        <div class="dbhead px-3 py-2" v-if="grid?.Columns">
          <select v-model="format" class="format">
            <option value="csv">CSV</option>
            <option value="json">JSON</option>
          </select>
          <button class="plain" @click="file('export')">Xuất trang</button
          ><button
            v-if="mode === 'rows'"
            :disabled="!write"
            class="plain"
            @click="
              ask(
                'import',
                'Thêm các dòng từ tệp ' +
                  format.toUpperCase() +
                  ' vào ' +
                  table +
                  '?',
              )
            "
          >
            Nhập tệp
          </button>
        </div>
      </div>
    </div>
    <p v-if="write && mode === 'rows' && !grid?.Primary?.length" class="mt-3">
      Chỉ sửa và xóa dòng ở bảng có khóa chính.
    </p>
  </fieldset>
  <div class="shade" v-if="action">
    <form class="modal" @submit.prevent="confirm">
      <div class="heading">
        <h2>{{ question }}</h2>
        <button
          type="button"
          class="icon"
          @click="
            action = '';
            pwd = '';
          "
        >
          <X />
        </button>
      </div>
      <template v-if="action === 'new-user'"
        ><p>Chỉ cấp SELECT, INSERT, UPDATE, DELETE trên {{ schema }}.</p>
        <label
          >Tên<input
            v-model="user"
            pattern="ds_[a-z0-9_]{1,29}"
            required /></label
        ><label
          >Mật khẩu · 12–64 ký tự<input
            v-model="pwd"
            type="password"
            required
            minlength="12"
            maxlength="64"
            autocomplete="new-password" /></label
      ></template>
      <pre v-if="action === 'query'" class="mb-4 max-h-48 overflow-auto">{{
        sqlText
      }}</pre>
      <label v-if="action === 'create'"
        >Tên database<input
          required
          maxlength="64"
          pattern="[A-Za-z0-9_]+"
          v-model="name"
      /></label>
      <template v-if="action === 'insert' || action === 'update'">
        <p>
          Chỉ lưu các cột được đánh dấu. Cột bỏ qua sẽ giữ giá trị cũ hoặc dùng
          mặc định.
        </p>
        <div v-for="f in fields" :key="f.key" class="mb-4">
          <label class="flex items-center gap-2"
            ><input type="checkbox" v-model="f.use" />{{ f.key
            }}<input
              type="checkbox"
              v-model="f.nil"
              @change="f.use = true"
              class="ml-auto"
            />NULL</label
          ><input :disabled="f.nil" v-model="f.value" @input="f.use = true" />
        </div>
      </template>
      <p v-if="action === 'delete'">
        {{
          grid?.Primary?.map(
            (k) => k + " = " + row?.[grid?.Columns?.indexOf(k) ?? -1],
          ).join(", ")
        }}
      </p>
      <div class="flex justify-end gap-2">
        <button
          type="button"
          class="plain"
          @click="
            action = '';
            pwd = '';
          "
        >
          Hủy</button
        ><button :class="action === 'delete' ? 'danger' : 'primary'">
          Xác nhận
        </button>
      </div>
    </form>
  </div>
</template>
<style scoped>
.dbhead,
.dbtabs {
  display: flex;
  gap: 6px;
  align-items: center;
  flex-wrap: wrap;
}
select.dbselect {
  max-width: 215px;
  margin-top: 0;
}
.dbgrid {
  display: grid;
  grid-template-columns: 165px minmax(0, 1fr);
  min-height: 340px;
}
.tree {
  background: #fbfcfc;
  border-right: 1px solid #e3ebee;
  padding: 12px 8px;
  max-height: 60vh;
  overflow: auto;
}
.tree strong,
.tree p {
  font-size: 13px;
  padding: 8px;
  display: block;
}
.tree button {
  justify-content: flex-start;
  width: 100%;
  padding: 8px;
}
.tree button.pick,
.dbtabs button.pick {
  background: #dbf3ea;
  color: #0d725d;
}
.dbtabs {
  padding: 9px;
  border-bottom: 1px solid #e3ebee;
}
.dbtabs button {
  padding: 6px 10px;
}
.gridscroll {
  max-height: 41vh;
  overflow: auto;
}
table {
  width: 100%;
  font-size: 13px;
}
td,
th {
  padding: 9px 12px;
  text-align: left;
  border: 1px solid #e3ebee;
  white-space: nowrap;
  max-width: 325px;
  overflow: hidden;
  text-overflow: ellipsis;
}
th {
  position: sticky;
  top: 0;
  background: #eef3f6;
  cursor: pointer;
}
td em {
  color: #89999b;
}
td .icon {
  padding: 3px;
}
input.filter {
  max-width: 240px;
  margin: 0;
}
select.format {
  max-width: 88px;
  margin: 0;
}
.danger {
  background: #a04036;
  color: white;
}
.danger:hover {
  color: #8f2825;
}
.editor {
  max-height: 175px;
  overflow: auto;
  font-size: 14px;
}
.editor :deep(.cm-editor) {
  min-height: 110px;
}
@media (max-width: 990px) {
  .dbgrid {
    grid-template-columns: 130px minmax(0, 1fr);
  }
}
</style>
