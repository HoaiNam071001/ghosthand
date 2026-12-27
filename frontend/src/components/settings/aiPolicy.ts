// Giới hạn AI (70) – phần tính thuần của trang Cài đặt; luật chạy ở internal/policy.
import type { policy } from '../../../wailsjs/go/models';

export type Rules = Partial<Pick<policy.Rules, 'denyApps' | 'onlyApps' | 'hideApps' | 'denyHosts' | 'onlyHosts' | 'deny' | 'ask' | 'skipRisky'>>;
export type AppRule = policy.App;
export type Mode = 'allow' | 'ask' | 'deny';

const same = (a: AppRule, b: AppRule) => (a.id && b.id ? a.id === b.id : a.name.toLowerCase() === b.name.toLowerCase());

/** Thêm app vào danh sách, bỏ trùng. */
export function addApps(list: AppRule[] | undefined, apps: AppRule[]): AppRule[] {
  const out = [...(list ?? [])];
  for (const a of apps) if ((a.id || a.name.trim()) && !out.some((b) => same(a, b))) out.push(a);
  return out;
}

export function addHost(list: string[] | undefined, host: string): string[] {
  const h = host.trim();
  return !h || list?.includes(h) ? list ?? [] : [...(list ?? []), h];
}

export const modeOf = (r: Rules, cls: string): Mode => (r.deny?.includes(cls) ? 'deny' : r.ask?.includes(cls) ? 'ask' : 'allow');

export function setMode(r: Rules, cls: string, mode: Mode): Pick<Rules, 'deny' | 'ask'> {
  const without = (l?: string[]) => (l ?? []).filter((c) => c !== cls);
  return {
    deny: mode === 'deny' ? [...without(r.deny), cls] : without(r.deny),
    ask: mode === 'ask' ? [...without(r.ask), cls] : without(r.ask),
  };
}

/** Từng bước: mọi việc chưa cấm đều hỏi trước. */
export const askAll = (r: Rules, classes: string[]): Pick<Rules, 'ask'> => ({ ask: classes.filter((c) => !r.deny?.includes(c)) });
export const asksAll = (r: Rules, classes: string[]): boolean => classes.some((c) => modeOf(r, c) === 'ask') && classes.every((c) => modeOf(r, c) !== 'allow');

/** App riêng tư trên máy chưa bị ẩn. */
export const notHidden = (r: Rules, apps: AppRule[]): AppRule[] => apps.filter((a) => !r.hideApps?.some((b) => same(a, b)));

export const hasAppRules = (r: Rules): boolean => !!(r.denyApps?.length || r.onlyApps?.length || r.hideApps?.length);
