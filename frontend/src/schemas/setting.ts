import { z } from 'zod';

const port = z.number().int().min(1).max(65535);
const absolutePath = z.string().regex(/^\//, 'pages.settings.validation.pathLeadingSlash');

export const NetworkTrafficModeSchema = z.enum(['legacy', 'auto', 'manual']);
export type NetworkTrafficMode = z.infer<typeof NetworkTrafficModeSchema>;

// Mirrors entity.AllSetting in internal/web/entity/entity.go.
export const AllSettingFieldsSchema = z
  .object({
    webListen: z.string().optional(),
    webDomain: z.string().optional(),
    webPort: port.optional(),
    webCertFile: z.string().optional(),
    webKeyFile: z.string().optional(),
    webBasePath: absolutePath.optional(),
    sessionMaxAge: z.number().int().min(1).max(525600).optional(),
    publicIpRefreshMinutes: z.number().int().min(0).max(10080).optional(),
    publicIpv6Detect: z.boolean().optional(),
    publicIpv4Override: z.string().optional(),
    publicIpv6Override: z.string().optional(),
    trustedProxyCIDRs: z.string().optional(),
    networkTrafficMode: NetworkTrafficModeSchema.optional(),
    networkTrafficInterface: z.string().max(255).optional(),
    pageSize: z.number().int().min(0).max(1000).optional(),
    datepicker: z.string().optional(),
    timeLocation: z.string().optional(),
    twoFactorEnable: z.boolean().optional(),
    twoFactorToken: z.string().optional(),
    zenlacePublicUrl: z
      .string()
      .regex(/^$|^https?:\/\//, 'pages.settings.validation.zenlaceUrl')
      .optional(),
    zenlacePinCert: z.boolean().optional(),
    zenithTimeZone: z.string().optional(),
    hasTwoFactorToken: z.boolean().optional(),
  })
  .loose();

export const AllSettingSchema = AllSettingFieldsSchema.superRefine((setting, context) => {
  if (setting.networkTrafficMode === 'manual' && !setting.networkTrafficInterface) {
    context.addIssue({
      code: 'custom',
      path: ['networkTrafficInterface'],
      message: 'pages.settings.networkTrafficUnavailable',
    });
  }
});

export type AllSettingInput = z.infer<typeof AllSettingSchema>;

export const AllSettingResponseSchema = AllSettingFieldsSchema;

export const FactoryDefaultsSchema = z.record(z.string(), z.string());

export type FactoryDefaults = z.infer<typeof FactoryDefaultsSchema>;
