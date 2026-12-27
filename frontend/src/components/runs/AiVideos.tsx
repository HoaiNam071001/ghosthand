// Các đoạn màn hình đã quay trong ngày (76 C7) – hàng nút trên dòng thời gian của AI. Chỉ hiển thị.
import { useT } from '../../i18n';
import { Play } from '../icons';

export type AiVideo = { name: string; at: string; bytes: number };

const clock = (at: string) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });

export default function AiVideos({ videos, onOpen }: { videos: AiVideo[]; onOpen: (name: string) => void }) {
  const t = useT();
  if (videos.length === 0) return null;
  return (
    <div className="flex flex-none flex-wrap gap-1.5 border-b border-line px-4 py-2">
      {videos.map((v) => (
        <button key={v.name} onClick={() => onOpen(v.name)} title={t('ait.videoTip')}
          className="flex h-7 items-center gap-1.5 rounded-control border border-line px-2.5 text-xs hover:bg-hover">
          <Play className="h-2.5 w-2.5" />{t('ait.video', { t: clock(v.at), n: (v.bytes / 2 ** 20).toFixed(1) })}
        </button>
      ))}
    </div>
  );
}
