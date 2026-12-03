import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, theme } from 'antd';
import { TeamOutlined, ThunderboltOutlined } from '@ant-design/icons';

import { Sparkline } from '@/components/viz';
import type { Status } from '@/models/status';
import { useBwStatus, useProxies, useQueueSnapshot } from '@/api/fleet';
import { formatDuration } from '@/lib/zenith/format';
import { peak } from './useOverviewHistory';

interface FleetCardProps {
  status: Status;
  linked: number[];
  online: number[];
  labels: string[];
  isMobile: boolean;
}

export default function FleetCard({ status, linked, online, labels, isMobile }: FleetCardProps) {
  const { t } = useTranslation();
  const { token } = theme.useToken();
  const accent = token.colorPrimary;
  const second = token.colorTextTertiary;
  const queue = useQueueSnapshot().data;
  const bw = useBwStatus().data;
  const proxies = useProxies().data;

  const counts = useMemo(() => {
    let inQueue = 0;
    let prio = 0;
    let managed = 0;
    for (const p of proxies ?? []) {
      if (p.state?.inQueue) inQueue++;
      if (p.prio) prio++;
      if (p.bwEnabled) managed++;
    }
    return { total: proxies?.length ?? 0, inQueue, prio, managed };
  }, [proxies]);

  const queueText = queue?.queue ? `${queue.queue.regular} · prio ${queue.queue.prio}` : '—';

  return (
    <Card hoverable className="ov-wide-card" styles={{ body: { padding: 0 } }}>
      <div className="ov-wide-head">
        <div>
          <div className="ov-kicker ov-kicker-icon">
            <TeamOutlined aria-hidden />
            {t('pages.index.fleet')}
          </div>
          <div className="ov-sub">
            {`${t('pages.index.fleetSub')} · ${t('pages.index.peak')} ${peak(online).toFixed(0)}`}
          </div>
        </div>
        <div className="ov-wide-legend">
          <div className="ov-legend-label">
            <span className="ov-swatch" style={{ background: accent }} />
            {t('pages.index.inGame')}
            <span className="ov-legend-num">{status.proxies.online}</span>
          </div>
          <div className="ov-legend-label">
            <span className="ov-swatch" style={{ background: second }} />
            {t('pages.index.linked')}
            <span className="ov-legend-num">{status.proxies.linked}</span>
          </div>
        </div>
      </div>

      <div className="ov-wide-chart">
        <Sparkline
          data={online}
          data2={linked}
          labels={labels}
          height={isMobile ? 140 : 186}
          strokeWidth={1.75}
          fillOpacity={0.24}
          showTooltip
          showLegend={false}
          valueMax={null}
          stroke={accent}
          stroke2={second}
          name1={t('pages.index.inGame')}
          name2={t('pages.index.linked')}
          yFormatter={(v: number) => v.toFixed(0)}
        />
      </div>

      <div className="ov-wide-foot">
        <div>
          <div className="ov-kicker">{t('pages.index.queue2b2t')}</div>
          <div className="ov-foot-value">{queueText}</div>
        </div>
        <span className="ov-foot-sep" />
        <div>
          <div className="ov-kicker">{t('pages.index.newWait')}</div>
          <div className="ov-foot-value">
            {bw?.model.newWaitSeconds ? formatDuration(bw.model.newWaitSeconds) : '—'}
          </div>
        </div>
        <span className="ov-foot-sep" />
        <div>
          <div className="ov-kicker">{t('pages.index.proxiesQueued')}</div>
          <div className="ov-foot-value">{`${counts.inQueue} / ${counts.total}`}</div>
        </div>
        <span className="ov-foot-sep" />
        <div>
          <div className="ov-kicker ov-kicker-icon">
            <ThunderboltOutlined aria-hidden />
            betterWaking
          </div>
          <div className="ov-foot-value">
            {bw?.enabled
              ? t('pages.index.bwManaging', { count: counts.managed })
              : t('pages.index.bwOff')}
          </div>
        </div>
      </div>
    </Card>
  );
}
