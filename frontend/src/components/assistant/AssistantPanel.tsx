// Khung trợ lý trên màn soạn (Ctrl / Cmd + J) – nối AssistantView với Go.
import { useEffect, useState } from 'react';
import { AssistantSuggest } from '../../../wailsjs/go/app/App';
import { agreeAssistant, askAssistant, openAssistant, rememberNote, runSuggested, saveAssistant, stopAssistant, useAssistant } from '../../assistantStore';
import { AGENT_API, brainName, VENDOR } from '../../flow/assistant';
import { openSettings } from '../../settingsNav';
import { cancelVoice, holdVoice, sendVoice, startVoice, stopVoice, useVoice } from '../../voiceStore';
import { inWails } from '../../windowMode';
import AssistantView, { Suggestion } from './AssistantView';

export default function AssistantPanel() {
  const { open } = useAssistant();
  return open ? <Panel /> : null;
}

function Panel() {
  const { chat, info, error, saved } = useAssistant();
  const { now, toggle } = useVoice();
  const [text, setText] = useState('');
  const [fresh, setFresh] = useState(false);
  const suggestions = useSuggestions(text);
  const agent = info?.use ?? '';
  const clear = (ok: boolean) => { if (ok) { setText(''); setFresh(false); } };
  return (
    <div className="pointer-events-none fixed inset-x-0 bottom-10 z-40 flex justify-center px-4">
      <div className="pointer-events-auto max-w-full">
        <AssistantView chat={fresh ? { ...chat, lines: [], steps: 0, canTalk: false } : chat} agent={brainName(agent, info?.api)} vendor={agent === AGENT_API ? info?.api.name ?? '' : VENDOR[agent] ?? agent} direct={agent === AGENT_API}
          agreed={!!agent && (!info?.agree || info.settings.agreed === info.agree)}
          auto={info?.level === 'auto' || !!info?.settings.auto} text={text} onText={setText} suggestions={suggestions} error={error} saved={saved}
          talk={{ now, toggle, onDone: stopVoice, onHold: holdVoice, onSend: sendVoice, onCancel: cancelVoice }} onMic={startVoice}
          onRun={(s) => void runSuggested(s.path).then(clear)} onSend={() => void askAssistant(text, fresh).then(clear)} onStop={stopAssistant} onNew={() => setFresh(true)}
          onSave={() => void saveAssistant()} onRemember={rememberNote} onAgree={() => void agreeAssistant(info?.agree ?? '')} onSettings={() => openSettings('assistant')} onClose={() => openAssistant(false)} />
      </div>
    </div>
  );
}

// useSuggestions – kịch bản có tên gần câu đang gõ; chờ ngừng gõ một nhịp vì Go phải đọc tên từng file.
function useSuggestions(text: string): Suggestion[] {
  const [list, setList] = useState<Suggestion[]>([]);
  useEffect(() => {
    if (!inWails || !text.trim()) { setList([]); return; }
    let live = true;
    const timer = setTimeout(() => AssistantSuggest(text).then((l) => live && setList(l ?? [])).catch(() => {}), 250);
    return () => { live = false; clearTimeout(timer); };
  }, [text]);
  return list;
}
