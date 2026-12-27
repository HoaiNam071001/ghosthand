import { describe, expect, it } from 'vitest';
import { makeStep } from '../types';
import { fmtPos } from './detail';

const ref = () => 'n1';

describe('fmtGuide', () => {
  it('lời chỉ dẫn + chỗ khoanh theo từng nguồn', () => {
    const s = makeStep({ id: 'a', type: 'guide', message: ' Bấm đây ', findBy: 'text', findText: 'CC', imageSource: 'search', timeoutMs: 1000 });
    expect(fmtPos(s, ref)).toMatch(/^“Bấm đây” · .*CC/);
    expect(fmtPos({ ...s, imageSource: 'node', imageFrom: 'x' }, ref)).toBe('“Bấm đây” · chỗ n1 thấy');
    expect(fmtPos({ ...s, message: '', imageSource: 'point', points: [{ x: 3, y: 4 }] }, ref)).toMatch(/^\(chưa nhập.*3.*4/);
  });
});
