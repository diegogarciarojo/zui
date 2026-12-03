import { Fragment } from 'react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Tag, Tooltip } from 'antd';
import {
  AreaChartOutlined,
  BarsOutlined,
  CloudDownloadOutlined,
  CloudServerOutlined,
  FieldTimeOutlined,
  PlayCircleOutlined,
} from '@ant-design/icons';

import { formatPanelVersion } from '@/lib/panel-version';
import { activateOnKey } from '@/utils/a11y';
import type { BwStatus } from '@/api/fleet';
import OverviewRangeSelect, { type OverviewRange } from './OverviewRangeSelect';

interface OverviewActionBarProps {
  bw: BwStatus | undefined;
  isMobile: boolean;
  panelVersion: string;
  latestVersion: string;
  updateAvailable: boolean;
  historyRange: OverviewRange;
  onHistoryRangeChange: (range: OverviewRange) => void;
  onRunPlanner: () => void | Promise<void>;
  onOpenBetterWaking: () => void;
  onOpenLogs: () => void;
  onOpenBackup: () => void;
  onOpenSystemHistory: () => void;
  onOpenPanelUpdate: () => void;
}

interface BarAction {
  key: string;
  icon: ReactNode;
  text: string;
  onClick: () => void;
  primary?: boolean;
  disabled?: boolean;
  hint?: string;
}

type BwState = 'running' | 'paused' | 'off';

const BW_STATE_COLORS: Record<BwState, string> = {
  running: 'green',
  paused: 'orange',
  off: 'gray',
};

function bwState(bw: BwStatus | undefined): BwState {
  if (!bw?.enabled) return 'off';
  const now = Date.now() / 1000;
  if (bw.stormUntil > now || bw.pauseUntil > now) return 'paused';
  return 'running';
}

export default function OverviewActionBar({
  bw,
  isMobile,
  panelVersion,
  latestVersion,
  updateAvailable,
  historyRange,
  onHistoryRangeChange,
  onRunPlanner,
  onOpenBetterWaking,
  onOpenLogs,
  onOpenBackup,
  onOpenSystemHistory,
  onOpenPanelUpdate,
}: OverviewActionBarProps) {
  const { t } = useTranslation();
  const state = bwState(bw);
  const size = isMobile ? ('small' as const) : ('middle' as const);

  const actionGroups: BarAction[][] = [
    [
      {
        key: 'tick',
        icon: <PlayCircleOutlined aria-hidden />,
        text: t('pages.index.runPlanner'),
        onClick: () => void onRunPlanner(),
        primary: true,
        disabled: state === 'off',
        hint: state === 'off' ? t('pages.index.runPlannerOffHint') : undefined,
      },
      {
        key: 'bw',
        icon: <FieldTimeOutlined aria-hidden />,
        text: t('menu.betterwaking'),
        onClick: onOpenBetterWaking,
      },
    ],
    [
      {
        key: 'logs',
        icon: <BarsOutlined aria-hidden />,
        text: t('pages.index.logs'),
        onClick: onOpenLogs,
      },
      {
        key: 'backup',
        icon: <CloudServerOutlined aria-hidden />,
        text: t('pages.index.backupTitle'),
        onClick: onOpenBackup,
      },
    ],
    [
      {
        key: 'history',
        icon: <AreaChartOutlined aria-hidden />,
        text: t('pages.index.systemHistoryTitle'),
        onClick: onOpenSystemHistory,
      },
    ],
  ];

  return (
    <div className="ov-bar">
      <Tooltip title={bw?.lastError ? <span className="ov-error-detail">{bw.lastError}</span> : undefined}>
        <span className="ov-state" data-state={state}>
          <span className="ov-state-dot" style={{ color: BW_STATE_COLORS[state] }} />
          <span>{`betterWaking · ${t(`pages.index.bwState.${state}`)}`}</span>
        </span>
      </Tooltip>

      {updateAvailable ? (
        <Tag
          className="ov-update-tag"
          color="warning"
          icon={<CloudDownloadOutlined aria-hidden />}
          role="button"
          tabIndex={0}
          onClick={onOpenPanelUpdate}
          onKeyDown={activateOnKey(onOpenPanelUpdate)}
        >
          {`${t('update')} ${formatPanelVersion(latestVersion)}`}
        </Tag>
      ) : (
        <Tooltip title={t('pages.index.updatePanel')}>
          <button type="button" className="ov-panel-version ov-mono" onClick={onOpenPanelUpdate}>
            {formatPanelVersion(panelVersion)}
          </button>
        </Tooltip>
      )}

      <div className="ov-bar-actions">
        {actionGroups.map((group, groupIndex) => (
          <Fragment key={group[0].key}>
            {groupIndex > 0 && <span className="ov-bar-sep" />}
            {group.map((action) => (
              <Tooltip key={action.key} title={action.hint}>
                <Button
                  type={action.primary ? undefined : 'text'}
                  color={action.primary ? 'primary' : undefined}
                  variant={action.primary ? 'outlined' : undefined}
                  size={size}
                  disabled={action.disabled}
                  icon={action.icon}
                  aria-label={action.text}
                  onClick={action.onClick}
                >
                  {isMobile ? undefined : action.text}
                </Button>
              </Tooltip>
            ))}
          </Fragment>
        ))}
        <div className="ov-bar-range">
          <OverviewRangeSelect value={historyRange} onChange={onHistoryRangeChange} />
        </div>
      </div>
    </div>
  );
}
