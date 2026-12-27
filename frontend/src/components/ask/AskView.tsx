// Chọn thẻ theo câu hỏi đang chờ: thẻ duyệt việc AI sắp làm, hay thẻ hỏi thường / nhờ nhập mật khẩu.
import type { AskReply, UserAsk } from '../../userAsk';
import { ApproveCard } from './ApproveCard';
import { AskCard } from './AskCard';

export function AskView({ ask, onAnswer }: { ask: UserAsk; onAnswer: (r: AskReply, text?: string) => Promise<boolean> }) {
  if (ask.kind === 'approve') return <ApproveCard key={ask.id} ask={ask} onAnswer={onAnswer} />;
  return <AskCard key={ask.id} message={ask.message} items={ask.items} input={ask.input} kind={ask.kind} app={ask.app}
    onAnswer={(yes, text) => void onAnswer(yes ? 'approve' : 'deny', text)} />;
}
