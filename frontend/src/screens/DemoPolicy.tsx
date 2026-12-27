// Màn #demo-policy (bước 70): Cài đặt → Giới hạn AI + các dạng thẻ duyệt, dữ liệu giả, không cần Go.
import { useState } from 'react';
import { ApproveCard } from '../components/ask/ApproveCard';
import type { Rules } from '../components/settings/aiPolicy';
import AiPolicyView from '../components/settings/AiPolicyView';
import { DEMO_APPS, DEMO_ASKS, DEMO_CLASSES, DEMO_PRIVATE, DEMO_RULES } from '../demo/policyDemo';

export default function DemoPolicy() {
  const [rules, setRules] = useState<Rules>(DEMO_RULES);
  return (
    <div className="grid min-h-screen grid-cols-1 items-start gap-6 bg-bg p-6 text-[13px] text-ink lg:grid-cols-2">
      <section className="flex flex-col gap-3 rounded-panel border border-line bg-surface p-4">
        <AiPolicyView rules={rules} classes={DEMO_CLASSES} privateApps={DEMO_PRIVATE} apps={DEMO_APPS} onLoadApps={() => {}} onChange={(p) => setRules({ ...rules, ...p })} />
      </section>
      <section className="flex flex-col gap-4">
        {/* thẻ cuối: phần mềm khác bấm hộ → không nhận */}
        {DEMO_ASKS.map((a, i) => <ApproveCard key={a.id} ask={a} onAnswer={() => Promise.resolve(i < DEMO_ASKS.length - 1)} />)}
      </section>
    </div>
  );
}
