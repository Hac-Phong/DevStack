<script setup lang="ts">
import { ref, onBeforeUnmount, watch, nextTick } from "vue";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import {
  Columns2,
  History,
  Plus,
  X,
  Monitor,
  Code2,
  SlidersHorizontal,
  RotateCcw,
  SquareTerminal,
} from "lucide-vue-next";
const props = defineProps<{
  active: boolean;
  projects: string[];
  launch: { name: string; id: number };
}>();
const api = () => window.go.main.App;
const shell = ref("powershell"),
  renaming = ref("");
const config = ref(false),
  busy = ref(false),
  project = ref(""),
  activeTab = ref(""),
  split = ref<string[]>([]),
  showHistory = ref(false),
  notice = ref(""),
  problem = ref(""),
  confirm = ref<{ op: string; target: string; msg: string } | null>(null);
const profiles = [
  { name: "Windows Terminal", id: "windows", icon: Monitor },
  { name: "VS Code", id: "vscode", icon: Code2 },
];
const statuses = ref<Record<string, string>>({});
const syncPath = ref(true);
const pathStatus = ref("");
const tabs = ref<{ id: string; label: string; ended: boolean }[]>([]);
const running = new Map<
  string,
  { term: Terminal; fit: FitAddon; cleanup: () => void }
>();
let serial = 0,
  seen = 0;
async function check() {
  try {
    pathStatus.value = await api().Profile("path", "status");
  } catch (e) {
    pathStatus.value = String(e);
  }
  for (const p of profiles) {
    try {
      statuses.value[p.id] =
        (await api().Profile("status", p.id)).split(" · ").pop() || "";
    } catch (e) {
      statuses.value[p.id] = String(e);
    }
  }
}
function ask(op: string, target: string) {
  syncPath.value = op === "default";
  const label =
    profiles.find((p) => p.id === target)?.name ||
    "Windows Terminal và VS Code";
  const msg =
    op === "default"
      ? "Đặt DevStack Terminal làm profile mặc định trong " +
        label +
        " cho tài khoản hiện tại? DevStack sẽ lưu cấu hình cũ để khôi phục."
      : op === "restore"
        ? "Khôi phục cấu hình trước đó của " + label + "?"
        : (target === "enable" ? "Bật " : "Gỡ ") +
          (op === "path"
            ? "đồng bộ DevStack và shims trong User PATH của tài khoản Windows này"
            : "menu Open in DevStack Terminal cho thư mục") +
          "?";
  confirm.value = { op, target, msg };
}
async function apply(op: string, target: string) {
  busy.value = true;
  problem.value = "";
  notice.value = "";
  confirm.value = null;
  try {
    notice.value = await api().Profile(op, target);
    if (op === "default" && syncPath.value) {
      notice.value += " " + (await api().Profile("path", "enable"));
    }
  } catch (e) {
    problem.value = [notice.value, String(e)].filter(Boolean).join(" ");
  } finally {
    await check();
    busy.value = false;
  }
}
function visible(id: string) {
  return split.value.length ? split.value.includes(id) : id === activeTab.value;
}
function selectTab(id: string) {
  if (split.value.length && !split.value.includes(id)) split.value = [];
  activeTab.value = id;
  fitTab();
}
async function divide() {
  if (split.value.length) {
    split.value = [];
    fitTab();
    return;
  }
  const first = activeTab.value;
  if (!first) return;
  const other = [...tabs.value]
    .reverse()
    .find((t) => !t.ended && t.id !== first);
  if (other) {
    split.value = [first, other.id];
    activeTab.value = other.id;
  } else {
    await add(project.value);
    if (first !== activeTab.value && tabs.value.some((t) => t.id === first))
      split.value = [first, activeTab.value];
  }
  fitTab();
}
function fitTab() {
  nextTick(() => {
    const t = running.get(activeTab.value);
    if (props.active && t && !config.value) {
      for (const [id, entry] of running) if (visible(id)) entry.fit.fit();
      t.term.focus();
    }
  });
}
watch([activeTab, config], fitTab);
async function add(name: string) {
  if (tabs.value.length >= 10) {
    problem.value = "Tối đa 10 tab.";
    return;
  }
  const id = "t" + Date.now() + "-" + ++serial;
  tabs.value.push({
    id,
    label: name || (shell.value === "cmd" ? "CMD" : "PowerShell"),
    ended: false,
  });
  split.value = [];
  activeTab.value = id;
  await nextTick();
  const host = document.getElementById(id);
  if (!host) return;
  const term = new Terminal({
    fontSize: 14,
    fontFamily: "Cascadia Mono, Consolas, monospace",
    theme: {
      background: "#0d2028",
      foreground: "#e3f3f0",
      cursor: "#82efc5",
      selectionBackground: "#35695c",
    },
    cursorBlink: true,
    scrollback: 3500,
    allowProposedApi: false,
  });
  term.attachCustomKeyEventHandler((e) => {
    if (e.type !== "keydown" || !e.ctrlKey || !e.shiftKey) return true;
    if (e.code === "KeyT") {
      e.preventDefault();
      void add(project.value);
      return false;
    }
    if (["Minus", "Equal", "Digit0"].includes(e.code)) {
      e.preventDefault();
      term.options.fontSize =
        e.code === "Digit0"
          ? 14
          : Math.max(
              10,
              Math.min(
                26,
                (term.options.fontSize || 14) + (e.code === "Minus" ? -1 : 1),
              ),
            );
      fit.fit();
      return false;
    }
    return true;
  });
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.open(host);
  fit.fit();
  let chain = Promise.resolve();
  term.onData((s) => {
    chain = chain.then(() => api().TerminalInput(id, s)).catch(() => {});
  });
  term.onResize((size) => api().ResizeTerminal(id, size.cols, size.rows));
  const observer = new ResizeObserver(() => {
    if (visible(id) && host.clientWidth > 50) fit.fit();
  });
  observer.observe(host);
  const output = window.runtime.EventsOn("pty-" + id, (data: string) => {
    term.write(Uint8Array.from(atob(data), (s) => s.charCodeAt(0)));
  });
  const end = () => {
    const t = tabs.value.find((t) => t.id === id);
    if (t) t.ended = true;
    term.writeln("\r\n[Đã đóng phiên]");
  };
  const done = window.runtime.EventsOn("pty-end-" + id, end);
  running.set(id, {
    term,
    fit,
    cleanup() {
      output();
      done();
      observer.disconnect();
      term.dispose();
    },
  });
  term.writeln("\x1b[38;5;121mDevStack 1.0.1\x1b[0m  ·  ds env");
  try {
    if (api().NewShell)
      await api().NewShell(id, name, term.cols, term.rows, shell.value);
    else await api().StartTerminal(id, name, term.cols, term.rows);
    if (!running.has(id)) {
      await api().CloseTerminal(id);
      return;
    }
    term.focus();
  } catch (e) {
    term.writeln(String(e));
    end();
  }
}
function close(id: string) {
  if (split.value.includes(id)) {
    activeTab.value = split.value.find((x) => x !== id) || "";
    split.value = [];
  }
  running.get(id)?.cleanup();
  running.delete(id);
  void api().CloseTerminal(id);
  tabs.value = tabs.value.filter((t) => t.id !== id);
  if (activeTab.value === id) activeTab.value = tabs.value.at(-1)?.id || "";
}
watch(
  () => [props.active, props.launch.id],
  async () => {
    if (!props.active) return;
    if (seen !== props.launch.id) {
      seen = props.launch.id;
      project.value = props.launch.name;
      config.value = false;
      await add(project.value);
    } else if (!tabs.value.length) await add(project.value);
    else fitTab();
    await check();
  },
  { immediate: true, flush: "post" },
);
onBeforeUnmount(() => {
  for (const id of running.keys()) close(id);
});
</script>
<template>
  <div class="flex flex-wrap gap-2 mb-4 items-center">
    <select
      class="pick"
      v-model="shell"
      aria-label="Shell"
      style="width: 132px"
    >
      <option value="powershell">PowerShell</option>
      <option value="cmd">CMD</option>
    </select>
    <select v-model="project" class="pick">
      <option value="">Thư mục DevStack</option>
      <option v-for="p in projects" :key="p">{{ p }}</option>
    </select>
    <button
      class="primary"
      @click="
        config = false;
        add(project);
      "
    >
      <Plus />Tab mới
    </button>
    <button
      v-if="!config"
      class="outline"
      :disabled="!activeTab"
      @click="divide"
    >
      <Columns2 />{{ split.length ? "Gộp" : "Chia đôi" }}
    </button>
    <button
      v-if="!config"
      class="icon"
      title="Lịch sử PowerShell"
      @click="showHistory = !showHistory"
    >
      <History />
    </button>
    <button class="outline ml-auto" @click="config = !config; if (config) check()">
      <SlidersHorizontal v-if="!config" /><SquareTerminal v-else />{{
        config ? "Về terminal" : "Đặt mặc định"
      }}
    </button>
  </div>
  <div v-show="!config">
    <div v-if="showHistory" class="panel px-4 py-3 mb-3">
      <strong>Lịch sử PowerShell</strong>
      <p class="mt-2 mb-0">
        Dùng ↑, ↓ để duyệt, Ctrl+R để tìm hoặc gõ <code>Get-History</code> để
        xem phiên này. Khi có PSReadLine, lịch sử được lưu theo cấu hình
        PowerShell của bạn. Tránh gõ mật khẩu trong lệnh.
      </p>
    </div>
    <div class="termstrip">
      <div
        v-for="tab in tabs"
        :key="tab.id"
        :class="{ chosen: tab.id === activeTab }"
        class="flex items-center"
      >
        <input
          v-if="renaming === tab.id"
          style="width: 140px; color: #122833; margin: 0"
          maxlength="30"
          v-model="tab.label"
          @vue:mounted="({ el }: any) => el.focus()"
          @blur="
            tab.label = tab.label.trim() || 'Terminal';
            renaming = '';
          "
          @keyup.enter="($event.target as HTMLInputElement).blur()"
        />
        <button
          v-else
          title="Nhấp đúp để đổi tên · Ctrl+Shift+T mở tab"
          @dblclick="renaming = tab.id"
          @click="selectTab(tab.id)"
        >
          {{ tab.label }}{{ tab.ended ? " · đã đóng" : "" }}</button
        ><button title="Đóng tab" @click="close(tab.id)"><X /></button>
      </div>
    </div>
    <div class="termwrap" :class="{ divided: split.length }">
      <div class="empty" v-if="!tabs.length">
        Nhấn Tab mới để mở PowerShell.
      </div>
      <div
        v-for="tab in tabs"
        :key="tab.id"
        :id="tab.id"
        v-show="visible(tab.id)"
        :class="{ focused: tab.id === activeTab }"
        @mousedown="activeTab = tab.id"
        @focusin="activeTab = tab.id"
        class="terminal-host"
      ></div>
    </div>
    <p class="mt-3">
      Dùng <code>ds env</code> để xem các phiên bản đang dùng. Khi đổi thư mục,
      chạy lại lệnh để kiểm tra môi trường dự án.
    </p>
  </div>
  <div v-if="config">
    <div class="panel pad">
      <div class="flex gap-2 items-center justify-between">
        <strong>Profile cho tab mới</strong
        ><button
          :disabled="busy"
          class="primary"
          @click="ask('default', 'all')"
        >
          Đặt cho cả hai
        </button>
      </div>
      <p class="mt-3">
        PowerShell sẽ ưu tiên các công cụ của DevStack. Hãy lưu thay đổi của bạn
        trong tệp settings.json trước khi áp dụng.
      </p>
      <div class="profile" v-for="p in profiles" :key="p.id">
        <component :is="p.icon" />
        <div class="min-w-0 grow">
          <strong>{{ p.name }}</strong>
          <div class="sub">{{ statuses[p.id] || "Đang kiểm tra…" }}</div>
        </div>
        <button class="outline" :disabled="busy" @click="ask('default', p.id)">
          Đặt mặc định</button
        ><button :disabled="busy" class="plain" @click="ask('restore', p.id)">
          <RotateCcw />Khôi phục
        </button>
      </div>
      <p class="mt-4">
        Nếu ứng dụng mặc định của Windows là Console Host, chọn Windows Terminal
        trong phần Startup → Default terminal application của Windows Terminal.
      </p>
    </div>
    <h3>Tích hợp Windows</h3>
    <div class="panel pad">
      <div class="flex gap-3 items-center">
        <strong class="grow">CMD và PowerShell</strong>
        <button class="plain" :disabled="busy" @click="check">Kiểm tra lại</button>
      </div>
      <p class="mt-2">{{ pathStatus || "Đang kiểm tra User PATH…" }}</p>
      <p class="sub mt-2">
        Profile áp dụng cho tab mới. Khi mở trực tiếp cmd.exe, Windows dùng PATH.
        Gỡ đồng bộ để khôi phục PATH riêng với profile.
      </p>
      <div
        class="profile"
        v-for="o in [
          { id: 'path', label: 'Đồng bộ DevStack và shims vào User PATH' },
          { id: 'menu', label: 'Mở terminal khi bấm phải thư mục' },
        ]"
        :key="o.id"
      >
        <strong class="grow">{{ o.label }}</strong
        ><button class="outline" :disabled="busy" @click="ask(o.id, 'enable')">
          Bật</button
        ><button class="plain" :disabled="busy" @click="ask(o.id, 'disable')">
          Gỡ
        </button>
      </div>
    </div>
  </div>
  <p v-if="problem || notice" class="result" :class="{ warn: problem }">
    {{ problem || notice }}
  </p>
  <div class="shade" v-if="confirm">
    <div class="modal">
      <h2>Xác nhận thay đổi</h2>
      <p class="mt-4">{{ confirm.msg }}</p>
      <label v-if="confirm.op === 'default'" class="flex items-center gap-2 mt-4">
        <input type="checkbox" v-model="syncPath" />
        Đồng bộ User PATH để CMD và PowerShell nhận lệnh ngay khi mở
      </label>
      <p v-if="(confirm.op === 'default' && syncPath) || (confirm.op === 'path' && confirm.target === 'enable')" class="sub mt-2">
        DevStack sẽ sao lưu User PATH và thêm thư mục shims cùng thư mục ứng dụng.
        Các lệnh này có thể được ưu tiên hơn công cụ khác trong User PATH.
      </p>
      <div class="flex justify-end gap-2">
        <button class="plain" @click="confirm = null">Hủy</button
        ><button class="primary" @click="apply(confirm.op, confirm.target)">
          Áp dụng
        </button>
      </div>
    </div>
  </div>
</template>
<style scoped>
.pick {
  width: min(19vw, 210px);
  margin-top: 0;
}
.termstrip {
  display: flex;
  min-height: 42px;
  border-radius: 12px 12px 0 0;
  background: #203944;
  color: #c4d9db;
  overflow-x: auto;
}
.termstrip button {
  white-space: nowrap;
  color: inherit;
  padding: 10px;
}
.termstrip button:hover {
  background: #285354;
}
.chosen {
  background: #0d2028;
  color: #a2f4d1;
}
.termwrap {
  padding: 15px;
  height: calc(100vh - 285px);
  min-height: 285px;
  background: #0d2028;
  border-radius: 0 0 12px 12px;
}
.termwrap.divided {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  padding: 10px;
}
.divided .terminal-host {
  border: 1px solid #42606b;
  border-radius: 6px;
  padding: 6px;
  min-width: 0;
}
.divided .terminal-host.focused {
  border-color: #85efd0;
}
.terminal-host {
  height: 100%;
  width: 100%;
  overflow: hidden;
}
.profile {
  display: flex;
  gap: 14px;
  align-items: center;
  padding: 14px 0;
  border-top: 1px solid #e4ebef;
}
.profile .sub {
  overflow-wrap: anywhere;
}
</style>
