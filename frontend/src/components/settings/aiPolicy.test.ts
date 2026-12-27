import { describe, expect, it } from 'vitest';
import { addApps, addHost, askAll, asksAll, hasAppRules, modeOf, notHidden, Rules, setMode } from './aiPolicy';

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
  it('Từng bước: hỏi mọi việc chưa cấm', () => {
    const all = ['click', 'text', 'shell'];
    const r: Rules = { deny: ['shell'] };
    expect(asksAll(r, all)).toBe(false);
    expect(askAll(r, all)).toEqual({ ask: ['click', 'text'] });
    expect(asksAll({ ...r, ...askAll(r, all) }, all)).toBe(true);
    expect(asksAll({ deny: all }, all)).toBe(false);
  });
  it('app riêng tư còn chưa ẩn', () => {
    expect(notHidden({}, [vault])).toEqual([vault]);
    expect(notHidden({ hideApps: [vault] }, [vault])).toEqual([]);
    expect(hasAppRules({ hideApps: [] })).toBe(false);
    expect(hasAppRules({ hideApps: [vault] })).toBe(true);
  });
});
