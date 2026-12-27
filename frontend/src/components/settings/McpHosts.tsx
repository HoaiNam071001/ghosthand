// Cài đặt → AI → Kết nối (bước 76 C5): đọc trạng thái các app AI, nối / gỡ – phần nối Go của McpHostList.
import { useEffect, useState } from 'react';
import { ConnectMCPHost, DisconnectMCPHost, MCPHosts } from '../../../wailsjs/go/app/App';
import { mcphost } from '../../../wailsjs/go/models';
import { errorText } from '../../engineStore';
import McpHostList from './McpHostList';

export default function McpHosts() {
  const [list, setList] = useState<mcphost.Info[]>([]);
  const [busy, setBusy] = useState('');
  const [done, setDone] = useState('');
  const [msg, setMsg] = useState('');

  useEffect(() => { MCPHosts().then(setList).catch((e) => setMsg(errorText(e))); }, []);

  const apply = (id: string, call: Promise<mcphost.Info>) => {
    setBusy(id);
    setMsg('');
    call.then((h) => {
      setList((l) => l.map((x) => (x.id === h.id ? h : x)));
      setDone(h.state === 'manual' ? '' : h.id);
    }).catch((e) => setMsg(errorText(e))).finally(() => setBusy(''));
  };
  return (
    <>
      <McpHostList list={list} busy={busy} done={done}
        onConnect={(h, replace) => apply(h.id, ConnectMCPHost(h.id, replace))} onDisconnect={(h) => apply(h.id, DisconnectMCPHost(h.id))} />
      {msg && <span className="text-xs text-danger-text">{msg}</span>}
    </>
  );
}
