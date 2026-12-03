import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input, InputNumber, Select, Switch, Tabs } from 'antd';
import {
  ClockCircleOutlined,
  LinkOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
} from '@ant-design/icons';
import type { AllSetting } from '@/models/setting';
import { LanguageManager } from '@/utils';
import { onNumber } from '@/utils/onNumber';
import { DefaultSettingTag, SettingListItem } from '@/components/ui';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { catTabLabel } from './catTabLabel';
import { sanitizePath } from './uriPath';
import NetworkTrafficSettings from './NetworkTrafficSettings';

interface GeneralTabProps {
  allSetting: AllSetting;
  updateSetting: (patch: Partial<AllSetting>) => void;
}

export default function GeneralTab({ allSetting, updateSetting }: GeneralTabProps) {
  const { t } = useTranslation();
  const { isMobile } = useMediaQuery();
  const [lang, setLang] = useState<string>(() => LanguageManager.getLanguage());

  function onLangChange(value: string) {
    setLang(value);
    LanguageManager.setLanguage(value);
  }

  const langOptions = useMemo(
    () =>
      LanguageManager.supportedLanguages.map(
        (l: { value: string; name: string; icon: string }) => ({
          value: l.value,
          label: (
            <>
              <span role="img" aria-label={l.name}>
                {l.icon}
              </span>
              &nbsp;&nbsp;<span>{l.name}</span>
            </>
          ),
        }),
      ),
    [],
  );

  return (
    <Tabs
      defaultActiveKey="1"
      items={[
        {
          key: '1',
          label: catTabLabel(
            <SettingOutlined aria-hidden />,
            t('pages.settings.panelSettings'),
            isMobile,
          ),
          children: (
            <>
              <SettingListItem
                paddings="small"
                title={t('pages.settings.panelListeningIP')}
                description={t('pages.settings.panelListeningIPDesc')}
              >
                <Input
                  value={allSetting.webListen}
                  onChange={(e) => updateSetting({ webListen: e.target.value })}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.panelListeningDomain')}
                description={t('pages.settings.panelListeningDomainDesc')}
              >
                <Input
                  value={allSetting.webDomain}
                  onChange={(e) => updateSetting({ webDomain: e.target.value })}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.panelPort')}
                badge={<DefaultSettingTag settingKey="webPort" value={allSetting.webPort} />}
                description={t('pages.settings.panelPortDesc')}
              >
                <InputNumber
                  value={allSetting.webPort}
                  min={1}
                  max={65535}
                  style={{ width: '100%' }}
                  onChange={onNumber((v) => updateSetting({ webPort: v }))}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.panelUrlPath')}
                description={t('pages.settings.panelUrlPathDesc')}
              >
                <Input
                  value={allSetting.webBasePath}
                  onChange={(e) => updateSetting({ webBasePath: sanitizePath(e.target.value) })}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.sessionMaxAge')}
                badge={
                  <DefaultSettingTag settingKey="sessionMaxAge" value={allSetting.sessionMaxAge} />
                }
                description={t('pages.settings.sessionMaxAgeDesc')}
              >
                <InputNumber
                  value={allSetting.sessionMaxAge}
                  min={60}
                  max={525600}
                  style={{ width: '100%' }}
                  onChange={onNumber((v) => updateSetting({ sessionMaxAge: v }))}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.publicIpRefresh')}
                badge={
                  <DefaultSettingTag
                    settingKey="publicIpRefreshMinutes"
                    value={allSetting.publicIpRefreshMinutes}
                  />
                }
                description={t('pages.settings.publicIpRefreshDesc')}
              >
                <InputNumber
                  value={allSetting.publicIpRefreshMinutes}
                  min={0}
                  max={10080}
                  style={{ width: '100%' }}
                  onChange={onNumber((v) => updateSetting({ publicIpRefreshMinutes: v }))}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.publicIpv6Detect')}
                badge={
                  <DefaultSettingTag
                    settingKey="publicIpv6Detect"
                    value={allSetting.publicIpv6Detect}
                  />
                }
                description={t('pages.settings.publicIpv6DetectDesc')}
              >
                <Switch
                  checked={allSetting.publicIpv6Detect}
                  onChange={(v) => updateSetting({ publicIpv6Detect: v })}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.publicIpv4Override')}
                description={t('pages.settings.publicIpOverrideDesc')}
              >
                <Input
                  value={allSetting.publicIpv4Override}
                  onChange={(e) => updateSetting({ publicIpv4Override: e.target.value.trim() })}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.publicIpv6Override')}
                description={t('pages.settings.publicIpOverrideDesc')}
              >
                <Input
                  value={allSetting.publicIpv6Override}
                  onChange={(e) => updateSetting({ publicIpv6Override: e.target.value.trim() })}
                />
              </SettingListItem>

              <SettingListItem
                paddings="small"
                title={t('pages.settings.trustedProxyCidrs')}
                description={t('pages.settings.trustedProxyCidrsDesc')}
              >
                <Input
                  value={allSetting.trustedProxyCIDRs}
                  placeholder="127.0.0.1/32,::1/128"
                  onChange={(e) => updateSetting({ trustedProxyCIDRs: e.target.value })}
                />
              </SettingListItem>

              <NetworkTrafficSettings allSetting={allSetting} updateSetting={updateSetting} />

              <SettingListItem
                paddings="small"
                title={t('pages.settings.pageSize')}
                badge={<DefaultSettingTag settingKey="pageSize" value={allSetting.pageSize} />}
                description={t('pages.settings.pageSizeDesc')}
              >
                <InputNumber
                  value={allSetting.pageSize}
                  min={0}
                  max={1000}
                  step={5}
                  style={{ width: '100%' }}
                  onChange={onNumber((v) => updateSetting({ pageSize: v }))}
                />
              </SettingListItem>

              <SettingListItem paddings="small" title={t('pages.settings.language')}>
                <Select
                  value={lang}
                  onChange={onLangChange}
                  style={{ width: '100%' }}
                  options={langOptions}
                />
              </SettingListItem>
            </>
          ),
        },
        {
          key: '2',
          label: catTabLabel(<LinkOutlined aria-hidden />, t('pages.settings.zenlace'), isMobile),
          children: (
            <>
              <SettingListItem
                paddings="small"
                title={t('pages.settings.zenlacePublicUrl')}
                description={t('pages.settings.zenlacePublicUrlDesc')}
              >
                <Input
                  value={allSetting.zenlacePublicUrl}
                  placeholder="https://panel.example.com:2053/abc123/"
                  onChange={(e) => updateSetting({ zenlacePublicUrl: e.target.value.trim() })}
                />
              </SettingListItem>
              <SettingListItem
                paddings="small"
                title={t('pages.settings.zenlacePinCert')}
                description={t('pages.settings.zenlacePinCertDesc')}
              >
                <Switch
                  checked={allSetting.zenlacePinCert}
                  onChange={(v) => updateSetting({ zenlacePinCert: v })}
                />
              </SettingListItem>
              <SettingListItem
                paddings="small"
                title={t('pages.settings.zenithTimeZone')}
                description={t('pages.settings.zenithTimeZoneDesc')}
              >
                <Input
                  value={allSetting.zenithTimeZone}
                  placeholder="America/Mexico_City"
                  onChange={(e) => updateSetting({ zenithTimeZone: e.target.value.trim() })}
                />
              </SettingListItem>
            </>
          ),
        },
        {
          key: '3',
          label: catTabLabel(
            <SafetyCertificateOutlined aria-hidden />,
            t('pages.settings.certs'),
            isMobile,
          ),
          children: (
            <>
              <SettingListItem
                paddings="small"
                title={t('pages.settings.publicKeyPath')}
                description={t('pages.settings.publicKeyPathDesc')}
              >
                <Input
                  value={allSetting.webCertFile}
                  onChange={(e) => updateSetting({ webCertFile: e.target.value })}
                />
              </SettingListItem>
              <SettingListItem
                paddings="small"
                title={t('pages.settings.privateKeyPath')}
                description={t('pages.settings.privateKeyPathDesc')}
              >
                <Input
                  value={allSetting.webKeyFile}
                  onChange={(e) => updateSetting({ webKeyFile: e.target.value })}
                />
              </SettingListItem>
            </>
          ),
        },
        {
          key: '4',
          label: catTabLabel(
            <ClockCircleOutlined aria-hidden />,
            t('pages.settings.dateAndTime'),
            isMobile,
          ),
          children: (
            <SettingListItem
              paddings="small"
              title={t('pages.settings.timeZone')}
              description={t('pages.settings.timeZoneDesc')}
            >
              <Input
                value={allSetting.timeLocation}
                onChange={(e) => updateSetting({ timeLocation: e.target.value })}
              />
            </SettingListItem>
          ),
        },
      ]}
    />
  );
}
