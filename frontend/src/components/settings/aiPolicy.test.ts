import { describe, expect, it } from 'vitest';
import { addApps, addHost, hasAppRules, modeOf, notHidden, Rules, setMode } from './aiPolicy';

const vault = { id: 'com.1password.1password', name: '1Password' };

describe('giới hạn AI', () => {
  it('thêm app: trùng id, hoặc trùng tên khi một bên gõ tay, thì bỏ', () => {
    expect(addApps(undefined, [vault])).toEqual([vault]);
    expect(addApps([vault], [vault, { name: '1password' }, { name: ' ' }])).toEqual([vault]);
    expect(addApps([vault], [{ id: 'x.beta', name: '1Password' }])).toHaveLength(2);
  });
  it('thêm trang', () => {
    expect(addHost(undefined, ' bank.vn ')).toEqual(['bank.vn']);
    expect(addHost(['bank.vn'], 'bank.vn')).toEqual(['bank.vn']);
    expect(addHost(undefined, ' ')).toEqual([]);
  });
  it('một loại thao tác chỉ ở một mức', () => {
    let r: Rules = { ask: ['shell'] };
    expect(modeOf(r, 'shell')).toBe('ask');
    r = { ...r, ...setMode(r, 'shell', 'deny') };
    expect(r).toEqual({ ask: [], deny: ['shell'] });
    expect(modeOf(r, 'shell')).toBe('deny');
    expect(setMode(r, 'shell', 'allow')).toEqual({ ask: [], deny: [] });
    expect(modeOf({}, 'click')).toBe('allow');
  });
  it('app riêng tư còn chưa ẩn', () => {
    expect(notHidden({}, [vault])).toEqual([vault]);
    expect(notHidden({ hideApps: [vault] }, [vault])).toEqual([]);
    expect(hasAppRules({ hideApps: [] })).toBe(false);
    expect(hasAppRules({ hideApps: [vault] })).toBe(true);
  });
});
