// Thanh công cụ overlay (chỉ hiển thị) – đặt ở cạnh chọn trong Cài đặt (trái / phải xếp dọc), tự ẩn, hiện khi chuột sát
// cạnh đó. Màn hẹp thì ẩn nhãn (chỉ icon), còn dài nữa thì xuống hàng – công thức ở overlay/toolbarLayout.
// Ba dạng: xem riêng một node, xem trước, các công cụ đặt điểm / vùng. Mặc định thu gọn một hàng / cột chỉ còn nút cần
// ngay, nút ⋯ mở phần còn lại (nhớ trên máy).
import { tr, useT } from '../../i18n';
import { ReactNode } from 'react';
import { app } from '../../../wailsjs/go/models';
import { PageKindPicker } from '../MockPage';
import { Play, Region, SelectIcon, StepIcon, Stop, Target } from '../icons';
import { Step, stepLabel } from '../../types';
import type { OverlayTool } from '../../windowMode';
import type { BranchChoices, BranchNode } from '../../flow/preview';
import { BranchMenu } from './BranchMenu';
import { barLayout, barPlacement, BarMode, BarSide } from '../../overlay/toolbarLayout';
import { useViewport } from './hooks';
import { AppPicker } from './AppPicker';
import { usePersistedFlag } from '../../usePersistedFlag';
import type { WindowChoice } from '../../overlay/windowChoices';

export const TOOLS: { id: OverlayTool; label: string; soon?: string; icon: ReactNode }[] = [
  { id: 'point', get label() { return tr('ot.point'); }, icon: <StepIcon type="click" /> },
  { id: 'drag', get label() { return tr('ot.drag'); }, icon: <StepIcon type="drag" /> },
  { id: 'region', get label() { return tr('ot.region'); }, icon: <Region /> },
  { id: 'select', get label() { return tr('ot.select'); }, icon: <SelectIcon /> },
  { id: 'capture', get label() { return tr('ot.capture'); }, icon: <StepIcon type="waitImage" /> },
];
const SPEEDS = [1, 2, 4];
// group/bar: data-vertical / data-compact đặt ở khung thanh – con đổi theo bằng biến thể group-data.
const toolBtn = 'flex h-7 items-center gap-1.5 rounded-md px-2 text-[12px] font-semibold group-data-[compact]/bar:px-1.5 group-data-[vertical]/bar:w-full group-data-[vertical]/bar:justify-start';
const Label = ({ children }: { children: ReactNode }) => <span className="group-data-[compact]/bar:hidden">{children}</span>;
const seg = 'flex rounded-md bg-white/5 p-0.5 group-data-[vertical]/bar:flex-col';
const on = (active: boolean) => (active ? 'bg-white/14 text-white' : 'hover:bg-white/6');
const Sep = () => <span className="mx-0.5 h-4 w-px bg-white/16 group-data-[vertical]/bar:mx-0 group-data-[vertical]/bar:my-1 group-data-[vertical]/bar:h-px group-data-[vertical]/bar:w-full" />;

export type ToolbarProps = {
  side: BarSide;
  open: boolean; onEnter: () => void; onLeave: () => void; onDone: () => void;
  // xem riêng một node
  focusStep: Step | null; repicking: boolean; onToggleRepick: () => void; onShowAll: () => void;
  // xem trước
  preview: boolean; simRunning: boolean; onToggleSim: () => void; speed: number; setSpeed: (v: number) => void; onEditPoints: () => void;
  branches: BranchNode[]; choices: BranchChoices; onChooseBranch: (id: string, port: string) => void; onResetBranches: () => void;
  // công cụ; fullRegion: nút đặt vùng = cả màn (null = đang là cả màn)
  tool: OverlayTool; setTool: (t: OverlayTool) => void; fullRegion: { label: string; onClick: () => void } | null;
  displays: app.DisplayInfo[]; onPickDisplay: (i: number) => void;
  apps: WindowChoice[]; onOpenApps: () => void; onPickApp: (id: number) => void;
};

export function OverlayToolbar(p: ToolbarProps) {
  const vp = useViewport();
  const mode: BarMode = p.focusStep ? 'focus' : p.preview ? 'preview' : 'main';
  const [open, toggleOpen] = usePersistedFlag('ghosthand.overlaybar.open');
  const { vertical, compact } = barLayout(p.side, mode, p.displays.length > 1, vp, open);
  return (
    <div data-ui data-vertical={vertical || undefined} data-compact={compact || undefined} onMouseEnter={p.onEnter} onMouseLeave={p.onLeave}
      style={{ ...barPlacement(p.side, p.open), ...(vertical ? { maxHeight: `calc(100vh - 16px)` } : { maxWidth: 'calc(100vw - 16px)' }) }}
      className={`group/bar absolute flex items-center gap-0.5 rounded-lg border border-hud-line bg-hud p-1 text-hud-text shadow-[0_12px_32px_rgb(0_0_0/.4)] transition-[transform,opacity] duration-150 ${vertical ? 'flex-col items-stretch overflow-y-auto' : 'w-max flex-wrap justify-center'} ${p.open ? '' : 'pointer-events-none opacity-0'}`}>
      {p.focusStep ? <FocusTools {...p} focusStep={p.focusStep} more={open} /> : p.preview ? <PreviewTools {...p} more={open} /> : <MainTools {...p} more={open} />}
      {open && p.displays.length > 1 && <><Sep /><DisplayPicker displays={p.displays} onPick={p.onPickDisplay} /></>}
      {open && <><Sep /><AppPicker choices={p.apps} onOpen={p.onOpenApps} onPick={p.onPickApp} /></>}
      <MoreButton open={open} vertical={vertical} onToggle={toggleOpen} />
      <button onClick={p.onDone} title="Xong (Esc)" className={`${toolBtn} btn-primary font-bold`}>
        <Label>Xong <span className="font-mono text-[10px] font-normal opacity-70">Esc</span></Label>
        <svg className="hidden group-data-[compact]/bar:block" width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden><path d="M2 7.5l3.2 3L12 3.5" /></svg>
      </button>
    </div>
  );
}

// Mũi tên chỉ hướng thu lại, ba chấm = còn nút ẩn.
function MoreButton({ open, vertical, onToggle }: { open: boolean; vertical: boolean; onToggle: () => void }) {
  const t = useT();
  const label = open ? t('ot.less') : t('ot.more');
  return (
    <button onClick={onToggle} aria-expanded={open} aria-label={label} title={label}
      className="grid h-7 min-w-6 flex-none place-items-center rounded-md hover:bg-white/6">
      {open
        ? <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden><path d={vertical ? 'M3 9l4-4 4 4' : 'M9 3L5 7l4 4'} /></svg>
        : <svg width="16" height="4" viewBox="0 0 16 4" fill="currentColor" aria-hidden><circle cx="2" cy="2" r="1.6" /><circle cx="8" cy="2" r="1.6" /><circle cx="14" cy="2" r="1.6" /></svg>}
    </button>
  );
}

function FocusTools({ focusStep, repicking, onToggleRepick, onShowAll, more }: ToolbarProps & { focusStep: Step; more: boolean }) {
  const t = useT();
  return (
    <>
      <span className="flex items-center gap-1.5 px-1 text-[12px] font-semibold">
        <span className="grid h-6 w-6 place-items-center rounded-full bg-accent text-[11px] text-on-accent">{focusStep.ref}</span>
        <Label>{focusStep.ref} · {stepLabel(focusStep)}</Label>
      </span>
      <button onClick={onToggleRepick} title={repicking ? t('ot.cancelRepick') : t('sf.repick')} className={`${toolBtn} ${on(repicking)}`}>
        <Target /><Label>{repicking ? t('ot.cancelRepick') : t('sf.repick')}</Label>
      </button>
      {more && <Sep />}
      {more && <button onClick={onShowAll} title={t('ot.showAll')} className={`${toolBtn} font-normal hover:bg-white/6`}><Label>{t('ot.showAll')}</Label><span className="hidden group-data-[compact]/bar:inline">{t('ot.all')}</span></button>}
    </>
  );
}

function PreviewTools({ simRunning, onToggleSim, speed, setSpeed, onEditPoints, branches, choices, onChooseBranch, onResetBranches, more }: ToolbarProps & { more: boolean }) {
  const t = useT();
  return (
    <>
      <button onClick={onToggleSim} title={simRunning ? t('rm.stop') : t('mtt.run')} className={`${toolBtn} ${simRunning ? 'btn-danger-soft' : 'btn-primary'}`}>
        {simRunning ? <><Stop className="h-2.5 w-2.5" /><Label>{t('rm.stop')}</Label></> : <><Play className="h-3 w-3" /><Label>{t('mtt.run')}</Label></>}
      </button>
      {!more ? (
        // thu gọn: một nút, bấm xoay vòng tốc độ
        <button onClick={() => setSpeed(SPEEDS[(SPEEDS.indexOf(speed) + 1) % SPEEDS.length])} title={t('ot.speed')} aria-label={`${t('ot.speed')} ${speed}×`}
          className={`${toolBtn} justify-center font-mono font-normal hover:bg-white/6`}>{speed}×</button>
      ) : (
        <>
          <div className={seg} role="radiogroup" aria-label={t('ot.speed')}>
            {SPEEDS.map((v) => (
              <button key={v} role="radio" aria-checked={speed === v} onClick={() => setSpeed(v)}
                className={`h-6 rounded px-2 font-mono text-[12px] group-data-[compact]/bar:px-1.5 ${on(speed === v)}`}>
                {v}×
              </button>
            ))}
          </div>
          {branches.length > 0 && <BranchMenu branches={branches} choices={choices} onChoose={onChooseBranch} onReset={onResetBranches} className={`${toolBtn} font-normal`} />}
          <PageKindPicker className={`${toolBtn} font-normal`} />
          <Sep />
          <button onClick={onEditPoints} title={t('ot.editTip')} className={`${toolBtn} font-normal hover:bg-white/6`}><Label>{t('ot.edit')}</Label><span className="hidden group-data-[compact]/bar:inline">{t('ot.editShort')}</span></button>
        </>
      )}
    </>
  );
}

function MainTools({ tool, setTool, fullRegion, more }: ToolbarProps & { more: boolean }) {
  const t = useT();
  return (
    <>
      {TOOLS.filter((x) => more || x.id === tool).map((t) => (
        <button key={t.id} disabled={!!t.soon} title={t.soon ? `${t.soon}` : t.label} onClick={() => setTool(t.id)}
          className={`${toolBtn} disabled:opacity-40 ${on(tool === t.id)}`}>
          {t.icon}<Label>{t.label}</Label>
        </button>
      ))}
      {more && tool === 'region' && fullRegion && (
        <button onClick={fullRegion.onClick} className={`${toolBtn} font-normal hover:bg-white/6`}>{fullRegion.label}</button>
      )}
      {more && <>
        <Sep />
        <span className="flex items-center gap-1.5 px-1.5 text-[13px] text-hud-text/60 group-data-[compact]/bar:hidden">
          <kbd className="rounded border border-hud-line px-1.5 font-mono text-hud-text">F6</kbd>{t('ot.f6')}
        </span>
        <button onClick={() => setTool('preview')} title={t('ot.preview')} className={`${toolBtn} font-normal hover:bg-white/6`}><Label>{t('ot.preview')}</Label><span className="hidden group-data-[compact]/bar:inline">{t('ot.try')}</span></button>
      </>}
    </>
  );
}

function DisplayPicker({ displays, onPick }: { displays: app.DisplayInfo[]; onPick: (i: number) => void }) {
  const t = useT();
  return (
    <div className={seg} role="radiogroup" aria-label={t('shot.display')}>
      {displays.map((d) => (
        <button key={d.index} role="radio" aria-checked={d.current} onClick={() => onPick(d.index)}
          title={`${t('shot.dispN', { n: d.index + 1 })}${d.main ? ` ${t('shot.main')}` : ''} · ${d.rect.w} × ${d.rect.h} ${t('ot.at')} X ${d.rect.x} Y ${d.rect.y}`}
          className={`flex h-6 items-center gap-1 rounded px-1.5 ${on(d.current)}`}>
          <svg width="14" height="12" viewBox="0 0 14 12" aria-hidden><rect x="1" y="1" width="12" height="8" rx="1.5" fill="none" stroke="currentColor" strokeWidth="1.4" /><path d="M5 11h4" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" /></svg>
          <span className="font-mono text-[13px]">{d.index + 1}</span>
          {d.main && <span className="text-[11px] text-hud-text/60 group-data-[compact]/bar:hidden">{t('ot.main')}</span>}
        </button>
      ))}
    </div>
  );
}
