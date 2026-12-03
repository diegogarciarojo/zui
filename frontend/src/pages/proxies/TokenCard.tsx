import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
import {
  Alert,
  Button,
  Card,
  Descriptions,
  InputNumber,
  Popconfirm,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from 'antd';
import { CopyOutlined, KeyOutlined, StopOutlined } from '@ant-design/icons';

import { keys } from '@/api/queryKeys';
import { postJson, useTokenInfo, type TokenInfo } from '@/api/fleet';
import { formatDateTime } from '@/lib/zenith/format';
import { ClipboardManager } from '@/utils';
import { useNowSeconds } from '@/hooks/useNowSeconds';

type Unit = 'hours' | 'days';

// The single zenlace token: unlimited uses until it expires or is revoked.
export default function TokenCard({ highlight }: { highlight: boolean }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [messageApi, holder] = message.useMessage();
  const { data: info } = useTokenInfo();
  const [amount, setAmount] = useState<number>(24);
  const [unit, setUnit] = useState<Unit>('hours');
  const [generated, setGenerated] = useState<string>('');
  const [busy, setBusy] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (highlight) ref.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }, [highlight]);

  const tok = info?.token;
  const now = useNowSeconds();
  const active = !!tok && !tok.revoked && tok.expiresAt > now;
  const command = generated ? `.zLK zenlace ${generated}` : '';

  const generate = async () => {
    setBusy(true);
    const hours = unit === 'days' ? amount * 24 : amount;
    const msg = await postJson<TokenInfo>(
      '/panel/api/zenlace/generate',
      { hours },
      {
        silentSuccess: true,
      },
    );
    setBusy(false);
    if (msg.success && msg.obj?.generated) {
      setGenerated(msg.obj.generated);
      qc.setQueryData(keys.zenlace.token(), msg.obj);
    }
  };

  const revoke = async () => {
    const msg = await postJson('/panel/api/zenlace/revoke', {});
    if (msg.success) {
      setGenerated('');
      void qc.invalidateQueries({ queryKey: keys.zenlace.token() });
    }
  };

  const copy = async () => {
    if (await ClipboardManager.copyText(command)) messageApi.success(t('copied'));
  };

  return (
    <div ref={ref} id="token">
      {holder}
      <Card
        title={
          <Space>
            <KeyOutlined aria-hidden />
            {t('pages.proxies.tokenTitle')}
          </Space>
        }
        extra={
          active ? (
            <Tag color="green">{t('pages.proxies.tokenActive')}</Tag>
          ) : (
            <Tag>{t('pages.proxies.tokenNone')}</Tag>
          )
        }
      >
        <Typography.Paragraph type="secondary">{t('pages.proxies.tokenDesc')}</Typography.Paragraph>
        {tok && (
          <Descriptions
            size="small"
            column={{ xs: 1, sm: 2, md: 4 }}
            items={[
              {
                key: 'id',
                label: 'ID',
                children: <span className="fleet-mono">{tok.tokenId}</span>,
              },
              {
                key: 'created',
                label: t('pages.proxies.tokenCreated'),
                children: formatDateTime(tok.createdAt),
              },
              {
                key: 'expires',
                label: t('pages.proxies.tokenExpires'),
                children: tok.revoked
                  ? t('pages.proxies.tokenRevoked')
                  : formatDateTime(tok.expiresAt),
              },
              { key: 'uses', label: t('pages.proxies.tokenUses'), children: tok.uses },
            ]}
          />
        )}
        <Space wrap style={{ marginTop: 8 }}>
          <span>{t('pages.proxies.tokenValidity')}</span>
          <InputNumber<number>
            aria-label={t('pages.proxies.tokenValidity')}
            min={1}
            max={unit === 'days' ? 365 : 8760}
            value={amount}
            onChange={(v) => setAmount(v ?? 1)}
          />
          <Select<Unit>
            aria-label={t('pages.proxies.tokenUnit')}
            value={unit}
            style={{ width: 110 }}
            onChange={setUnit}
            options={[
              { value: 'hours', label: t('pages.proxies.hours') },
              { value: 'days', label: t('pages.proxies.days') },
            ]}
          />
          <Button type="primary" loading={busy} onClick={() => void generate()}>
            {active ? t('pages.proxies.tokenRegenerate') : t('pages.proxies.tokenGenerate')}
          </Button>
          {active && (
            <Popconfirm
              title={t('pages.proxies.tokenRevokeConfirm')}
              okText={t('confirm')}
              cancelText={t('cancel')}
              onConfirm={() => void revoke()}
            >
              <Button danger icon={<StopOutlined aria-hidden />}>
                {t('pages.proxies.tokenRevoke')}
              </Button>
            </Popconfirm>
          )}
        </Space>
        {generated && (
          <Alert
            style={{ marginTop: 12 }}
            type="success"
            showIcon
            title={t('pages.proxies.tokenShownOnce')}
            description={
              <Space direction="vertical" style={{ width: '100%' }}>
                <span>{t('pages.proxies.tokenHowTo')}</span>
                <Space.Compact style={{ width: '100%' }}>
                  <div className="zenith-preview fleet-token" style={{ flex: 1 }}>
                    {command}
                  </div>
                  <Button icon={<CopyOutlined aria-hidden />} onClick={() => void copy()}>
                    {t('copy')}
                  </Button>
                </Space.Compact>
                {info?.panelUrl && (
                  <span className="fleet-sub">
                    {t('pages.proxies.tokenPanelUrl', { url: info.panelUrl })}
                  </span>
                )}
              </Space>
            }
          />
        )}
      </Card>
    </div>
  );
}
