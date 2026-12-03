import { useTranslation } from 'react-i18next';
import { Tag, Tooltip } from 'antd';

import type { Phase } from '@/api/fleet';

export const PHASE_COLORS: Record<Phase, string> = {
  playing: 'green',
  queued: 'gold',
  held: 'blue',
  reconnecting: 'cyan',
  idle: 'default',
  unknown: 'default',
  excluded: 'purple',
};

export default function PhaseTag({ phase, reason }: { phase: Phase; reason?: string }) {
  const { t } = useTranslation();
  const tag = (
    <Tag color={PHASE_COLORS[phase] ?? 'default'}>{t(`pages.betterwaking.phase.${phase}`)}</Tag>
  );
  return reason ? <Tooltip title={reason}>{tag}</Tooltip> : tag;
}
