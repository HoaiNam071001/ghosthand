// Hàng tab + thân ribbon kiểu Word (bước 63) – chỉ hiển thị: tab, nhóm nút (nút lớn / nhỏ, nhãn nhóm), thu gọn. Việc của từng nút
// do model.ts đưa vào; RibbonHost nối store. Dùng chung app thật và màn mẫu (#demo*).
import { ReactNode } from 'react';
import { MsgKey, useT } from '../../i18n';
import { StepIcon } from '../icons';
import { RibbonIcon } from './ribbonIcons';
import { RegionBadge, regionCaption } from './RegionBadge';
import { columnsOf, RibbonGroup, RibbonItem } from './model';
import { useRowScroll } from './useRowScroll';
import type { RibbonTabId } from '../../shellStore';

export type RibbonViewProps = {
  tabs: { id: RibbonTabId; key: MsgKey }[];
  tab: RibbonTabId;
  collapsed: boolean;
  fileActive: boolean; // trang Tệp đang mở
  groups: RibbonGroup[];
  lead?: ReactNode; // phần dính bên trái thân ribbon, không cuộn theo (ô tìm node)
  wrap?: boolean; // nhóm xuống dòng, cuộn dọc thay vì cuộn ngang (tab Chèn node – nhiều nút)
  right: ReactNode; // cạnh phải hàng tab: vòng lặp + nút Chạy
  onTab: (t: RibbonTabId) => void;
  onToggle: () => void; // thu gọn / mở ribbon
  onFile: () => void;
};

export default function RibbonView({ tabs, tab, collapsed, fileActive, groups, lead, wrap, right, onTab, onToggle, onFile }: RibbonViewProps) {
  const tt = useT();
  const rows = useRowScroll(!!wrap && !collapsed, groups);
  return (
    <div className={`flex-none bg-chrome ${fileActive ? 'invisible' : ''}`} aria-hidden={fileActive}>
      <div role="tablist" aria-label="Ribbon" className="drag flex h-[34px] items-end gap-0.5 px-2.5">
        <button onClick={onFile} aria-pressed={fileActive} title={tt('rb.t.file')}
          className={`mb-0.5 h-[26px] rounded-[7px] border px-3 font-semibold ${fileActive ? 'border-transparent bg-accent-soft text-accent-text' : 'border-line bg-soft text-ink hover:bg-hover'}`}>{tt('rb.file')}</button>
        {tabs.map((t) => (
          <button key={t.id} role="tab" aria-selected={!fileActive && tab === t.id} onClick={() => onTab(t.id)} onDoubleClick={onToggle}
            className={`relative h-[30px] rounded-t-[7px] px-3 hover:bg-hover ${!fileActive && tab === t.id ? 'font-semibold text-ink' : 'text-muted hover:text-ink'}`}>
            {tt(t.key)}
            {!fileActive && tab === t.id && <span className="absolute inset-x-[28%] bottom-0 h-[3px] rounded-sm bg-accent" />}
          </button>
        ))}
        <div className="mb-[3px] ml-auto flex items-center gap-1.5">{right}</div>
      </div>
      {!collapsed && (
        <div className="relative flex h-[98px] border-y border-line bg-surface">
          {lead}
          {/* wrap: lề trên / dưới để ngoài phần cuộn (my), không thì hàng kề bên lộ ra ở đó */}
          <div ref={rows.ref} role="tabpanel" className={`flex min-w-0 flex-1 ${wrap ? '[scrollbar-width:none] mr-9 ml-2 my-1.5 flex-wrap content-start overflow-x-hidden overflow-y-auto' : 'items-stretch overflow-x-auto overflow-y-hidden py-1.5 pr-9 pl-2'}`}>
            {groups.map((g) => <Group key={g.id} group={g} wrap={wrap} />)}
          </div>
          {wrap && (rows.more.up || rows.more.down) && (
            <div className="absolute top-1.5 right-1 flex w-7 flex-col items-center gap-0.5">
              <RowButton label={tt('rb.rowUp')} off={!rows.more.up} onClick={() => rows.step(-1)}>▲</RowButton>
              <RowButton label={tt('rb.rowDown')} off={!rows.more.down} onClick={() => rows.step(1)}>▼</RowButton>
            </div>
          )}
          <button onClick={onToggle} aria-label={tt('rb.collapse')} title={tt('rb.t.collapse')}
            className="absolute right-1 bottom-1 grid h-7 w-7 place-items-center rounded-md bg-surface/90 text-muted hover:bg-hover hover:text-ink">
            <RibbonIcon name="up" className="h-3.5 w-3.5" />
          </button>
        </div>
      )}
    </div>
  );
}

function RowButton({ label, off, onClick, children }: { label: string; off: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button onClick={onClick} disabled={off} aria-label={label} title={label}
      className="grid h-[22px] w-7 place-items-center rounded-md text-[9px] text-muted hover:bg-hover hover:text-ink disabled:opacity-35 disabled:hover:bg-transparent">{children}</button>
  );
}

// wrap: nhóm dài hơn cửa sổ gãy thành nhiều hàng, hàng nào cũng cao đủ 3 nút (65 px) để hàng dưới không lộ ra; khe giữa hai hàng bằng
// đúng chỗ của nhãn, nhãn dính đáy nên hàng nào cũng thấy tên nhóm.
function Group({ group, wrap }: { group: RibbonGroup; wrap?: boolean }) {
  return (
    <div role="group" aria-label={group.label} className={`flex flex-none flex-col border-r border-line px-2 last:border-r-0 ${wrap ? 'max-w-full' : ''}`}>
      <div className={`flex flex-1 items-start gap-x-0.5 ${wrap ? 'flex-wrap content-start gap-y-[22px]' : ''}`}>
        {columnsOf(group.items).map((col, i) => (
          <div key={i} data-col className={`flex flex-col gap-px ${wrap ? 'min-h-[65px]' : ''}`}>{col.map((it) => <Cell key={it.id} item={it} />)}</div>
        ))}
      </div>
      <div className={`truncate pt-0.5 pb-1 text-center text-[11px] text-faint ${wrap ? 'sticky bottom-0' : ''}`}>{group.label}</div>
    </div>
  );
}

const tone = (it: RibbonItem) => (it.danger ? 'text-danger-text' : it.cat ? 'text-cat' : '');

function Cell({ item: it }: { item: RibbonItem }) {
  const tt = useT();
  if (it.custom) return <>{it.custom}</>;
  const big = it.size === 'big';
  const icon = it.step ? <StepIcon type={it.step} className={big ? 'h-6 w-6' : 'h-3.5 w-3.5'} />
    : it.icon ? <RibbonIcon name={it.icon} className={big ? 'h-6 w-6' : 'h-3.5 w-3.5'} /> : null;
  const on = it.active ? 'bg-accent-soft text-accent-text' : 'hover:bg-hover';
  const caption = it.region ? regionCaption(it.region, tt) : '';
  return (
    <button onClick={it.onClick} disabled={it.disabled} aria-pressed={it.active}
      title={`${it.title ?? (it.hotkey ? `${it.label} (${it.hotkey})` : it.label)}${caption ? `\n${tt('rb.region.now')}: ${caption}` : ''}`}
      className={`${it.cat ? `cat-${it.cat}` : ''} ${on} rounded-[7px] disabled:cursor-default disabled:opacity-45 disabled:hover:bg-transparent ${big
        ? `flex h-[66px] min-w-[52px] ${it.region ? 'max-w-[116px]' : 'max-w-[92px]'} flex-none flex-col items-center gap-1.5 px-2 pt-[7px] text-center text-[11.5px] leading-[1.15]`
        : 'flex h-[21px] max-w-[160px] items-center gap-1.5 pr-2 pl-1.5 text-xs whitespace-nowrap'}`}>
      <span className={`flex flex-none ${tone(it)}`}>{it.region ? <RegionBadge s={it.region} /> : icon}</span>
      <span className={big && !it.region ? 'line-clamp-2' : 'max-w-full truncate'}>{it.label}</span>
      {caption && <span className="-mt-1 max-w-full truncate text-[10.5px] text-muted">{caption}</span>}
    </button>
  );
}
