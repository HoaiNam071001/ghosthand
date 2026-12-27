// Lịch sử chạy → AI đã làm (76 C6): chọn ngày, nạp mốc từ Go, xoá nhật ký – phần nối của AiTimeline.
import { useCallback, useEffect, useState } from 'react';
import { AILogDays, AILogEvents, AILogImage, AIVideos, ClearAILog, OpenAIVideo } from '../../../wailsjs/go/app/App';
import type { screenrec } from '../../../wailsjs/go/models';
import { errorText } from '../../engineStore';
import type { AiEvent } from '../../flow/aiLog';
import { useT } from '../../i18n';
import Select from '../Select';
import { selectBox } from '../stepform/shared';
import AiTimeline from './AiTimeline';
import AiVideos from './AiVideos';

export default function AiLogView() {
  const t = useT();
  const [days, setDays] = useState<string[]>([]);
  const [day, setDay] = useState('');
  const [events, setEvents] = useState<AiEvent[]>([]);
  const [videos, setVideos] = useState<screenrec.Video[]>([]);
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState('');
  const fail = (e: unknown) => setError(errorText(e));
  useEffect(() => { Promise.resolve().then(AILogDays).then((d) => { setDays(d); setDay(d[0] ?? ''); }).catch(fail); }, []);
  useEffect(() => {
    let live = true;
    setEvents([]);
    setVideos([]);
    if (day) AILogEvents(day).then((e) => live && setEvents(e as unknown as AiEvent[])).catch(fail);
    if (day) AIVideos(day).then((v) => live && setVideos(v)).catch(fail);
    return () => { live = false; };
  }, [day]);
  const loadImage = useCallback((name: string) => AILogImage(day, name), [day]);
  const clear = () => {
    setAsking(false);
    ClearAILog().then(() => { setDays([]); setDay(''); }).catch(fail);
  };
  const btn = 'h-7 flex-none rounded-control border border-line px-2.5 text-xs hover:bg-hover';
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-none flex-wrap items-center gap-2 border-b border-line px-4 py-2">
        {day && <Select value={day} onChange={setDay} options={days.map((d) => ({ value: d, label: d }))} className={`${selectBox} w-36`} aria-label={t('ait.day')} />}
        <span className="min-w-0 flex-1 text-xs text-muted">{t('ait.note')}</span>
        {error && <span className="text-xs text-danger-text">{error}</span>}
        {day && (asking ? (
          <span className="flex flex-none items-center gap-1.5 text-xs">{t('ait.clearAsk')}
            <button onClick={clear} className="btn-danger-soft h-7 rounded-control px-2.5">{t('ait.clear')}</button>
            <button onClick={() => setAsking(false)} className={btn}>{t('mcp.cancel')}</button></span>
        ) : <button onClick={() => setAsking(true)} className={btn}>{t('ait.clear')}</button>)}
      </div>
      <AiVideos videos={videos} onOpen={(name) => OpenAIVideo(name).catch(fail)} />
      <div className="min-h-0 flex-1"><AiTimeline key={day} events={events} loadImage={loadImage} /></div>
    </div>
  );
}
