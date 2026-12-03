import { useTranslation } from 'react-i18next';
import { Col, Form, InputNumber, Row, Segmented, Select, Typography } from 'antd';

import type { BwConfig, BwMode } from '@/api/fleet';
import { selectTagRender } from '@/components/form';

const CLOCK = /^([01]\d|2[0-3]):[0-5]\d$/;

const NUMBER_FIELDS: { key: keyof BwConfig; min: number; max: number }[] = [
  { key: 'spacingMin', min: 0, max: 720 },
  { key: 'toleranceMin', min: 1, max: 240 },
  { key: 'resetMaxInvestMin', min: 0, max: 240 },
  { key: 'dailyBudgetMin', min: 0, max: 1440 },
  { key: 'actionCooldownMin', min: 1, max: 1440 },
  { key: 'idleConnectMin', min: 1, max: 120 },
];

// One plan's settings (general plan or a group); mirrors bw.Config.
export default function BwConfigEditor({
  value,
  onChange,
}: {
  value: BwConfig;
  onChange: (next: BwConfig) => void;
}) {
  const { t } = useTranslation();
  const set = <K extends keyof BwConfig>(key: K, v: BwConfig[K]) =>
    onChange({ ...value, [key]: v });
  const modes: BwMode[] = ['spread', 'together', 'staggered', 'maxPlaytime'];

  return (
    <Form layout="vertical">
      <Form.Item label={t('pages.betterwaking.cfg.mode')}>
        <Segmented<BwMode>
          block
          value={value.mode}
          onChange={(m) => set('mode', m)}
          options={modes.map((m) => ({ value: m, label: t(`pages.betterwaking.mode.${m}`) }))}
        />
        <Typography.Paragraph type="secondary" style={{ marginTop: 6, marginBottom: 0 }}>
          {t(`pages.betterwaking.modeDesc.${value.mode}`)}
        </Typography.Paragraph>
      </Form.Item>
      {value.mode !== 'spread' && (
        <Form.Item
          label={t('pages.betterwaking.cfg.anchors')}
          extra={t('pages.betterwaking.cfg.anchorsDesc')}
          htmlFor="bw-anchors"
        >
          <Select<string[]>
            id="bw-anchors"
            tagRender={selectTagRender}
            mode="tags"
            value={value.anchors ?? []}
            tokenSeparators={[',', ' ']}
            placeholder="16:00"
            onChange={(list) =>
              set(
                'anchors',
                list.filter((a) => CLOCK.test(a)),
              )
            }
          />
        </Form.Item>
      )}
      <Row gutter={16}>
        {NUMBER_FIELDS.filter((f) => f.key !== 'spacingMin' || value.mode === 'staggered').map(
          (f) => (
            <Col xs={24} sm={12} md={8} key={f.key}>
              <Form.Item
                label={t(`pages.betterwaking.cfg.${f.key}`)}
                tooltip={t(`pages.betterwaking.cfg.${f.key}Desc`)}
                htmlFor={`bw-${f.key}`}
              >
                <InputNumber<number>
                  id={`bw-${f.key}`}
                  style={{ width: '100%' }}
                  min={f.min}
                  max={f.max}
                  addonAfter="min"
                  value={value[f.key] as number}
                  onChange={(v) => set(f.key, (v ?? f.min) as never)}
                />
              </Form.Item>
            </Col>
          ),
        )}
      </Row>
    </Form>
  );
}
