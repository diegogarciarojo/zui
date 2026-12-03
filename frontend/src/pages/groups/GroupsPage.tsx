import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button,
  Card,
  Col,
  Divider,
  Empty,
  Form,
  Input,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
} from 'antd';
import { DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons';

import PageShell from '@/layouts/PageShell';
import { selectTagRender } from '@/components/form';
import BwConfigEditor from '@/components/zenith/BwConfigEditor';
import {
  DEFAULT_BW_CONFIG,
  displayName,
  parseBwConfig,
  postJson,
  useFleetInvalidate,
  useGroups,
  useProxies,
  type BwConfig,
  type ProxyGroup,
} from '@/api/fleet';
import '@/styles/fleet-pages.css';

interface Draft {
  id: number;
  name: string;
  remark: string;
  bwEnabled: boolean;
  config: BwConfig;
  members: number[];
}

const EMPTY: Draft = {
  id: 0,
  name: '',
  remark: '',
  bwEnabled: true,
  config: DEFAULT_BW_CONFIG,
  members: [],
};

export default function GroupsPage() {
  const { t } = useTranslation();
  const { data: groups = [], isLoading } = useGroups();
  const { data: proxies = [] } = useProxies();
  const invalidate = useFleetInvalidate();
  const [draft, setDraft] = useState<Draft | null>(null);
  const [saving, setSaving] = useState(false);

  const membersOf = (id: number) => proxies.filter((p) => p.groupId === id);

  const open = (g?: ProxyGroup) =>
    setDraft(
      g
        ? {
            id: g.id,
            name: g.name,
            remark: g.remark,
            bwEnabled: g.bwEnabled,
            config: parseBwConfig(g.bwConfig),
            members: membersOf(g.id).map((p) => p.id),
          }
        : { ...EMPTY, config: { ...DEFAULT_BW_CONFIG } },
    );

  const save = async () => {
    if (!draft || !draft.name.trim()) return;
    setSaving(true);
    const msg = await postJson<ProxyGroup>('/panel/api/groups/save', {
      id: draft.id,
      name: draft.name.trim(),
      remark: draft.remark,
      bwEnabled: draft.bwEnabled,
      bwConfig: JSON.stringify(draft.config),
    });
    if (msg.success && msg.obj) {
      const gid = msg.obj.id;
      const before = membersOf(draft.id).map((p) => p.id);
      const removed = before.filter((id) => !draft.members.includes(id));
      const added = draft.members.filter((id) => !before.includes(id) || draft.id === 0);
      if (added.length) {
        await postJson(
          '/panel/api/proxies/update',
          { ids: added, patch: { groupId: gid } },
          { silent: true },
        );
      }
      if (removed.length) {
        await postJson(
          '/panel/api/proxies/update',
          { ids: removed, patch: { groupId: 0 } },
          { silent: true },
        );
      }
      setDraft(null);
    }
    setSaving(false);
    invalidate();
  };

  const remove = async (g: ProxyGroup) => {
    await postJson(`/panel/api/groups/del/${g.id}`, {});
    invalidate();
  };

  return (
    <PageShell pageClass="groups-page" loading={isLoading}>
      {() => (
        <div className="fleet-stack">
          <Card
            title={t('menu.groups')}
            extra={
              <Button type="primary" icon={<PlusOutlined aria-hidden />} onClick={() => open()}>
                {t('pages.groups.add')}
              </Button>
            }
          >
            <Typography.Paragraph type="secondary">{t('pages.groups.desc')}</Typography.Paragraph>
            {groups.length === 0 ? (
              <Empty description={t('pages.groups.empty')} />
            ) : (
              <Row gutter={[16, 16]}>
                {groups.map((g) => {
                  const cfg = parseBwConfig(g.bwConfig);
                  const members = membersOf(g.id);
                  return (
                    <Col xs={24} md={12} xl={8} key={g.id}>
                      <Card
                        size="small"
                        hoverable
                        title={g.name}
                        extra={
                          g.bwEnabled ? (
                            <Tag color="green">betterWaking</Tag>
                          ) : (
                            <Tag>{t('pages.groups.bwOff')}</Tag>
                          )
                        }
                        actions={[
                          <Button
                            key="edit"
                            type="text"
                            icon={<EditOutlined aria-hidden />}
                            onClick={() => open(g)}
                          >
                            {t('edit')}
                          </Button>,
                          <Popconfirm
                            key="del"
                            title={t('pages.groups.deleteConfirm', { name: g.name })}
                            okText={t('delete')}
                            okType="danger"
                            cancelText={t('cancel')}
                            onConfirm={() => void remove(g)}
                          >
                            <Button type="text" danger icon={<DeleteOutlined aria-hidden />}>
                              {t('delete')}
                            </Button>
                          </Popconfirm>,
                        ]}
                      >
                        {g.remark && (
                          <Typography.Paragraph type="secondary">{g.remark}</Typography.Paragraph>
                        )}
                        <Space direction="vertical" size={4} style={{ width: '100%' }}>
                          <span>
                            {t('pages.betterwaking.cfg.mode')}:{' '}
                            <b>{t(`pages.betterwaking.mode.${cfg.mode}`)}</b>
                            {cfg.mode === 'staggered' && ` · ${cfg.spacingMin} min`}
                            {cfg.mode !== 'spread' &&
                              (cfg.anchors?.length ?? 0) > 0 &&
                              ` · ${cfg.anchors?.join(', ')}`}
                          </span>
                          <span className="fleet-sub">
                            {t('pages.groups.members', { count: members.length })}
                          </span>
                          <Space size={[4, 4]} wrap>
                            {members.slice(0, 12).map((p) => (
                              <Tag key={p.id}>{displayName(p)}</Tag>
                            ))}
                            {members.length > 12 && <Tag>+{members.length - 12}</Tag>}
                          </Space>
                        </Space>
                      </Card>
                    </Col>
                  );
                })}
              </Row>
            )}
          </Card>

          <Modal
            open={!!draft}
            width={760}
            title={draft?.id ? t('pages.groups.edit') : t('pages.groups.add')}
            okText={t('save')}
            cancelText={t('cancel')}
            confirmLoading={saving}
            okButtonProps={{ disabled: !draft?.name.trim() }}
            onOk={() => void save()}
            onCancel={() => setDraft(null)}
            destroyOnHidden
          >
            {draft && (
              <>
                <Form layout="vertical">
                  <Row gutter={16}>
                    <Col xs={24} sm={12}>
                      <Form.Item label={t('pages.groups.name')} required htmlFor="group-name">
                        <Input
                          id="group-name"
                          value={draft.name}
                          maxLength={48}
                          onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                        />
                      </Form.Item>
                    </Col>
                    <Col xs={24} sm={12}>
                      <Form.Item label={t('pages.proxies.remark')} htmlFor="group-remark">
                        <Input
                          id="group-remark"
                          value={draft.remark}
                          maxLength={128}
                          onChange={(e) => setDraft({ ...draft, remark: e.target.value })}
                        />
                      </Form.Item>
                    </Col>
                  </Row>
                  <Form.Item
                    label={t('pages.groups.membersLabel')}
                    extra={t('pages.groups.membersDesc')}
                    htmlFor="group-members"
                  >
                    <Select<number[]>
                      id="group-members"
                      tagRender={selectTagRender}
                      mode="multiple"
                      allowClear
                      optionFilterProp="label"
                      value={draft.members}
                      onChange={(members) => setDraft({ ...draft, members })}
                      options={proxies.map((p) => ({
                        value: p.id,
                        label:
                          p.groupId && p.groupId !== draft.id
                            ? `${displayName(p)} (${p.groupName})`
                            : displayName(p),
                      }))}
                    />
                  </Form.Item>
                  <Form.Item
                    label={t('pages.groups.bwEnabled')}
                    extra={t('pages.groups.bwEnabledDesc')}
                    htmlFor="group-bw"
                  >
                    <Switch
                      id="group-bw"
                      checked={draft.bwEnabled}
                      onChange={(bwEnabled) => setDraft({ ...draft, bwEnabled })}
                    />
                  </Form.Item>
                </Form>
                <Divider style={{ margin: '8px 0 16px' }}>betterWaking</Divider>
                <BwConfigEditor
                  value={draft.config}
                  onChange={(config) => setDraft({ ...draft, config })}
                />
              </>
            )}
          </Modal>
        </div>
      )}
    </PageShell>
  );
}
