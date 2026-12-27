// Thanh mini lúc đang ra lệnh bằng giọng nói từ app khác (bước 75) – chỉ hiển thị.
import { useT } from '../../i18n';
import VoiceTalk, { VoiceTalkProps } from './VoiceTalk';

export default function VoiceBar({ onOpen, ...talk }: VoiceTalkProps & { onOpen: () => void }) {
  const t = useT();
  return (
    <div className="drag flex h-[96px] w-[540px] items-center gap-3 overflow-hidden rounded-hud border border-line bg-surface px-4 text-[13px] text-ink">
      <VoiceTalk {...talk} />
      {talk.now.phase === '' && <button onClick={onOpen} className="h-8 flex-none rounded-control border border-line bg-surface px-3 hover:bg-hover">{t('mb.openApp')}</button>}
    </div>
  );
}
