// Node Chỉ chỗ (bước 73): lời hiện cạnh chỗ khoanh, khoanh ở đâu (tự tìm / chỗ node khác thấy / điểm cố định), xong khi nào.
import { useT } from '../../i18n';
import NumInput from '../NumInput';
import Segmented from '../Segmented';
import VarTextInput from '../inputs/VarTextInput';
import AnchorField from '../steps/AnchorField';
import { setAnchor, updateStep, useScript } from '../../store';
import { centerPoint } from '../../store/geometry';
import { addInput } from '../../scriptInputs';
import { GUIDE_UNTILS, type GuideUntil } from '../../flow/guide';
import { Step } from '../../types';
import { FoundNodeSelect, ImageSearchFields } from './ImageFields';
import PointSource from './PointSource';
import { Field, PickButton, SetPoint, useNodeVars, varHint } from './shared';

export default function GuideFields({ step: s, setPoint }: { step: Step; setPoint: SetPoint }) {
  const t = useT();
  const script = useScript();
  const nodeVars = useNodeVars(s.id);
  const varProps = { inputs: script.inputs ?? [], nodeVars, onCreateInput: (key: string) => addInput({ key, label: key, type: 'text' as const }) };
  const from = s.imageSource ?? 'search';
  const until = (s.guideUntil ?? 'click') as GuideUntil;
  const setFrom = (imageSource: 'search' | 'node' | 'point') =>
    updateStep(s.id, { imageSource, points: imageSource === 'point' ? [centerPoint(script.region)] : [] });
  return (
    <>
      <Field label={t('gd.say')} wide group side={varHint} help={t('gd.sayHelp')}>
        <VarTextInput {...varProps} rows={2} value={s.message ?? ''} onChange={(v) => updateStep(s.id, { message: v })} placeholder={t('gd.sayPh')} />
      </Field>
      <Field label={t('gd.where')} wide group>
        <Segmented value={from} onChange={setFrom} full label={t('gd.where')}
          options={[{ id: 'search', label: t('if.auto') }, { id: 'node', label: t('gd.byNode') }, { id: 'point', label: t('gd.point') }]} />
        {from === 'node' && <FoundNodeSelect step={s} />}
      </Field>
      {from === 'search' && <ImageSearchFields step={s} />}
      {from === 'point' && s.points[0] && (
        <PointSource step={s} index={0} setPoint={setPoint} label={t('gd.pointLabel')}>
          {(menu) => <AnchorField value={s.points[0]} onChange={(p) => setPoint(0, p)} onAnchor={(ax, ay) => setAnchor(s.id, 0, ax, ay)}
            pick={<PickButton step={s} />} menu={menu} />}
        </PointSource>
      )}
      <Field label={t('gd.until')} wide group help={t('gd.untilHelp')}>
        <Segmented value={until} onChange={(guideUntil: GuideUntil) => updateStep(s.id, { guideUntil })} full options={GUIDE_UNTILS} label={t('gd.until')} />
      </Field>
      {until === 'text' && (
        <Field label={t('gd.text')} wide group side={varHint}>
          <VarTextInput {...varProps} value={s.guideText ?? ''} onChange={(v) => updateStep(s.id, { guideText: v || undefined })} />
        </Field>
      )}
      <Field label={t('gd.wait')} help={t('gd.waitInfo')}>
        <NumInput value={s.guideWaitMs ?? 0} min={0} unit="ms" onChange={(guideWaitMs) => updateStep(s.id, { guideWaitMs })} />
      </Field>
    </>
  );
}
