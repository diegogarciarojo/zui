import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Form, Input, InputNumber, Modal, Select } from 'antd';

import { displayName, type Proxy, type ProxyGroup } from '@/api/fleet';

interface Patch {
  remark: string;
  groupId: number;
  sortIndex: number;
}

interface Props {
  proxy: Proxy | null;
  groups: ProxyGroup[];
  onClose: () => void;
  onSave: (patch: Patch) => void;
}

function EditForm({ proxy, groups, onClose, onSave }: Props & { proxy: Proxy }) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Patch>({
    remark: proxy.remark,
    groupId: proxy.groupId,
    sortIndex: proxy.sortIndex,
  });

  return (
    <Modal
      open
      onCancel={onClose}
      onOk={() => onSave(draft)}
      okText={t('save')}
      cancelText={t('cancel')}
      title={displayName(proxy)}
    >
      <Form layout="vertical">
        <Form.Item label={t('pages.proxies.remark')} htmlFor="proxy-remark">
          <Input
            id="proxy-remark"
            value={draft.remark}
            maxLength={64}
            placeholder={proxy.username}
            onChange={(e) => setDraft({ ...draft, remark: e.target.value })}
          />
        </Form.Item>
        <Form.Item label={t('pages.proxies.group')} htmlFor="proxy-group">
          <Select<number>
            id="proxy-group"
            value={draft.groupId}
            onChange={(groupId) => setDraft({ ...draft, groupId })}
            options={[
              { value: 0, label: t('pages.groups.none') },
              ...groups.map((g) => ({ value: g.id, label: g.name })),
            ]}
          />
        </Form.Item>
        <Form.Item label={t('pages.proxies.sortIndex')} htmlFor="proxy-sort">
          <InputNumber<number>
            id="proxy-sort"
            value={draft.sortIndex}
            onChange={(v) => setDraft({ ...draft, sortIndex: v ?? 0 })}
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}

// Keyed by proxy so the draft starts from that proxy's values each time it opens.
export default function EditProxyModal(props: Props) {
  if (!props.proxy) return null;
  return <EditForm key={props.proxy.id} {...props} proxy={props.proxy} />;
}
