<script setup lang="ts">
import { phpSites, sharedPHP, groupPrompt } from "./phpGroup";
import { computed, ref, onMounted, onBeforeUnmount, nextTick } from "vue";
import {
  Layers3,
  Search,
  Moon,
  Sun,
  Minimize2,
  Maximize2,
  Star,
  Code2,
  Gauge,
  HardDrive,
  Database,
  SquareTerminal,
  LayoutDashboard,
  FolderKanban,
  Boxes,
  ScrollText,
  Settings2,
  Play,
  Square,
  RotateCw,
  Plus,
  ArrowUpRight,
  Download,
  Check,
  Terminal,
  Globe2,
  ChevronRight,
  FolderOpen,
  ShieldCheck,
  Activity,
  LoaderCircle,
  Power,
  X,
  Stethoscope,
  Box,
  Pencil,
  Server,
  CircleAlert,
} from "lucide-vue-next";
import MySQLAccess from "./MySQLAccess.vue";
import Health from "./Health.vue";
import Updates from "./Updates.vue";
import type { UpdateInfo } from "./Updates.vue";
import { defineAsyncComponent } from "vue";
const Console = defineAsyncComponent(() => import("./Console.vue"));
const terminalLoaded = ref(false);
const Management = defineAsyncComponent(() => import("./Management.vue"));
const Databases = defineAsyncComponent(() => import("./Databases.vue"));
const launch = ref({ name: "", id: 0 }),
  dbLaunch = ref({ name: "", id: 0 });
function terminal(name: string) {
  rememberProject(name);
  launch.value = { name, id: launch.value.id + 1 };
  change(5);
}
const dbServer = ref("mysql");
function openDB(name: string) {
  dbServer.value = "mysql";
  dbLaunch.value = { name, id: dbLaunch.value.id + 1 };
  change(6);
}
type Project = {
  Automatic?: boolean;
  External?: string;
  Alias?: boolean;
  Runtime: string;
  Node: string;
  Script: string;
  Database: string;
  Name: string;
  Domain: string;
  Root: string;
  PHP: string;
  PHPMode?: string;
  Port: number;
  HTTPS: boolean;
};
type Settings = {
  DomainSuffix: string;
  SmartDomains: boolean;
  DomainTLS: boolean;
  AutoHosts: boolean;
  Web?: string;
  LocalMode: string;
  LocalPHP: string;
  PHPPort: number;
  PHPWorkers: number;
  PHPProfile: string;
  LocalTLS: boolean;
  HTTP: number;
  HTTPS: number;
  DBPort: number;
  Caddy: string;
  MySQL: string;
};
type Service = {
  CPU: number;
  RAM: number;
  ID: string;
  Kind: string;
  Version: string;
  Ports: number[];
  State: string;
  Detail: string;
  PID: number;
  PIDs?: number[];
  Members?: string[];
  MaxWorkers: number;
  Requests: number;
};
type Package = {
  Cached: number;
  Newer: boolean;
  Kind: string;
  Version: string;
  Installed: boolean;
  URL: string;
};
type Result = {
  HostsPending?: boolean;
  HostsIssue?: string;
  Frameworks?: Record<string, string>;
  AutoMySQL: boolean;
  Config: Settings & { Projects: Project[] | null };
  Home: string;
  Services: Service[] | null;
  Packages: Package[];
  Events: { Time: string; Service: string; Message: string }[] | null;
  Text: string;
  Error: string;
};
declare global {
  interface Window {
    runtime: {
      EventsOn: (event: string, callback: (s: string) => void) => () => void;
    };
    go: {
      main: {
        App: {
          Command: (args: string[]) => Promise<string>;
          PickProject: () => Promise<string>;
          SaveHealthReport: () => Promise<boolean>;
          UpdateReady: () => Promise<string>;
          UpdateVersion: () => Promise<string>;
          CheckUpdate: (channel: string) => Promise<UpdateInfo>;
          InstallUpdate: (channel: string, tag: string, digest: string) => Promise<void>;
          Open: (name: string) => Promise<string>;
          Exit: () => Promise<string>;
          Profile: (op: string, target: string) => Promise<string>;
          StartTerminal: (
            id: string,
            name: string,
            x: number,
            y: number,
          ) => Promise<void>;
          CloseTerminal: (id: string) => Promise<void>;
          ResizeTerminal: (id: string, x: number, y: number) => Promise<void>;
          TerminalInput: (id: string, s: string) => Promise<void>;
          Compact: (on: boolean) => Promise<void>;
          Startup: (mode: string) => Promise<string>;
          Extension: (v: string, name: string) => Promise<string>;
          DBTools: (kind: string, op: string, name: string) => Promise<string>;
          SQLite: (choose: boolean, query: string) => Promise<string>;
          NewShell: (
            id: string,
            project: string,
            cols: number,
            rows: number,
            kind: string,
          ) => Promise<void>;
          Database: (s: string) => Promise<string>;
        };
      };
    };
  }
}
const titles = {
  bun: "Bun", mailpit: "Mailpit · SMTP và hộp thư thử",
  meilisearch: "Meilisearch", adminer: "Adminer · cần PHP",
  minio: "MinIO · cục bộ", memcached: "Memcached · cục bộ",
  node: "Node.js + npm + npx",
  pnpm: "pnpm · cần Node.js",
  yarn: "Yarn · cần Node.js",
  git: "Git · MinGit",
  composer: "Composer · cần PHP",
  php: "PHP FastCGI",
  mysql: "MySQL",
  heidi: "HeidiSQL Portable",
  caddy: "Caddy",
  nginx: "Nginx",
  apache: "Apache HTTP Server",
  mariadb: "MariaDB",
  postgres: "PostgreSQL",
  redis: "Redis · MSYS2",
  mongodb: "MongoDB",
  mongosh: "MongoDB Shell",
  mongotools: "MongoDB Database Tools",
} as Record<string, string>;
const nav = [
  ["Tổng quan", LayoutDashboard],
  ["Dự án", FolderKanban],
  ["Kho gói", Boxes],
  ["Nhật ký", ScrollText],
  ["Cài đặt", Settings2],
  ["Terminal", SquareTerminal],
  ["Cơ sở dữ liệu", Database],
  ["Dịch vụ", Gauge],
  ["Dữ liệu mở rộng", HardDrive],
  ["Web và LAN", Globe2],
  ["Cấu hình PHP", Code2],
  ["Sức khỏe hệ thống", Stethoscope],
  ["Cập nhật", Download],
] as const;
const page = ref(0),
  data = ref<Result>(),
  busy = ref(""),
  notice = ref(""),
  failure = ref(""),
  detail = ref(""),
  editing = ref(false),
  popup = ref(false);
const selected = ref("caddy"),
  log = ref(""),
  logBox = ref<HTMLElement>(),
  form = ref<Project>({
    Name: "",
    Runtime: "php",
    Node: "",
    Script: "",
    Database: "",
    Domain: "",
    Root: "public",
    PHP: "8.4.29",
    Port: 0,
    HTTPS: false,
  });
const prefs = ref<Settings>({
  DomainSuffix: ".test",
  SmartDomains: false,
  DomainTLS: true,
  AutoHosts: false,
  LocalMode: "auto",
  LocalPHP: "8.4.29",
  PHPPort: 9000,
  PHPWorkers: 4,
  PHPProfile: "balanced",
  LocalTLS: true,
  HTTP: 80,
  HTTPS: 443,
  DBPort: 3306,
  Caddy: "2.11.9",
  MySQL: "",
});
const projects = computed(() => data.value?.Config.Projects || []),
  services = computed(() => data.value?.Services || []),
  packages = computed(() => data.value?.Packages || []);
const running = computed(() => services.value.filter((s) => s.PID).length);
const usage = computed(() => ({
  cpu: services.value.reduce((v,s) => v + (s.CPU || 0),0).toFixed(1),
  memory: (services.value.reduce((v,s) => v + (s.RAM || 0),0) / 1048576).toFixed(1),
}));
const recentNames = ref((localStorage.getItem("ds-recent") || "").split(",").filter(Boolean));
const recent = computed(() => recentNames.value.map(n => projects.value.find(p => p.Name === n))
  .filter((p): p is Project => !!p).slice(0,4));
function rememberProject(name: string) {
  if (!name || !projects.value.some(p => p.Name === name)) return;
  recentNames.value = [name, ...recentNames.value.filter(n => n !== name)].slice(0,8);
  localStorage.setItem("ds-recent",recentNames.value.join(","));
}
const compact = ref(false),
  dark = ref(localStorage.getItem("ds-theme") === "night"),
  en = ref(localStorage.getItem("ds-lang") === "en"),
  filter = ref("");
const english = [
  "Overview",
  "Projects",
  "Packages",
  "Logs",
  "Settings",
  "Terminal",
  "MySQL",
  "Services",
  "More databases",
  "Web and LAN",
  "PHP settings",
  "System health",
  "Updates",
];
const tr = (vi: string, eng: string) => (en.value ? eng : vi);
function theme() {
  dark.value = !dark.value;
  localStorage.setItem("ds-theme", dark.value ? "night" : "light");
}
function language() {
  en.value = !en.value;
  localStorage.setItem("ds-lang", en.value ? "en" : "vi");
}
async function resize(on: boolean) {
  try {
    await api().Compact(on);
    compact.value = on;
    notice.value = "";
  } catch (e) {
    failure.value = String(e);
  }
}
const favorites = ref(
  (localStorage.getItem("ds-stars") || "").split(",").filter(Boolean),
);
function star(name: string) {
  const all = favorites.value;
  favorites.value = all.includes(name)
    ? all.filter((n) => n !== name)
    : [name, ...all];
  localStorage.setItem("ds-stars", favorites.value.join(","));
}
const found = computed(() =>
  projects.value
    .filter((p) =>
      [p.Name, p.Domain, data.value?.Frameworks?.[p.Name]]
        .join(" ")
        .toLowerCase()
        .includes(filter.value.trim().toLowerCase()),
    )
    .sort(
      (a, b) =>
        Number(favorites.value.includes(b.Name)) -
        Number(favorites.value.includes(a.Name)),
    ),
);
function processFor(p: Project) {
  return services.value.find(
    (s) => p.Runtime === "node"
      ? s.ID === "node-" + p.Name
      : s.Members?.includes(p.Name),
  );
}
function serviceAction(s?: Service, restart = false) {
  if (!s) return;
  if (s.State === "missing") return change(2);
  const action = restart ? "restart" : s.PID ? "stop" : "start";
  if (s.PID && sharedPHP(s)) {
    confirmCmd.value = "group:" + action + ":" + s.ID;
    detail.value = groupPrompt(s, action);
    return;
  }
  return act(s.ID, action, s.ID);
}
const healthy = computed(
  () => services.value.filter((s) => s.State === "running" && !s.Detail).length,
);
const localhost = computed(() => services.value.find((s) => s.ID === "php"));
const localReady = computed(() =>
  [
    "php",
    "caddy",
    ...(["nginx", "apache"].includes(data.value?.Config.Web || "")
      ? [data.value?.Config.Web]
      : []),
  ].every((id) =>
    services.value.some(
      (s) => s.ID === id && s.State === "running" && !s.Detail,
    ),
  ),
);
const needsInstall = computed(() =>
  services.value.some((s) => s.State === "missing"),
);
const mysqlChoice = computed(
  () => versions("mysql").find((k) => k.Installed)?.Version || "8.4.13.1",
);
function localAddress(secure: boolean) {
  const port = secure ? data.value?.Config.HTTPS : data.value?.Config.HTTP;
  return (
    (secure ? "https" : "http") +
    "://localhost" +
    (port === (secure ? 443 : 80) ? "" : ":" + port)
  );
}
async function startAll() {
  let missed = "";
  if (
    needsInstall.value &&
    !(await act("Đang cài các gói còn thiếu…", "install", "stack"))
  )
    missed = failure.value;
  await act("Đang khởi động các dịch vụ…", "start");
  if (missed)
    failure.value = [missed, failure.value].filter(Boolean).join(" · ");
}
const labels: Record<string, string> = {
  running: "Đang chạy",
  missing: "Thiếu gói",
  conflict: "Trùng cổng",
  stopped: "Đã dừng",
  unhealthy: "Lỗi kết nối",
};
const versions = (kind: string) =>
  packages.value.filter((p) => p.Kind === kind);
const packageFilter = ref(""), installedOnly = ref(false);
const packageGroups = computed(() => Object.keys(titles).filter(k =>
  (k + " " + titles[k]).toLowerCase().includes(packageFilter.value.toLowerCase().trim())
  && versions(k).some(p => !installedOnly.value || p.Installed)));
const cacheSize = computed(() => packages.value.reduce((n,p) =>
  n + (p.Installed && p.Cached ? p.Cached : 0),0));
const url = (p: Project) => {
  const port = p.HTTPS ? data.value?.Config.HTTPS : data.value?.Config.HTTP;
  return (
    (p.HTTPS ? "https" : "http") +
    "://" +
    p.Domain +
    (port === (p.HTTPS ? 443 : 80) ? "" : ":" + port)
  );
};
const api = () => window.go.main.App;
const logSearch = ref(""), logLevel = ref(""), paused = ref(false);
function severity(line: string) {
  if (/\b(error|err|fatal|panic|failed|emerg|crit|exception|alert)\b|\[error\]|lỗi/i.test(line)) return "error";
  if (/\b(warn|warning|deprecated)\b|cảnh báo/i.test(line)) return "warning";
  return "info";
}
const lines = computed(() => {
  const query = logSearch.value.trim().toLowerCase();
  return log.value.split(/\r?\n/)
    .filter(line => line && line.toLowerCase().includes(query))
    .map(text => ({ text, level: severity(text) }))
    .filter(line => !logLevel.value || logLevel.value === line.level);
});
let interval: number,
  timeout: number,
  polling = false,
  revision = 0;
async function request(args: string[]): Promise<Result> {
  return JSON.parse(await api().Command(args));
}
function toast(text: string) {
  notice.value = text;
  clearTimeout(timeout);
  timeout = window.setTimeout(() => (notice.value = ""), 4500);
}
async function refresh() {
  if (busy.value || polling) return;
  polling = true;
  const id = revision;
  try {
    const r = await request(["status"]);
    if (id !== revision) return;
    data.value = r;
    if (r.Error && page.value !== 11) failure.value = r.Error;
    if (page.value === 1 && !popup.value) void scan();
    if (page.value === 3 && !paused.value) {
      const name = selected.value;
      const t = await request(["logs", name]);
      if (paused.value || name !== selected.value || id !== revision) return;
      const box = logBox.value,
        follow =
          !box || box.scrollHeight - box.scrollTop - box.clientHeight < 35;
      log.value = t.Text || t.Error || "Chưa có nhật ký";
      await nextTick();
      if (follow && logBox.value)
        logBox.value.scrollTop = logBox.value.scrollHeight;
    }
  } catch (e) {
    failure.value = String(e);
  } finally {
    polling = false;
  }
}
async function act(title: string, ...args: string[]) {
  if (busy.value) return false;
  busy.value = title;
  failure.value = "";
  notice.value = "";
  revision++;
  const progress = args[0] === "install" ? window.setInterval(async () => {
    try {
      const r = await request(["progress"]);
      if (r.Text && busy.value) busy.value = r.Text;
    } catch { /* The installation request reports the final result. */ }
  }, 650) : undefined;
  try {
    const r = await request(args);
    if (r.Config && r.Packages) data.value = r;
    if (r.Error) {
      failure.value = r.Error;
      return false;
    }
    toast(r.Text || title);
    return true;
  } catch (e) {
    failure.value = String(e);
    return false;
  } finally {
    clearInterval(progress);
    busy.value = "";
  }
}
async function installHeidi() {
  const item = versions("heidi").find((p) => p.URL);
  if (!item) {
    failure.value = "Không tìm thấy gói HeidiSQL trong danh mục.";
    return false;
  }
  return act("Đang cài HeidiSQL", "install", "heidi@" + item.Version);
}
function change(i: number) {
  if (compact.value) void resize(false);
  if (i !== page.value) notice.value = "";
  page.value = i;
  if (i === 5) terminalLoaded.value = true;
  document.querySelector("main")?.scrollTo(0, 0);
  failure.value = "";
  detail.value = "";
  if (i === 4 && data.value) {
    const { Projects: _, ...settings } = data.value.Config;
    prefs.value = { ...settings };
  }
  if (i === 3) refresh();
  if (i === 1) void scan();
}
const candidates = ref<Project[]>([]),
  kind = ref(""),
  importing = ref(false),
  scanning = ref(false);
const templates = [
  ["php", "PHP thuần"],
  ["node", "Node.js"],
  ["laravel", "Laravel"],
  ["symfony", "Symfony"],
  ["codeigniter", "CodeIgniter 4"],
  ["wordpress", "WordPress"],
  ["express", "Express"],
  ["vue", "Vue"],
  ["react", "React"],
  ["next", "Next.js"],
  ["nuxt", "Nuxt"],
];
async function scan() {
  if (scanning.value || busy.value) return;
  scanning.value = true;
  try {
    const r = await request(["discover"]);
    if (r.Error) throw Error(r.Error);
    candidates.value = JSON.parse(r.Text || "[]") || [];
  } catch (e) {
    failure.value = String(e);
  } finally {
    scanning.value = false;
  }
}
const initGit = ref(false), createDB = ref(false), makeEnv = ref(false);
function choose() {
  const f = form.value;
  f.Runtime = ["php", "wordpress", "laravel", "symfony", "codeigniter"].includes(kind.value)
    ? "php"
    : "node";
  f.Root = kind.value === "wordpress" ? "htdocs" : "public";
  f.Script = "";
  if (f.Runtime === "node")
    f.Node = versions("node").find((v) => v.Installed)?.Version || "24.24.0";
}
async function pickProject() {
  try {
    const raw = await api().PickProject();
    if (raw) adopt(JSON.parse(raw));
  } catch (e) { failure.value = String(e); }
}
const suffix = computed(() => data.value?.Config.DomainSuffix || ".test");
const hostSites = computed(() => projects.value.filter(p => !p.Domain.endsWith(".localhost")));
function adopt(p: Project) {
  edit();
  importing.value = true;
  form.value = { ...p, PHPMode: p.PHPMode || "auto" };
}
function edit(p?: Project) {
  initGit.value = createDB.value = makeEnv.value = false;
  failure.value = "";
  editing.value = !!p;
  kind.value = "php";
  importing.value = false;
  form.value = p
    ? { ...p, PHPMode: p.PHPMode || "auto", Runtime: p.Runtime || "php" }
    : {
        Name: "",
        Runtime: "php",
        PHPMode: "auto",
        Node: "",
        Script: "",
        Database: "",
        Domain: "",
        PHP:
          versions("php").find((k) => k.Installed && k.Version === "8.4.29")
            ?.Version ||
          versions("php").find((k) => k.Installed)?.Version ||
          "8.4.29",
        Root: "public",
        Port: 0,
        HTTPS: false,
      };
  popup.value = true;
}
const useTemplate = computed(
  () =>
    !editing.value && !importing.value && !["php", "node"].includes(kind.value),
);
async function save() {
  const previous = projects.value.find(p => p.Name === form.value.Name)?.Domain;
  if (form.value.Runtime === "node") {
    form.value.PHP = "";
    if (!form.value.Node) form.value.Node = "24.24.0";
  } else {
    form.value.Script = "";
    if (!form.value.PHP) form.value.PHP = "8.4.29";
  }
  if (!form.value.Domain) form.value.Domain = form.value.Name + suffix.value;
  const setup = !editing.value && !importing.value && (initGit.value || createDB.value || makeEnv.value);
  if (setup && createDB.value && !form.value.Database) form.value.Database = form.value.Name.replaceAll("-", "_");
  if (
    await act(
      useTemplate.value
        ? "Đang cài " + kind.value + " vào thư mục mới…"
        : "Lưu dự án",
      ...(setup ? ["scaffold", kind.value] : useTemplate.value
        ? ["quick", kind.value]
        : [editing.value ? "edit" : "add"]),
      JSON.stringify(setup ? { Project: form.value, Git: initGit.value, CreateDB: createDB.value, Env: makeEnv.value } : form.value),
    )
  ) {
    popup.value = false;
    change(1);
    if (!data.value?.Config.AutoHosts && previous !== form.value.Domain &&
        (!form.value.Domain.endsWith(".localhost") || (previous && !previous.endsWith(".localhost"))))
      await confirmAction("hosts-apply");
  }
}
async function open(name: string) {
  const error = await api().Open(name);
  if (error) failure.value = error;
  else rememberProject(name.split(":")[1]);
}
function showLog(name: string) {
  paused.value = false;
  logSearch.value = logLevel.value = "";
  selected.value = name;
  log.value = "";
  change(3);
}
async function confirmAction(cmd: string) {
  const messages: Record<string, string> = {
    "clean-cache": "Xóa bộ cài đã xác minh trong packages của các gói đã cài? Tệp đang dùng trong bin được giữ nguyên.",
    "hosts-apply":
      "Cập nhật khối DevStack trong hosts? Windows sẽ hỏi quyền quản trị cho ds.exe. DevStack sao lưu trước khi ghi. Các tên miền sau sẽ trỏ về 127.0.0.1 — " +
      (hostSites.value.map(p => p.Domain).join(", ") || "không còn dự án"),
    trust:
      "Thêm chứng chỉ gốc Caddy của DevStack vào kho tin cậy của tài khoản Windows này?",
    untrust: "Xóa chứng chỉ gốc DevStack khỏi kho tin cậy?",
    exit: "Dừng tất cả dịch vụ và thoát DevStack?",
  };
  detail.value = cmd.startsWith("unlink:") ? "Gỡ liên kết " + cmd.slice(7) + " khỏi DevStack? Mã nguồn trong thư mục gốc được giữ nguyên." : messages[cmd];
  confirmCmd.value = cmd;
}
const confirmCmd = ref("");
async function agree() {
  detail.value = "";
  if (confirmCmd.value.startsWith("group:")) {
    const [, action, id] = confirmCmd.value.split(":");
    await act(id, action, id);
    return;
  }
  if (confirmCmd.value.startsWith("unlink:")) {
    if (await act("Gỡ liên kết", "unlink", confirmCmd.value.slice(7)) && !data.value?.Config.AutoHosts)
      await confirmAction("hosts-apply");
    return;
  }
  if (confirmCmd.value === "exit") {
    busy.value = "Đang thoát";
    revision++;
    const err = await api().Exit();
    if (err) {
      failure.value = err;
      busy.value = "";
    }
    return;
  }
  await act("Đang cập nhật", confirmCmd.value);
}
const palette = ref(false), searchText = ref(""), cursor = ref(0);
const searchBox = ref<HTMLInputElement>();
const normalize = (s: string) => s.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g,"").replaceAll("đ","d");
const commands = computed(() => [
  ...nav.map(([label], i) => ({ title: tr(label,english[i]), hint: tr(english[i],label), run: () => change(i) })),
  { title: tr("Tạo dự án","New project"), hint: "Ctrl+Shift+N", run: () => edit() },
  { title: tr("Sáng / tối","Toggle theme"), hint:"Theme", run: theme },
  ...projects.value.flatMap(p => [
    {title: p.Domain, hint: tr("Mở website","Open website"), run: () => open("url:" + p.Name)},
    {title: p.Name, hint: "Terminal", run: () => terminal(p.Name)},
    {title: p.Name, hint: "VS Code", run: () => open("code:" + p.Name)},
  ]),
  ...services.value.map(s => ({title: s.ID, hint: tr("Nhật ký","Logs"), run: () => showLog(s.ID)})),
].filter(x => normalize(x.title+" "+x.hint).includes(normalize(searchText.value.trim()))));
async function togglePalette() {
  if (busy.value || popup.value || detail.value || compact.value || document.querySelector(".shade:not(.palette)")) return;
  searchText.value = "";
  cursor.value = 0;
  palette.value = !palette.value;
  await nextTick();
  searchBox.value?.focus();
}
function selectCommand(index: number) {
  const c=commands.value[index];
  if (!c) return;
  palette.value=false;
  c.run();
}
function shortcuts(event: KeyboardEvent) {
  if (event.isComposing) return;
  if (event.ctrlKey && event.key.toLowerCase() === "k") {
    event.preventDefault();
    void togglePalette();
  } else if (palette.value) {
    if (event.key==="Escape") palette.value=false;
    if (event.key==="Enter") {event.preventDefault();selectCommand(cursor.value);}
    if (event.key==="ArrowDown" || event.key==="ArrowUp") {
      event.preventDefault();
      const n=commands.value.length || 1;
      cursor.value=(cursor.value+(event.key==="ArrowDown"?1:-1)+n)%n;
      nextTick(()=>document.querySelector(".palette .chosen")?.scrollIntoView({block:"nearest"}));
    }
  } else if (event.ctrlKey && event.shiftKey && event.key.toLowerCase()==="n" && !busy.value && !document.querySelector(".shade")) {
    event.preventDefault();
    edit();
  }
}
let offTray: (() => void) | undefined;
const newTag = ref(""), updateResult = ref("");
onMounted(async () => {
  try {
    updateResult.value = await api().UpdateReady();
    if (updateResult.value) change(12);
  } catch (e) { failure.value = String(e); }
  offTray = window.runtime?.EventsOn?.("tray-terminal", () => terminal(""));
  window.addEventListener("keydown",shortcuts,true);
  refresh();
  interval = window.setInterval(() => {
    if (!document.hidden) void refresh();
  }, 2200);
});
onBeforeUnmount(() => {
  offTray?.();
  window.removeEventListener("keydown",shortcuts,true);
  clearInterval(interval);
  clearTimeout(timeout);
});
</script>

<template>
  <div class="shell" :class="{ compact, night: dark }">
    <div v-if="compact" class="mini">
      <div class="heading">
        <h2>DevStack <span class="sub">1.0.6</span></h2>
        <button class="outline" @click="resize(false)">
          <Maximize2 />{{ tr("Mở rộng", "Expand") }}
        </button>
      </div>
      <div class="panel pad mb-4">
        <div class="flex gap-2 items-center mb-3">
          <strong class="grow"
            >{{ healthy }} / {{ services.length }}
            {{ tr("sẵn sàng", "ready") }}</strong
          >
          <button
            class="primary"
            :disabled="
              !!busy || !services.length || healthy === services.length
            "
            @click="startAll"
          >
            <Play />{{ tr("Chạy tất cả", "Start all") }}
          </button>
          <button
            class="outline"
            :disabled="!!busy || !running"
            @click="act('Dừng', 'stop')"
          >
            <Square />{{ tr("Dừng", "Stop") }}
          </button>
        </div>
        <button class="w-full" v-for="s in services" @click="change(7)">
          <i :class="{ on: s.State === 'running' }" />{{ s.ID
          }}<span class="mono ml-auto"
            >{{ s.Version }} · {{ s.Ports.join(" / ") }}</span
          >
        </button>
      </div>
      <div class="grid grid-cols-3 gap-2">
        <button
          class="outline"
          @click="open('localhost')"
          :disabled="!localReady"
        >
          localhost
        </button>
        <button class="outline" @click="open('www')">www</button>
        <button class="outline" @click="terminal('')">Terminal</button>
        <button v-for="i in [1, 6, 10]" class="outline" @click="change(i)">
          {{ en ? english[i] : nav[i][0] }}
        </button>
      </div>
    </div>
    <aside v-show="!compact">
      <div class="brand">
        <span><Layers3 :size="22" /></span>DevStack
      </div>
      <button class="palette-launch" @click="togglePalette"><Search/>{{ tr("Tìm nhanh","Search") }}<kbd>Ctrl K</kbd></button>
      <button
        v-for="([label, icon], i) in nav"
        :key="i"
        :class="{ active: i === page }"
        @click="change(i)"
      >
        <component :is="icon" /> {{ en ? english[i] : label }}
        <b v-if="i === 1">{{ projects.length }}</b>
        <b v-if="i === 12 && newTag">{{ tr("Mới", "New") }}</b>
      </button>
      <div class="grow"></div>
      <button @click="open('root')">
        <FolderOpen />{{ tr("Thư mục gốc", "Root folder") }}
      </button>
      <button @click="confirmAction('exit')">
        <Power />{{ tr("Thoát ứng dụng", "Exit app") }}
      </button>
      <footer>
        <i :class="{ on: data && !data.Error }"></i>
        {{ data ? tr("Máy cục bộ","Local") : tr("Đang kết nối","Connecting") }} <span>1.0.6</span>
      </footer>
    </aside>
    <main v-show="!compact">
      <header>
        <div class="flex items-center gap-2 text-slate-500 text-xs">
          <Server /> Local <ChevronRight />
          {{ en ? english[page] : nav[page][0] }}
        </div>
        <div class="flex items-center gap-2">
          <button
            class="icon"
            title="Ngôn ngữ điều hướng · Navigation language"
            @click="language"
          >
            {{ en ? "VI" : "EN" }}
          </button>
          <button class="icon" title="Sáng / tối" @click="theme">
            <Sun v-if="dark" /><Moon v-else />
          </button>
          <button class="icon" title="Thu gọn" @click="resize(true)">
            <Minimize2 />
          </button>
          <button
            class="plain diagnose"
            @click="change(11)"
            :disabled="!!busy"
          >
            <Stethoscope />{{ tr("Chẩn đoán", "Diagnose") }}</button
          ><button class="primary" @click="edit()" :disabled="!!busy || !data">
            <Plus />{{ tr("Tạo dự án", "New project") }}
          </button>
        </div>
      </header>
      <section v-if="data">
        <div class="heading">
          <h1>{{ en ? english[page] : nav[page][0] }}</h1>
          <span v-if="page === 0" class="sub"
            >{{ running }} / {{ services.length }} {{ tr("dịch vụ đang chạy","services running") }}</span
          >
        </div>
        <template v-if="page === 0">
          <button v-if="newTag" class="outline mb-4" @click="change(12)">
            <Download />{{ tr("Có bản cập nhật", "Update available") }} {{ newTag }} <ChevronRight />
          </button>
          <div class="hero">
            <div class="relative z-10">
              <div
                class="flex gap-2 items-center text-xs text-emerald-200 font-semibold tracking-wider"
              >
                <Activity /> {{ tr("MÔI TRƯỜNG LOCAL","LOCAL ENVIRONMENT") }}
              </div>
              <h2>
                {{
                  running
                    ? healthy === services.length
                      ? tr("Đang hoạt động","Running")
                      : tr("Đang chạy một phần","Partially running")
                    : needsInstall
                      ? tr("Cài đặt môi trường","Install environment")
                      : services.length
                        ? tr("Sẵn sàng khởi động","Ready to start")
                        : tr("Thiết lập lần đầu","First setup")
                }}
              </h2>
              <div class="flex gap-2">
                <button v-if="!services.length" class="mint" @click="change(4)">
                  <Settings2 />Chọn dịch vụ
                </button>
                <button
                  v-else
                  class="mint"
                  :disabled="!!busy || healthy === services.length"
                  @click="startAll"
                >
                  <Download v-if="needsInstall" /><Play v-else />{{
                    needsInstall
                      ? tr("Cài và chạy tất cả", "Install and start all")
                      : tr("Chạy tất cả", "Start all")
                  }}
                </button>
                <button
                  v-if="services.length"
                  class="ghost"
                  :disabled="!!busy || !running"
                  @click="act('Đang dừng', 'stop')"
                >
                  <Square />{{ tr("Dừng", "Stop") }}
                </button>
                <button
                  v-if="running"
                  class="ghost"
                  title="Khởi động lại tất cả"
                  :disabled="!!busy"
                  @click="act('Đang khởi động lại', 'restart')"
                >
                  <RotateCw />
                </button>
              </div>
            </div>
            <svg
              viewBox="0 0 280 170"
              class="art"
              fill="none"
              stroke-linejoin="round"
            >
              <defs>
                <pattern
                  id="grid"
                  width="16"
                  height="16"
                  patternUnits="userSpaceOnUse"
                >
                  <circle cx="2" cy="2" r="1" fill="#92e7c8" opacity=".32" />
                </pattern>
              </defs>
              <rect width="280" height="170" fill="url(#grid)" />
              <g
                v-for="v in [2, 1, 0]"
                :key="v"
                :transform="'translate(0 ' + v * 27 + ')'"
                stroke="#83e8c7"
                stroke-width="1.35"
              >
                <path
                  d="M52 56L145 12L238 56V66L145 110L52 66Z"
                  fill="#104541"
                />
                <path
                  d="M52 56L145 12L238 56L145 100Z"
                  :fill="v === 0 ? '#28645c' : '#1b504c'"
                />
                <path
                  d="M145 100v10 M175 86l24 -11"
                  stroke="#d2fff0"
                  stroke-width="2"
                />
              </g>
              <path
                d="M130 48l-18 9 18 9m30-18 18 9-18 9m-9-24-12 30"
                stroke="#baffde"
                stroke-width="4"
              />
            </svg>
          </div>
          <div class="panel metrics mt-4">
            <button @click="change(7)" :title="tr('CPU tính theo một lõi','CPU relative to one core')"><Gauge/>CPU <strong>{{ usage.cpu }}%</strong></button>
            <button @click="change(7)"><HardDrive/>RAM <strong>{{ usage.memory }} MiB</strong></button>
            <button @click="change(1)"><FolderKanban/>{{ tr("Dự án","Projects") }} <strong>{{ projects.length }}</strong></button>
          </div>
          <div v-if="recent.length" class="flex flex-wrap items-center gap-2 mt-4">
            <span class="sub">{{ tr("Gần đây","Recent") }}</span>
            <button v-for="p in recent" :key="p.Name" class="outline" @click="open('url:'+p.Name)">{{ p.Domain }}<ArrowUpRight/></button>
          </div>
          <div v-if="localhost" class="panel mt-4 py-3 px-4">
            <div class="flex items-center flex-wrap gap-2">
              <Globe2 class="text-teal-700" /><strong>Localhost</strong>
              <span class="sub">PHP {{ localhost.Version }}</span>
              <button class="plain ml-auto" @click="open('www')">
                <FolderOpen />www
              </button>
              <button
                class="outline"
                v-if="data.Config.LocalTLS"
                :title="localAddress(true)"
                :disabled="!localReady"
                @click="open('localtls')"
              >
                HTTPS
              </button>
              <button
                class="primary"
                :title="localAddress(false)"
                :disabled="!localReady"
                @click="open('localhost')"
              >
                Mở localhost<ArrowUpRight />
              </button>
            </div>
            <div class="sub mt-2">
              {{ localAddress(false) }} ·
              {{
                localReady
                  ? "Đặt tệp PHP trực tiếp trong www."
                  : "Chạy PHP và Caddy để mở trang, không cần tạo dự án."
              }}
            </div>
            <div
              v-if="!data.Config.MySQL"
              class="flex items-center flex-wrap gap-2 mt-2"
            >
              <span class="sub">MySQL đang tắt trong cấu hình.</span>
              <button
                class="outline ml-auto"
                :disabled="!!running || !!busy"
                @click="act('Bật MySQL', 'mysql', mysqlChoice)"
              >
                Bật MySQL {{ mysqlChoice }}
              </button>
              <button class="plain" @click="change(4)">Cài đặt</button>
            </div>
          </div>
          <h3>
            {{ tr("Dịch vụ","Services") }} <span class="count">{{ services.length }}</span>
          </h3>
          <div class="panel">
            <div v-if="!services.length" class="empty">
              <Box />Bật localhost hoặc MySQL trong Cài đặt.
            </div>
            <div class="service" v-for="s in services" :key="s.ID">
              <div class="flex gap-3 items-center min-w-0">
                <div :class="'tile ' + s.Kind">
                  {{
                    s.Kind === "node"
                      ? "JS"
                      : s.Kind === "php"
                        ? "php"
                        : s.Kind === "mysql"
                          ? "my"
                          : s.Kind.slice(0, 2).toUpperCase()
                  }}
                </div>
                <div class="min-w-0">
                  <strong class="block truncate" :title="s.ID">{{
                    sharedPHP(s)
                      ? "PHP dùng chung"
                      : s.ID === "php"
                      ? "PHP · localhost"
                      : s.ID === "caddy"
                        ? "Caddy"
                        : s.ID === "mysql"
                          ? "MySQL"
                          : s.ID
                  }}</strong>
                  <div class="sub">{{ s.Version }}<span v-if="s.Kind === 'php'"> · {{ s.Requests }} yêu cầu</span></div>
                  <details v-if="sharedPHP(s)" class="sub break-words">
                    <summary class="cursor-pointer">{{ phpSites(s).length }} site · {{ s.PIDs?.length || 0 }}/{{ s.MaxWorkers }} worker</summary>
                    <div v-for="name in phpSites(s)" :key="name">{{ name }}</div>
                  </details>
                </div>
              </div>
              <span class="mono">{{ s.Ports.join(" / ") }}</span>
              <span
                :class="'badge ' + s.State"
                :title="s.Detail || 'PID ' + (s.PIDs || []).join(', ')"
                ><i></i>{{ en ? s.State : labels[s.State] }}</span
              >
              <div class="flex justify-end gap-1">
                <button class="icon" title="Xem log" @click="showLog(s.ID)">
                  <ScrollText />
                </button>
                <button
                  v-if="s.State === 'missing'"
                  class="icon"
                  title="Mở kho gói"
                  @click="change(2)"
                >
                  <Download />
                </button>
                <button
                  v-else
                  class="icon"
                  :disabled="!!busy"
                  :title="s.PID ? 'Dừng' : 'Chạy'"
                  @click="serviceAction(s)"
                >
                  <Square v-if="s.PID" /><Play v-else />
                </button>
                <button
                  class="icon"
                  title="Khởi động lại"
                  :disabled="!s.PID || !!busy"
                  @click="serviceAction(s, true)"
                >
                  <RotateCw />
                </button>
              </div>
            </div>
          </div>
          <h3>{{ tr("Hoạt động gần đây","Recent activity") }}</h3>
          <div class="panel">
            <div v-if="!data.Events" class="empty">Chưa có hoạt động</div>
            <div
              v-for="(v, i) in data.Events?.slice(0, 5)"
              :key="i"
              class="row"
            >
              <span class="mono">{{ v.Time }}</span
              ><strong>{{ v.Service }}</strong
              ><span class="truncate" :title="v.Message">{{ v.Message }}</span>
            </div>
          </div>
        </template>
        <template v-if="page === 1">
          <div class="flex gap-3 items-center mb-4 flex-wrap">
            <button class="outline" @click="pickProject" :disabled="!!busy"><FolderOpen/>Liên kết thư mục ngoài www</button>
            <button class="plain" @click="change(11)">Kiểm tra tên miền</button>
            <span class="sub">Máy chủ web có thể khởi động lại khi lưu.</span>
          </div>
          <div class="panel px-4 py-3 mb-4">
            <div class="flex items-center justify-between">
              <strong>Phát hiện trong www · {{ candidates.length }}</strong>
              <button
                class="outline"
                @click="scan"
                :disabled="scanning || !!busy"
              >
                <RotateCw :class="{ 'animate-spin': scanning }" />Quét lại
              </button>
            </div>
            <div
              v-for="p in candidates"
              :key="p.Name"
              class="flex gap-2 items-center mt-2"
            >
              <span class="badge">{{
                p.Runtime === "php" ? "PHP" : "Node.js"
              }}</span
              ><code>{{ p.Domain }}</code>
              <button
                class="plain ml-auto"
                @click="adopt(p)"
                :disabled="!!busy"
              >
                Xem và thêm <ChevronRight />
              </button>
            </div>
            <div class="sub mt-2" v-if="!candidates.length">
              Tự nhận thư mục web public, web, htdocs và dự án Node có server.js
              hoặc script dev/start.
            </div>
          </div>
          <div v-if="!projects.length" class="panel empty">
            Chưa có dự án. Nhấn “Tạo dự án” để bắt đầu.
          </div>
          <input
            v-if="projects.length"
            class="mb-3"
            v-model="filter"
            placeholder="Tìm tên dự án, tên miền, framework…"
          />
          <div v-if="projects.length && !found.length" class="empty">
            Không tìm thấy dự án
          </div>
          <div class="grid grid-cols-2 gap-4 projectGrid">
            <article class="panel" v-for="p in found" :key="p.Name">
              <div class="flex items-center justify-between">
                <div class="flex gap-2 items-center min-w-0">
                  <button class="icon" title="Ghim dự án" @click="star(p.Name)">
                    <Star
                      :fill="favorites.includes(p.Name) ? '#f7bc54' : 'none'"
                    /></button
                  ><strong class="truncate text-base">{{ p.Name }}</strong>
                </div>
                <button class="icon" title="Chỉnh sửa" @click="edit(p)">
                  <Pencil />
                </button>
              </div>
              <button class="link" @click="open('url:' + p.Name)">
                {{ url(p) }}<ArrowUpRight />
              </button>
              <div v-if="p.Automatic" class="sub">Smart Domain · {{ p.Root }} · tự nhận diện</div>
              <div v-if="p.External" class="flex items-center gap-2">
                <span class="sub truncate grow" :title="p.External">{{ p.External }}</span>
                <button class="plain shrink-0" :disabled="!!busy" @click="confirmAction('unlink:'+p.Name)">Gỡ liên kết</button>
              </div>
              <div class="flex items-center gap-3">
                <span class="badge">{{
                  p.Runtime === "node" ? "Node " + p.Node : "PHP " + p.PHP
                }}</span
                ><span class="mono"> :{{ processFor(p)?.Ports.join(" / ") || p.Port }}</span
                ><button
                  class="icon ml-auto"
                  title="Mở Terminal"
                  @click="terminal(p.Name)"
                >
                  <SquareTerminal /></button
                ><button
                  class="icon"
                  title="Cơ sở dữ liệu"
                  @click="openDB(p.Database)"
                >
                  <Database /></button
                ><button
                  class="icon"
                  title="Thư mục dự án"
                  @click="open('dir:' + p.Name)"
                >
                  <FolderOpen />
                </button>
              </div>
              <div class="flex gap-2 items-center mt-3 flex-wrap">
                <span class="sub grow">{{ data.Frameworks?.[p.Name] }}</span>
                <button class="outline" @click="open('code:' + p.Name)">
                  VS Code
                </button>
                <button
                  class="outline"
                  :disabled="!!busy || !processFor(p)"
                  @click="serviceAction(processFor(p))"
                >
                  {{
                    processFor(p)?.PID
                      ? (sharedPHP(processFor(p)) ? "Dừng nhóm" : "Dừng")
                      : processFor(p)?.State === "missing"
                        ? "Cài gói"
                        : (sharedPHP(processFor(p)) ? "Chạy nhóm" : "Chạy")
                  }}
                </button>
              </div>
            </article>
          </div>
          <h3>Tên miền cục bộ</h3>
          <div class="panel pad">
            <p v-if="data.HostsIssue">{{ data.HostsIssue }}</p>
            <p v-else-if="data.HostsPending">Có thay đổi. Đồng bộ một lần cho tất cả tên miền, kể cả khi cần gỡ các mục cũ.</p>
            <p v-else>Hosts đã đồng bộ. Các tên miền .localhost được bỏ qua.</p>
            <pre v-if="hostSites.length">{{ hostSites.map(p => "127.0.0.1  " + p.Domain).join("\n") }}</pre>
            <button class="outline mr-2" @click="change(11)">Kiểm tra DNS và HTTPS</button>
            <button
              class="outline"
              :disabled="!!busy || !data.HostsPending"
              @click="confirmAction('hosts-apply')"
            >
              Đồng bộ hosts · quyền quản trị
            </button>
          </div>
        </template>
        <template v-if="page === 2">
          <p>
            Các gói Windows x64 được kiểm tra SHA-256 trước khi giải nén. Mỗi
            phiên bản nằm trong thư mục riêng.
          </p>
          <div class="flex gap-3 items-center flex-wrap my-4">
            <input class="flex-1 min-w-40" type="search" placeholder="Tìm gói…" aria-label="Tìm gói" v-model="packageFilter" />
            <label><input type="checkbox" v-model="installedOnly" /> Đã cài</label>
            <button class="outline" :disabled="!cacheSize || !!busy" @click="confirmAction('clean-cache')">Dọn bộ cài · {{ (cacheSize / 1048576).toFixed(1) }} MiB</button>
          </div>
          <details class="panel pad mb-4">
            <summary class="cursor-pointer">Công cụ Terminal và gói cục bộ</summary>
            <p>Sau khi cài, mở Terminal mới và chạy bun, mailpit (8025), meilisearch (7700) hoặc adminer (9080). Nhấn Ctrl+C để dừng.</p>
            <p>Với bản Windows tin cậy do bạn cung cấp, đặt minio.exe hoặc memcached.exe trong bin/&lt;tên&gt;/&lt;phiên-bản&gt;/ và mở Terminal mới.</p>
          </details>
          <p v-if="!packageGroups.length" class="empty">Không có gói phù hợp.</p>
          <template
            v-for="k in packageGroups"
            :key="k"
          >
            <h3>
              {{ titles[k] }}
            </h3>
            <div class="panel">
              <div class="row" v-for="p in versions(k).filter(x => !installedOnly || x.Installed)" :key="p.Version">
                <span v-if="p.Newer" class="badge running">Bản mới</span>
                <Box /><strong>{{ p.Version }}</strong
                ><span class="sub">{{
                  p.URL ? "Windows x64" : "Gói cục bộ"
                }}</span
                ><span
                  v-if="p.Installed"
                  class="ml-auto flex gap-2 text-teal-700"
                  ><Check />Đã cài</span
                ><button
                  v-else
                  class="outline ml-auto"
                  :disabled="!!busy"
                  @click="
                    act(
                      'Đang cài ' + p.Kind + ' ' + p.Version,
                      'install',
                      p.Kind + '@' + p.Version,
                    )
                  "
                >
                  <Download />Cài đặt
                </button>
              </div>
            </div>
          </template>
        </template>
        <template v-if="page === 3">
          <div class="flex flex-wrap gap-2 items-center mb-3">
            <Terminal /><select
              aria-label="Nhật ký dịch vụ" class="w-44"
              v-model="selected"
              @change="showLog(selected)"
            >
              <option
                v-for="id in new Set([
                  'caddy',
                  'php',
                  'mysql',
                  ...services.map((s) => s.ID),
                ])"
                :key="id"
              >
                {{ id }}
              </option></select
            >
            <input type="search" v-model="logSearch" class="flex-1 min-w-36" aria-label="Tìm trong nhật ký" placeholder="Tìm trong nhật ký…" />
            <select class="w-36" v-model="logLevel" aria-label="Mức độ">
              <option value="">Mọi mức độ</option>
              <option value="error">Lỗi</option>
              <option value="warning">Cảnh báo</option>
              <option value="info">Thông tin</option>
            </select>
            <button class="outline" @click="paused = !paused; if (!paused) refresh()">{{ paused ? "Tiếp tục" : "Tạm dừng" }}</button>
          </div>
          <div class="sub mb-2">{{ lines.length }} dòng · 32 KiB gần nhất · {{ paused ? "Đã tạm dừng" : "Tự cập nhật mỗi 2,2 giây" }}</div>
          <pre class="logs" ref="logBox"><span v-for="(line,i) in lines" :key="i" :class="'line-' + line.level">{{ line.text }}</span><span v-if="!lines.length">{{ log ? "Không có dòng phù hợp" : "Đang đọc…" }}</span></pre>
        </template>
        <template v-if="page === 4">
          <form
            class="panel pad"
            @submit.prevent="
              act('Lưu cài đặt', 'settings', JSON.stringify(prefs))
            "
          >
            <div class="grid grid-cols-2 gap-4">
              <label
                >HTTP<input
                  type="number"
                  v-model.number="prefs.HTTP"
                  min="1"
                  max="65535"
                  required /></label
              ><label
                >HTTPS<input
                  type="number"
                  v-model.number="prefs.HTTPS"
                  min="1"
                  max="65535"
                  required
              /></label>
              <label
                >Caddy<select v-model="prefs.Caddy">
                  <option
                    v-for="p in versions('caddy')"
                    :key="p.Version"
                    :value="p.Version"
                  >
                    {{ p.Version }}{{ p.Installed ? "" : " · chưa cài" }}
                  </option>
                </select></label
              >
              <label
                >Cổng MySQL<input
                  type="number"
                  v-model.number="prefs.DBPort"
                  min="1"
                  max="65535"
                  required
              /></label>
              <label
                >MySQL<select v-model="prefs.MySQL">
                  <option value="">Tắt</option>
                  <option
                    v-for="p in versions('mysql')"
                    :key="p.Version"
                    :value="p.Version"
                  >
                    {{ p.Version }}{{ p.Installed ? "" : " · chưa cài" }}
                  </option>
                </select></label
              >
              <label
                >Localhost<select v-model="prefs.LocalMode">
                  <option value="auto">Tự động khi chưa có dự án</option>
                  <option value="always">Luôn bật cùng các dự án</option>
                  <option value="off">Tắt</option>
                </select></label
              >
              <label
                >PHP cho localhost<select v-model="prefs.LocalPHP">
                  <option
                    v-for="k in versions('php')"
                    :key="k.Version"
                    :value="k.Version"
                  >
                    {{ k.Version }}{{ k.Installed ? "" : " · chưa cài" }}
                  </option>
                </select></label
              >
              <label
                >Cổng PHP FastCGI<input
                  type="number"
                  required
                  min="1"
                  max="65535"
                  v-model.number="prefs.PHPPort"
              /></label>
              <div class="col-span-2 border-t pt-3">
                <h3>Smart Domain</h3>
                <label>Đuôi tên miền cho dự án mới và tự nhận diện
                  <select v-model="prefs.DomainSuffix">
                    <option v-for="ext in ['.test', '.dev.test', '.local', '.localhost']" :key="ext">{{ ext }}</option>
                  </select>
                </label>
                <label class="flex gap-2 items-center"><input type="checkbox" v-model="prefs.SmartDomains" />Tự nhận diện website trong www</label>
                <p class="sub">Chỉ bật khi tin cậy mã nguồn. DevStack phục vụ index.php hoặc index.html trong public, web hoặc htdocs. Các dự án có cấu hình riêng giữ nguyên tên miền.</p>
                <label class="flex gap-2 items-center"><input type="checkbox" v-model="prefs.DomainTLS" :disabled="!prefs.SmartDomains" />HTTPS cho website tự nhận diện</label>
                <label class="flex gap-2 items-center"><input type="checkbox" v-model="prefs.AutoHosts" />Tự đồng bộ khối DevStack trong hosts nếu có quyền ghi</label>
                <p class="sub">Nếu cần quyền quản trị, vào Dự án để đồng bộ tất cả thay đổi trong một lần. Đuôi .localhost không cần ghi hosts.</p>
              </div>
              <label>Hiệu năng PHP
                  <select v-model="prefs.PHPProfile">
                    <option value="eco">Eco · 1 worker</option>
                    <option value="balanced">Balanced · 1–4 worker</option>
                    <option value="performance">Performance · 2–8 worker</option>
                    <option value="custom">Custom · tùy chỉnh</option>
                  </select>
                </label>
                <label v-if="prefs.PHPProfile === 'custom'">Worker tối đa mỗi nhóm
                  <select v-model.number="prefs.PHPWorkers">
                    <option v-for="n in 8" :key="n" :value="n">{{ n }}</option>
                  </select>
                </label>
              <label class="flex gap-2 items-center"
                ><input type="checkbox" v-model="prefs.LocalTLS" />Bật HTTPS cho
                localhost</label
              >
              <div class="flex items-end justify-end col-span-2">
                <button class="primary" :disabled="!!busy || !!running">
                  <Check />Lưu cài đặt
                </button>
              </div>
            </div>
            <p class="mt-5 mb-0">
              Dừng tất cả dịch vụ trước khi lưu. Mỗi bản MySQL dùng dữ liệu
              riêng. Mật khẩu root nằm trong
              data/mysql-&lt;version&gt;.password.
            </p>
          </form>
          <MySQLAccess
            v-if="data.Config.MySQL"
            :version="data.Config.MySQL"
            :port="data.Config.DBPort"
            :online="
              services.some(
                (s) => s.ID === 'mysql' && s.State === 'running' && !s.Detail,
              )
            "
          />
          <label v-if="data.Config.MySQL" class="mt-4"
            ><input
              type="checkbox"
              :checked="data.AutoMySQL"
              :disabled="!!busy"
              @change="
                act(
                  'Khởi động MySQL cùng DevStack',
                  'mysql-auto',
                  data.AutoMySQL ? 'off' : 'on',
                )
              "
            />
            Khởi động MySQL khi mở DevStack</label
          >
          <h3><ShieldCheck /> HTTPS cục bộ</h3>
          <div class="panel pad">
            <p>
              Khởi động dự án HTTPS để tạo CA. Chỉ tin cậy khi bạn kiểm soát thư
              mục này. Thao tác áp dụng cho tài khoản Windows hiện tại.
            </p>
            <div class="flex gap-2">
              <button class="outline" @click="confirmAction('trust')">
                Tin cậy CA</button
              ><button class="plain" @click="confirmAction('untrust')">
                Gỡ CA
              </button>
            </div>
          </div>
          <h3>Vị trí dữ liệu</h3>
          <code>{{ data.Home }}</code>
        </template>
        <div v-if="terminalLoaded" v-show="page === 5">
          <Console
            :active="page === 5"
            :projects="projects.map((p) => p.Name)"
            :launch="launch"
          />
        </div>
        <Health v-if="page === 11" @nav="change" @log="showLog" @open="open" />
        <Updates v-show="page === 12" :result="updateResult" :busy="!!busy"
          @available="newTag = $event" @installing="busy = $event ? 'Đang cập nhật DevStack…' : ''" />
        <Management
          v-if="page >= 7 && page <= 10"
          :key="page"
          :page="page"
          :data="data"
          :running="running"
          :busy="busy"
          :act="act"
          @nav="change"
          @log="showLog"
        />
        <div v-if="page === 6" class="flex items-center gap-2 mb-4">
          <span class="sub">Kết nối</span>
          <button v-for="server in ['mysql','mariadb']" :key="server"
            :class="dbServer === server ? 'primary' : 'outline'"
            @click="dbServer = server">
            {{server === 'mysql' ? 'MySQL' : 'MariaDB'}}
            {{ services.find(s => s.ID === server)?.Ports[0] || '· Chưa bật' }}
          </button>
        </div>
        <Databases
          v-if="page === 6"
          :key="dbServer"
          :server="dbServer"
          :initial="dbServer === 'mysql' ? dbLaunch.name : ''"
          :online="
            services.some(
              (s) => s.ID === dbServer && s.State === 'running' && !s.Detail,
            )
          "
          :install-heidi="installHeidi"
          :mysql-version="dbServer === 'mysql' ? data.Config.MySQL : ''"
          :mysql-port="data.Config.DBPort"
          :heidi="packages.some((p) => p.Kind === 'heidi' && p.Installed)"
          @packages="change(2)"
          @services="change(0)"
        />
      </section>
      <div v-else class="empty">
        <LoaderCircle class="animate-spin" />Đang kết nối bộ quản lý…
      </div>
    </main>
    <div v-if="palette" class="shade palette" @click.self="palette=false">
      <div class="modal panel" role="dialog" :aria-label="tr('Tìm nhanh','Search')" aria-modal="true">
        <div class="flex items-center gap-3"><Search/><input ref="searchBox" v-model="searchText"
          :placeholder="tr('Tìm trang, dự án hoặc nhật ký…','Search pages, projects or logs…')" @input="cursor=0" /><kbd>Esc</kbd></div>
        <div class="command-list">
          <button v-for="(item,i) in commands" :key="i" :class="{ chosen: cursor===i }" @click="selectCommand(i)" @focus="cursor=i">
            {{item.title}} <span class="ml-auto sub">{{item.hint}}</span>
          </button>
          <p v-if="!commands.length" class="empty">{{tr("Không có kết quả","No results")}}</p>
        </div>
      </div>
    </div>
    <div class="shade" v-if="popup || detail">
      <form v-if="popup" @submit.prevent="save" class="modal">
        <div class="heading">
          <h2>{{ editing ? "Cấu hình dự án" : "Tạo dự án" }}</h2>
          <button type="button" class="icon" @click="popup = false">
            <X />
          </button>
        </div>
        <label v-if="!editing && !importing"
          >Mẫu tạo nhanh<select v-model="kind" @change="choose">
            <option v-for="[id, title] in templates" :key="id" :value="id">
              {{ title }}
            </option>
          </select></label
        >
        <p v-if="form.External" style="overflow-wrap: anywhere">
          {{ form.External }} · Cấu hình lưu tại config/links. Liên kết có thể chạy mã dự án nếu máy chủ đang hoạt động. Chỉ chọn mã nguồn tin cậy.
        </p>
        <p v-else-if="importing">
          Kiểm tra mã nguồn và script trước khi thêm. DevStack chỉ ghi
          devstack.yaml.
        </p>
        <p v-if="useTemplate">
          Cần mạng và
          {{
            form.Runtime === "php" ? "PHP cùng Composer" : "Node.js cùng npm"
          }}. Khi tạo, trình quản lý gói sẽ tải và chạy các script cài đặt của
          mẫu.
        </p>
        <label
          >{{ form.External ? "Tên dự án" : "Tên thư mục trong www" }}<input
            autofocus
            required
            pattern="[a-z0-9][a-z0-9\-]*"
            maxlength="62"
            v-model="form.Name"
            :disabled="editing || (importing && !form.External)"
            placeholder="shop"
        /></label>
        <p v-if="form.Automatic">Lưu chỉnh sửa sẽ tạo devstack.yaml cho dự án này và giữ cố định tên miền.</p>
        <label
          >Tên miền<input
            v-model="form.Domain"
            :placeholder="(form.Name || 'shop') + suffix"
        /></label>
        <div class="grid grid-cols-2 gap-4">
          <label
            >Máy chủ<select
              v-model="form.Runtime"
              :disabled="!editing && !importing"
            >
              <option value="php">PHP</option>
              <option value="node">Node.js</option>
            </select></label
          >
          <label
            >Node.js<select v-model="form.Node">
              <option value="">
                {{ form.Runtime === "node" ? "24.24.0" : "Theo mặc định" }}
              </option>
              <option
                v-for="k in versions('node')"
                :key="k.Version"
                :value="k.Version"
              >
                {{ k.Version }}{{ k.Installed ? "" : " · chưa cài" }}
              </option>
            </select></label
          >
          <label v-if="form.Runtime !== 'node'"
            >PHP<select v-model="form.PHP">
              <option
                v-for="k in versions('php')"
                :key="k.Version"
                :value="k.Version"
              >
                {{ k.Version }}{{ k.Installed ? "" : " · chưa cài" }}
              </option>
            </select></label
          ><label v-if="form.Runtime !== 'node'"
            >Thư mục web<select v-model="form.Root" :disabled="useTemplate">
              <option>public</option>
              <option>web</option>
              <option>htdocs</option>
            </select></label
          >
        </div>
        <label v-if="form.Runtime === 'php'">Chế độ PHP
          <select v-model="form.PHPMode">
            <option value="auto">Auto · dùng chung nếu không có INI riêng</option>
            <option value="shared">Shared · cho phép dùng chung khi INI giống hệt</option>
            <option value="isolated">Isolated · chạy PHP riêng</option>
          </select>
          <span class="sub">Chỉ các site cùng phiên bản PHP mới có thể dùng chung. Dừng nhóm sẽ dừng PHP cho mọi site trong nhóm.</span>
        </label>
        <label v-if="form.Runtime === 'node' && !useTemplate"
          >Script npm · bỏ trống để chạy server.js<input
            v-model="form.Script"
            placeholder="dev"
        /></label>
        <label
          >Database liên kết · tùy chọn<input
            v-model="form.Database"
            placeholder="shop_db"
        /></label>
        <div v-if="!editing && !importing" class="mb-4">
          <div class="flex gap-4 flex-wrap">
            <label class="flex gap-2 items-center"><input type="checkbox" v-model="initGit" />Git init</label>
            <label class="flex gap-2 items-center"><input type="checkbox" v-model="makeEnv" :disabled="createDB" />.env</label>
            <label class="flex gap-2 items-center"><input type="checkbox" v-model="createDB" @change="makeEnv = createDB || makeEnv" />Tạo MySQL</label>
          </div>
          <p v-if="createDB" class="sub mt-2">Tạo database mới và tài khoản riêng trong .env. Cần MySQL đang chạy. Nếu bỏ trống, tên database lấy từ tên dự án.</p>
          <p v-if="useTemplate" class="sub mt-2">Mẫu tải gói và có thể chạy script cài đặt của framework.</p>
        </div>
        <label
          >{{ form.Runtime === "php" ? "Cổng PHP dự phòng" : "Cổng dịch vụ" }} · 0 để tự chọn khi tạo<input
            type="number"
            :min="editing ? 1 : 0"
            max="65535"
            required
            v-model.number="form.Port"
        /></label>
        <label class="flex gap-2 items-center"
          ><input type="checkbox" v-model="form.HTTPS" />Bật HTTPS nội bộ</label
        >
        <label class="flex gap-2 items-center"
          ><input type="checkbox" v-model="form.Alias" />Chuyển localhost/{{
            form.Name || "tên-dự-án"
          }}
          sang tên miền dự án</label
        >
        <p>
          Dùng .test, .dev.test, .local hoặc .localhost. Với Node.js, chỉ chạy mã
          tin cậy và dùng HOST=127.0.0.1, PORT theo môi trường.
        </p>
        <p v-if="failure" class="result warn mb-3">{{ failure }}</p>
        <button class="primary w-full" :disabled="!!busy">
          {{
            busy ||
            (editing ? "Lưu thay đổi" : importing ? "Thêm dự án" : "Tạo dự án")
          }}
        </button>
      </form>
      <div v-else class="modal">
        <h2>Xác nhận</h2>
        <p class="mt-4">{{ detail }}</p>
        <div class="flex justify-end gap-2">
          <button class="plain" @click="detail = ''">Hủy</button
          ><button class="primary" @click="agree">Đồng ý</button>
        </div>
      </div>
    </div>
    <div
      class="toast"
      v-if="busy || failure || notice"
      :class="{ error: failure }"
    >
      <LoaderCircle v-if="busy" class="animate-spin" /><CircleAlert
        v-else-if="failure"
      /><Check v-else /><span>{{ busy || failure || notice }}</span>
      <button v-if="failure && !busy && page !== 11" @click="change(11)" class="shrink-0 underline">Chẩn đoán</button
      ><button
        v-if="!busy"
        @click="
          failure = '';
          notice = '';
        "
      >
        <X />
      </button>
    </div>
  </div>
</template>
