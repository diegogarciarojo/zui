import { useTranslation } from 'react-i18next';
import { useQuery } from '@tanstack/react-query';
import { Button, Modal, Spin } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';

import EmbedView from '@/components/zenith/EmbedView';
import { displayName, runCommand, type Proxy } from '@/api/fleet';

// Runs ZenithProxy's own `status` command and shows its embed, as Discord would.
export default function StatusModal({
  proxy,
  onClose,
}: {
  proxy: Proxy | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const { data, isFetching, refetch } = useQuery({
    enabled: proxy != null,
    queryKey: ['proxyStatusCommand', proxy?.id ?? 0],
    queryFn: () => runCommand(proxy!.id, 'status'),
    gcTime: 0,
    staleTime: 0,
  });

  return (
    <Modal
      open={!!proxy}
      onCancel={onClose}
      width={760}
      title={proxy ? `${displayName(proxy)} · .status` : ''}
      footer={[
        <Button key="reload" icon={<ReloadOutlined aria-hidden />} onClick={() => void refetch()}>
          {t('pages.proxies.refresh')}
        </Button>,
        <Button key="close" type="primary" onClick={onClose}>
          {t('close')}
        </Button>,
      ]}
    >
      <Spin aria-live="off" spinning={isFetching}>
        {data ? <EmbedView result={data} /> : <div style={{ minHeight: 120 }} />}
      </Spin>
    </Modal>
  );
}
