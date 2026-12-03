import { ObjectUtil } from '@/utils';
import type { NetworkTrafficMode } from '@/schemas/setting';

export class AllSetting {
  webListen = '';
  webDomain = '';
  webPort = 2053;
  webCertFile = '';
  webKeyFile = '';
  webBasePath = '/';
  sessionMaxAge = 360;
  publicIpRefreshMinutes = 5;
  publicIpv6Detect = true;
  publicIpv4Override = '';
  publicIpv6Override = '';
  trustedProxyCIDRs = '127.0.0.1/32,::1/128';
  networkTrafficMode: NetworkTrafficMode = 'legacy';
  networkTrafficInterface = '';
  pageSize = 25;
  datepicker = 'gregorian';
  timeLocation = 'Local';
  twoFactorEnable = false;
  twoFactorToken = '';
  zenlacePublicUrl = '';
  zenlacePinCert = false;
  zenithTimeZone = 'America/Mexico_City';
  hasTwoFactorToken = false;

  constructor(data?: unknown) {
    if (data != null) {
      ObjectUtil.cloneProps(this, data);
    }
  }

  equals(other: AllSetting): boolean {
    return ObjectUtil.equals(this, other);
  }
}
