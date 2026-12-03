import { useTranslation } from 'react-i18next';
import { Modal, Table, Tag } from 'antd';

import { displayName, useProxyEvents, type Proxy, type ProxyEvent } from '@/api/fleet';
import { formatDateTime } from '@/lib/zenith/format';

const CLASS_COLORS: Record<string, string> = {
  BW: 'blue',
  SESSION_END: 'gold',
  MANUAL: 'purple',
  SYSTEM: 'default',
  ACTIVE_HOURS: 'cyan',
  RESTART: 'orange',
  SHUTDOWN: 'orange',
  LOGIN_FAILED: 'magenta',
  UNEXPECTED: 'red',
};

export default function EventsModal({
  proxy,
  onClose,
}: {
  proxy: Proxy | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const { data = [], isLoading } = useProxyEvents(proxy?.id ?? null);

  return (
    <Modal
      open={!!proxy}
      onCancel={onClose}
      footer={null}
      width={820}
      title={proxy ? `${displayName(proxy)} · ${t('pages.proxies.history')}` : ''}
    >
      <Table<ProxyEvent>
        rowKey="id"
        size="small"
        loading={isLoading}
        dataSource={data}
        pagination={{ pageSize: 15, hideOnSinglePage: true }}
        columns={[
          {
            title: t('pages.proxies.when'),
            dataIndex: 'at',
            width: 150,
            render: (v: number) => formatDateTime(v),
          },
          { title: t('pages.proxies.source'), dataIndex: 'source', width: 100 },
          {
            title: t('pages.proxies.event'),
            key: 'kind',
            width: 170,
            render: (_, e) => (
              <>
                {e.kind}
                {e.class && (
                  <Tag style={{ marginInlineStart: 6 }} color={CLASS_COLORS[e.class] ?? 'default'}>
                    {e.class}
                  </Tag>
                )}
              </>
            ),
          },
          { title: t('pages.proxies.detail'), dataIndex: 'detail', ellipsis: true },
        ]}
      />
    </Modal>
  );
}
