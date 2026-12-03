import { useMemo, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import {
  Badge,
  Button,
  Card,
  Dropdown,
  Input,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import type { TableColumnsType } from 'antd';
import {
  CodeOutlined,
  CopyOutlined,
  DisconnectOutlined,
  EditOutlined,
  HistoryOutlined,
  InfoCircleOutlined,
  MoreOutlined,
  ReloadOutlined,
  SearchOutlined,
} from '@ant-design/icons';

import PageShell from '@/layouts/PageShell';
import PhaseTag from '@/components/zenith/PhaseTag';
import {
  avatarUrl,
  displayName,
  useFleetInvalidate,
  useGroups,
  useProxies,
  useProxyUpdate,
  useSetBw,
  type PrioMode,
  type Proxy,
} from '@/api/fleet';
import { formatDateTime, formatDuration } from '@/lib/zenith/format';
import { ClipboardManager, HttpUtil } from '@/utils';
import TokenCard from './TokenCard';
import StatusModal from './StatusModal';
import EventsModal from './EventsModal';
import EditProxyModal from './EditProxyModal';
import '@/styles/fleet-pages.css';

function liveLabel(p: Proxy, t: TFunction): string {
  if (!p.linkUp) return t('pages.proxies.offline');
  const s = p.state;
  if (!s?.connected) return t('pages.proxies.disconnected');
  if (s.inQueue) return t('pages.proxies.inQueue', { pos: s.queuePosition ?? '?' });
  if (s.online) return t('pages.proxies.inGame', { time: formatDuration(s.onlineSeconds) });
  return t('pages.proxies.connected');
}

export default function ProxiesPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const [params, setParams] = useSearchParams();
  const { data: proxies = [], isLoading, refetch } = useProxies();
  const { data: groups = [] } = useGroups();
  const update = useProxyUpdate();
  const setBw = useSetBw();
  const invalidate = useFleetInvalidate();

  const [selected, setSelected] = useState<number[]>([]);
  const [groupFilter, setGroupFilter] = useState<number | 'all'>('all');
  const [statusOf, setStatusOf] = useState<Proxy | null>(null);
  const [eventsOf, setEventsOf] = useState<Proxy | null>(null);
  const [editing, setEditing] = useState<Proxy | null>(null);
  const search = params.get('search') ?? '';

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return proxies
      .filter((p) => groupFilter === 'all' || p.groupId === groupFilter)
      .filter(
        (p) =>
          !q ||
          [p.username, p.remark, p.groupName, p.remoteIp, p.uuid, p.instanceId].some((v) =>
            (v || '').toLowerCase().includes(q),
          ),
      )
      .sort((a, b) => a.sortIndex - b.sortIndex || displayName(a).localeCompare(displayName(b)));
  }, [proxies, search, groupFilter]);

  const groupOptions = [
    { value: 0, label: t('pages.groups.none') },
    ...groups.map((g) => ({ value: g.id, label: g.name })),
  ];

  return (
    <PageShell pageClass="proxies-page" loading={isLoading}>
      {({ messageApi, modal }) => {
        const copyIp = async (p: Proxy) => {
          if (await ClipboardManager.copyText(p.remoteIp)) messageApi.success(t('copied'));
        };
        const unlink = (p: Proxy) =>
          modal.confirm({
            title: t('pages.proxies.unlinkTitle', { name: displayName(p) }),
            content: t('pages.proxies.unlinkDesc'),
            okType: 'danger',
            okText: t('pages.proxies.unlink'),
            cancelText: t('cancel'),
            onOk: async () => {
              const msg = await HttpUtil.post(`/panel/api/proxies/unlink/${p.id}`);
              if (msg?.success) invalidate();
            },
          });
        const refresh = async (p: Proxy) => {
          await HttpUtil.post(`/panel/api/proxies/refresh/${p.id}`, undefined, { silent: true });
          setTimeout(invalidate, 1500);
        };
        const setPrio = (ids: number[], prioOverride: PrioMode) =>
          update.mutate({ ids, patch: { prioOverride } });
        const bulkBw = (enabled: boolean) => setBw.mutate({ ids: selected, enabled });

        const columns: TableColumnsType<Proxy> = [
          {
            title: t('pages.proxies.account'),
            key: 'name',
            render: (_, p) => (
              <div className="fleet-name">
                {p.hasAvatar ? (
                  <img className="fleet-avatar" src={avatarUrl(p)} alt="" loading="lazy" />
                ) : (
                  <span className="fleet-avatar" />
                )}
                <div className="fleet-name-text">
                  <Typography.Text strong ellipsis>
                    {displayName(p)}
                  </Typography.Text>
                  <span className="fleet-sub">
                    {p.remark && p.username ? p.username : p.instanceId}
                  </span>
                </div>
              </div>
            ),
          },
          {
            title: t('pages.proxies.group'),
            key: 'group',
            responsive: ['md'],
            render: (_, p) => (p.groupName ? <Tag>{p.groupName}</Tag> : '—'),
          },
          {
            title: t('status'),
            key: 'status',
            render: (_, p) => (
              <Space direction="vertical" size={2}>
                <Badge
                  status={
                    !p.linkUp
                      ? 'default'
                      : p.state?.online
                        ? 'success'
                        : p.state?.inQueue
                          ? 'warning'
                          : 'error'
                  }
                  text={liveLabel(p, t)}
                />
                {p.disconnectReason && !p.state?.online && (
                  <Tooltip title={`${p.disconnectClass}: ${p.disconnectReason}`}>
                    <span className="fleet-sub">
                      <InfoCircleOutlined aria-hidden /> {formatDateTime(p.lastDisconnect)}
                    </span>
                  </Tooltip>
                )}
              </Space>
            ),
          },
          {
            title: 'IP',
            key: 'ip',
            responsive: ['lg'],
            render: (_, p) =>
              p.remoteIp ? (
                <Space size={4}>
                  <span className="fleet-mono">{p.remoteIp}</span>
                  <Button
                    size="small"
                    type="text"
                    icon={<CopyOutlined aria-hidden />}
                    aria-label={t('pages.proxies.copyIp')}
                    onClick={() => void copyIp(p)}
                  />
                </Space>
              ) : (
                '—'
              ),
          },
          {
            title: 'Prio',
            key: 'prio',
            responsive: ['md'],
            render: (_, p) => (
              <Tooltip title={t('pages.proxies.prioSource', { source: p.prioSource })}>
                <Select<PrioMode>
                  aria-label={`Prio ${displayName(p)}`}
                  size="small"
                  value={p.prioOverride || 'auto'}
                  style={{ width: 130 }}
                  onChange={(v) => setPrio([p.id], v)}
                  options={[
                    {
                      value: 'auto',
                      label: `${t('pages.proxies.prioAuto')} (${p.prio ? 'prio' : t('pages.proxies.regular')})`,
                    },
                    { value: 'prio', label: 'Prio' },
                    { value: 'regular', label: t('pages.proxies.regular') },
                  ]}
                />
              </Tooltip>
            ),
          },
          {
            title: 'betterWaking',
            key: 'bw',
            render: (_, p) => (
              <Space size={6} wrap>
                <Switch
                  aria-label={`betterWaking ${displayName(p)}`}
                  size="small"
                  checked={p.bwEnabled}
                  onChange={(v) => setBw.mutate({ ids: [p.id], enabled: v })}
                />
                {p.bwEnabled && <PhaseTag phase={p.phase} reason={p.phaseReason} />}
              </Space>
            ),
          },
          {
            title: '',
            key: 'actions',
            width: 120,
            render: (_, p) => (
              <Space size={2}>
                <Tooltip title=".status">
                  <Button
                    size="small"
                    type="text"
                    icon={<InfoCircleOutlined aria-hidden />}
                    disabled={!p.linkUp}
                    onClick={() => setStatusOf(p)}
                  />
                </Tooltip>
                <Tooltip title={t('pages.proxies.history')}>
                  <Button
                    size="small"
                    type="text"
                    icon={<HistoryOutlined aria-hidden />}
                    onClick={() => setEventsOf(p)}
                  />
                </Tooltip>
                <Dropdown
                  trigger={['click']}
                  menu={{
                    items: [
                      { key: 'edit', icon: <EditOutlined aria-hidden />, label: t('edit') },
                      {
                        key: 'console',
                        icon: <CodeOutlined aria-hidden />,
                        label: t('menu.zenith'),
                        disabled: !p.linkUp,
                      },
                      {
                        key: 'refresh',
                        icon: <ReloadOutlined aria-hidden />,
                        label: t('pages.proxies.refresh'),
                        disabled: !p.linkUp,
                      },
                      { type: 'divider' },
                      {
                        key: 'unlink',
                        icon: <DisconnectOutlined aria-hidden />,
                        label: t('pages.proxies.unlink'),
                        danger: true,
                      },
                    ],
                    onClick: ({ key }) => {
                      if (key === 'edit') setEditing(p);
                      if (key === 'console') navigate(`/zenith?proxy=${p.id}`);
                      if (key === 'refresh') void refresh(p);
                      if (key === 'unlink') unlink(p);
                    },
                  }}
                >
                  <Button size="small" type="text" icon={<MoreOutlined aria-hidden />} />
                </Dropdown>
              </Space>
            ),
          },
        ];

        return (
          <div className="fleet-stack">
            <TokenCard highlight={location.hash === '#token'} />
            <Card
              title={t('menu.proxies')}
              extra={
                <span className="fleet-sub">
                  {t('pages.proxies.counts', {
                    linked: proxies.filter((p) => p.linkUp).length,
                    total: proxies.length,
                  })}
                </span>
              }
            >
              <div className="fleet-toolbar">
                <div className="fleet-toolbar-left">
                  <Input
                    aria-label={t('pages.proxies.searchPlaceholder')}
                    allowClear
                    prefix={<SearchOutlined aria-hidden />}
                    placeholder={t('pages.proxies.searchPlaceholder')}
                    value={search}
                    style={{ width: 240 }}
                    onChange={(e) => {
                      const v = e.target.value;
                      setParams(v ? { search: v } : {}, { replace: true });
                    }}
                  />
                  <Select<number | 'all'>
                    aria-label={t('pages.proxies.group')}
                    value={groupFilter}
                    style={{ width: 180 }}
                    onChange={setGroupFilter}
                    options={[
                      { value: 'all', label: t('pages.proxies.allGroups') },
                      ...groupOptions,
                    ]}
                  />
                </div>
                <div className="fleet-toolbar-right">
                  {selected.length > 0 && (
                    <>
                      <span className="fleet-sub">
                        {t('pages.proxies.selected', { count: selected.length })}
                      </span>
                      <Button size="small" onClick={() => bulkBw(true)}>
                        {t('pages.proxies.bwOn')}
                      </Button>
                      <Button size="small" onClick={() => bulkBw(false)}>
                        {t('pages.proxies.bwOff')}
                      </Button>
                      <Select<number>
                        aria-label={t('pages.proxies.moveToGroup')}
                        size="small"
                        placeholder={t('pages.proxies.moveToGroup')}
                        style={{ width: 170 }}
                        options={groupOptions}
                        value={null as unknown as number}
                        onChange={(groupId) => update.mutate({ ids: selected, patch: { groupId } })}
                      />
                      <Button
                        size="small"
                        icon={<CodeOutlined aria-hidden />}
                        onClick={() => navigate(`/zenith?proxy=${selected.join(',')}`)}
                      >
                        {t('pages.proxies.runCommand')}
                      </Button>
                    </>
                  )}
                  <Button icon={<ReloadOutlined aria-hidden />} onClick={() => void refetch()} />
                </div>
              </div>
              <Table<Proxy>
                rowKey="id"
                size="middle"
                columns={columns}
                dataSource={rows}
                pagination={{ pageSize: 50, hideOnSinglePage: true }}
                scroll={{ x: 'max-content' }}
                rowSelection={{
                  selectedRowKeys: selected,
                  onChange: (keys) => setSelected(keys as number[]),
                }}
                locale={{ emptyText: t('pages.proxies.empty') }}
              />
            </Card>
            <StatusModal proxy={statusOf} onClose={() => setStatusOf(null)} />
            <EventsModal proxy={eventsOf} onClose={() => setEventsOf(null)} />
            <EditProxyModal
              proxy={editing}
              groups={groups}
              onClose={() => setEditing(null)}
              onSave={(patch) => {
                if (editing) update.mutate({ ids: [editing.id], patch: { ...patch } });
                setEditing(null);
              }}
            />
          </div>
        );
      }}
    </PageShell>
  );
}
