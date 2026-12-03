import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Empty,
  Row,
  Select,
  Space,
  Statistic,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import { PlayCircleOutlined, SaveOutlined } from '@ant-design/icons';

import PageShell from '@/layouts/PageShell';
import { useNowSeconds } from '@/hooks/useNowSeconds';
import BwConfigEditor from '@/components/zenith/BwConfigEditor';
import PhaseTag from '@/components/zenith/PhaseTag';
import { keys } from '@/api/queryKeys';
import {
  displayName,
  postJson,
  useBwStatus,
  useProxies,
  useSetBw,
  type BwConfig,
  type BwStatus,
  type Decision,
  type PlanView,
  type Proxy,
  type Slot,
} from '@/api/fleet';
import { formatClock, formatDateTime, formatDuration, secondsUntil } from '@/lib/zenith/format';
import '@/styles/fleet-pages.css';

function timeZones(): string[] {
  const intl = Intl as unknown as { supportedValuesOf?: (k: string) => string[] };
  return intl.supportedValuesOf?.('timeZone') ?? ['America/Mexico_City', 'UTC'];
}

function PlanCard({ plan, byId }: { plan: PlanView; byId: Map<number, Proxy> }) {
  const { t } = useTranslation();
  const name = (id: number) => {
    const p = byId.get(id);
    return p ? displayName(p) : `#${id}`;
  };
  const slots = plan.plan?.slots ?? [];
  const decisions = plan.plan?.decisions ?? [];
  const title = plan.groupId === 0 ? t('pages.betterwaking.generalPlan') : plan.name;

  return (
    <Card
      size="small"
      title={title}
      extra={
        <Space>
          <Tag>{t(`pages.betterwaking.mode.${plan.config.mode}`)}</Tag>
          {plan.enabled ? (
            <Tag color="green">{t('pages.betterwaking.on')}</Tag>
          ) : (
            <Tag>{t('pages.betterwaking.off')}</Tag>
          )}
        </Space>
      }
    >
      {plan.note && <Alert type="info" showIcon title={plan.note} style={{ marginBottom: 12 }} />}
      {slots.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={t('pages.betterwaking.noMembers')}
        />
      ) : (
        <Table<Slot>
          rowKey="accountId"
          size="small"
          pagination={false}
          dataSource={slots}
          scroll={{ x: 'max-content' }}
          columns={[
            { title: t('pages.proxies.account'), key: 'acc', render: (_, s) => name(s.accountId) },
            {
              title: t('pages.betterwaking.phaseTitle'),
              key: 'phase',
              render: (_, s) => <PhaseTag phase={s.phase} />,
            },
            {
              title: t('pages.betterwaking.nextStart'),
              key: 'next',
              render: (_, s) => {
                const unix = s.nextStart ? Date.parse(s.nextStart) / 1000 : 0;
                return unix > 0 ? (
                  <Tooltip title={formatDateTime(unix)}>
                    {formatClock(unix)}{' '}
                    <span className="fleet-sub">({formatDuration(secondsUntil(unix))})</span>
                  </Tooltip>
                ) : (
                  '—'
                );
              },
            },
            {
              title: t('pages.betterwaking.offset'),
              key: 'off',
              render: (_, s) =>
                s.offsetSeconds
                  ? `${s.offsetSeconds > 0 ? '+' : '−'}${formatDuration(Math.abs(s.offsetSeconds))}`
                  : '0',
            },
            { title: t('status'), dataIndex: 'status' },
          ]}
        />
      )}
      {decisions.length > 0 && (
        <>
          <Typography.Title level={5} style={{ marginTop: 16 }}>
            {t('pages.betterwaking.decisions')}
          </Typography.Title>
          <Table<Decision>
            rowKey={(d) => `${d.accountId}-${d.action}`}
            size="small"
            pagination={false}
            dataSource={decisions}
            columns={[
              {
                title: t('pages.proxies.account'),
                key: 'acc',
                render: (_, d) => name(d.accountId),
              },
              {
                title: t('pages.betterwaking.action'),
                key: 'action',
                render: (_, d) => <Tag color={d.disruptive ? 'orange' : 'blue'}>{d.action}</Tag>,
              },
              { title: t('pages.betterwaking.reason'), dataIndex: 'reason' },
            ]}
          />
        </>
      )}
    </Card>
  );
}

export default function BetterWakingPage() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const { data: status, isLoading } = useBwStatus();
  const { data: proxies = [] } = useProxies();
  const setBw = useSetBw();
  const [draft, setDraft] = useState<{
    enabled: boolean;
    config: BwConfig;
    timeZone: string;
  } | null>(null);
  const [running, setRunning] = useState(false);
  const zones = useMemo(() => timeZones(), []);
  const byId = useMemo(() => new Map(proxies.map((p) => [p.id, p])), [proxies]);

  const current =
    draft ??
    (status ? { enabled: status.enabled, config: status.config, timeZone: status.timeZone } : null);
  const now = useNowSeconds();
  const model = status?.model;

  const save = async () => {
    if (!current) return;
    const msg = await postJson('/panel/api/bw/config', current);
    if (msg.success) {
      setDraft(null);
      void qc.invalidateQueries({ queryKey: keys.bw.root() });
    }
  };

  const tick = async () => {
    setRunning(true);
    const msg = await postJson<BwStatus>('/panel/api/bw/tick', {}, { silentSuccess: true });
    setRunning(false);
    if (msg.success && msg.obj) qc.setQueryData(keys.bw.status(), msg.obj);
  };

  const managedColumns = [
    {
      title: t('pages.proxies.account'),
      key: 'name',
      render: (_: unknown, p: Proxy) => (
        <span>
          {displayName(p)}{' '}
          {p.groupName && <Tag style={{ marginInlineStart: 6 }}>{p.groupName}</Tag>}
        </span>
      ),
    },
    {
      title: 'betterWaking',
      key: 'bw',
      render: (_: unknown, p: Proxy) => (
        <Switch
          size="small"
          aria-label={`betterWaking ${displayName(p)}`}
          checked={p.bwEnabled}
          onChange={(enabled) => setBw.mutate({ ids: [p.id], enabled })}
        />
      ),
    },
    {
      title: t('pages.betterwaking.phaseTitle'),
      key: 'phase',
      render: (_: unknown, p: Proxy) => <PhaseTag phase={p.phase} reason={p.phaseReason} />,
    },
    {
      title: 'Prio',
      key: 'prio',
      render: (_: unknown, p: Proxy) =>
        p.prio ? (
          <Tooltip title={t('pages.proxies.prioSource', { source: p.prioSource })}>
            <Tag color="purple">prio</Tag>
          </Tooltip>
        ) : (
          '—'
        ),
    },
  ];

  return (
    <PageShell pageClass="betterwaking-page" loading={isLoading}>
      {() => (
        <div className="fleet-stack">
          <Card
            title="betterWaking"
            extra={
              <Button
                icon={<PlayCircleOutlined aria-hidden />}
                loading={running}
                disabled={!status?.enabled}
                onClick={() => void tick()}
              >
                {t('pages.index.runPlanner')}
              </Button>
            }
          >
            <Typography.Paragraph type="secondary">
              {t('pages.betterwaking.desc')}
            </Typography.Paragraph>
            <Space wrap size={[8, 8]} style={{ marginBottom: 12 }}>
              {status && status.stormUntil > now && (
                <Tag color="red">
                  {t('pages.betterwaking.storm', { until: formatClock(status.stormUntil) })}
                </Tag>
              )}
              {status && status.pauseUntil > now && (
                <Tag color="orange">
                  {t('pages.betterwaking.paused', { until: formatClock(status.pauseUntil) })}
                </Tag>
              )}
              {status?.lastTick ? (
                <Tag>
                  {t('pages.betterwaking.lastTick', { at: formatDateTime(status.lastTick) })}
                </Tag>
              ) : null}
            </Space>
            {status?.lastError && (
              <Alert
                type="warning"
                showIcon
                title={status.lastError}
                style={{ marginBottom: 12 }}
              />
            )}
            {current && (
              <>
                <Space wrap size={24} style={{ marginBottom: 16 }}>
                  <Space>
                    <Switch
                      aria-label={t('pages.betterwaking.enabled')}
                      checked={current.enabled}
                      onChange={(enabled) => setDraft({ ...current, enabled })}
                    />
                    <span>{t('pages.betterwaking.enabled')}</span>
                  </Space>
                  <Space>
                    <span>{t('pages.settings.zenithTimeZone')}</span>
                    <Select<string>
                      aria-label={t('pages.settings.zenithTimeZone')}
                      showSearch
                      style={{ width: 240 }}
                      value={current.timeZone}
                      onChange={(timeZone) => setDraft({ ...current, timeZone })}
                      options={zones.map((z) => ({ value: z, label: z }))}
                    />
                  </Space>
                </Space>
                <Typography.Title level={5}>{t('pages.betterwaking.generalPlan')}</Typography.Title>
                <Typography.Paragraph type="secondary">
                  {t('pages.betterwaking.generalDesc')}
                </Typography.Paragraph>
                <BwConfigEditor
                  value={current.config}
                  onChange={(config) => setDraft({ ...current, config })}
                />
                <Button
                  type="primary"
                  icon={<SaveOutlined aria-hidden />}
                  disabled={!draft}
                  onClick={() => void save()}
                >
                  {t('save')}
                </Button>
              </>
            )}
          </Card>

          {model && (
            <Card title={t('pages.betterwaking.model')}>
              <Row gutter={[16, 16]}>
                <Col xs={12} md={6}>
                  <Statistic
                    title={t('pages.index.queue2b2t')}
                    value={model.regular}
                    suffix={`/ ${model.prio} prio`}
                  />
                </Col>
                <Col xs={12} md={6}>
                  <Statistic
                    title={t('pages.index.newWait')}
                    value={formatDuration(model.newWaitSeconds)}
                  />
                </Col>
                <Col xs={12} md={6}>
                  <Statistic
                    title={t('pages.betterwaking.cycle')}
                    value={formatDuration(model.cycleSeconds)}
                  />
                </Col>
                <Col xs={12} md={6}>
                  <Statistic
                    title={t('pages.betterwaking.sessionLimit')}
                    value={formatDuration(model.sessionLimitSeconds)}
                  />
                </Col>
              </Row>
              <Descriptions
                size="small"
                style={{ marginTop: 16 }}
                column={{ xs: 1, sm: 2, md: 4 }}
                items={[
                  {
                    key: 'vel',
                    label: t('pages.betterwaking.velocity'),
                    children: `${(model.velocity * 60).toFixed(2)} pos/min`,
                  },
                  {
                    key: 'eq',
                    label: t('pages.betterwaking.equation'),
                    children: `${model.factor.toFixed(3)} · x^${model.pow.toFixed(3)}`,
                  },
                  { key: 'src', label: t('pages.betterwaking.source'), children: model.source },
                  {
                    key: 'at',
                    label: t('pages.betterwaking.queueAt'),
                    children: formatDateTime(model.queueAt),
                  },
                ]}
              />
            </Card>
          )}

          <Card title={t('pages.betterwaking.managed')}>
            <Typography.Paragraph type="secondary">
              {t('pages.betterwaking.managedDesc')}
            </Typography.Paragraph>
            <Table<Proxy>
              rowKey="id"
              size="small"
              columns={managedColumns}
              dataSource={proxies}
              pagination={{ pageSize: 25, hideOnSinglePage: true }}
              scroll={{ x: 'max-content' }}
            />
          </Card>

          <Row gutter={[16, 16]}>
            {(status?.plans ?? [])
              .slice()
              .sort((a, b) => a.groupId - b.groupId)
              .map((plan) => (
                <Col xs={24} xl={12} key={plan.groupId}>
                  <PlanCard plan={plan} byId={byId} />
                </Col>
              ))}
          </Row>
        </div>
      )}
    </PageShell>
  );
}
