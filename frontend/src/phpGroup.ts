type Runtime = {
  ID: string;
  Members?: string[] | null;
};

export function phpSites(s?: Runtime): string[] {
  if (!s) return [];
  const members = s.Members || [];
  return s.ID === "php" ? ["localhost", ...members] : members;
}

export function sharedPHP(s?: Runtime) {
  return phpSites(s).length > 1;
}

export function groupPrompt(s: Runtime, action: string) {
  const verb = action === "restart" ? "Khởi động lại" : "Dừng";
  return verb + " PHP dùng chung cho " + phpSites(s).join(", ") + "?";
}
