import { z } from 'zod';

// Shapes of the panel's own /server endpoints (Go: internal/web/service, controller/server.go).

export const NetworkInterfaceOptionSchema = z.object({
  name: z.string(),
  up: z.boolean(),
});
export type NetworkInterfaceOption = z.infer<typeof NetworkInterfaceOptionSchema>;

export const NetworkInterfacesResponseSchema = z.object({
  automatic: z.string(),
  automaticError: z.string(),
  interfaces: z.array(NetworkInterfaceOptionSchema),
});
export type NetworkInterfacesResponse = z.infer<typeof NetworkInterfacesResponseSchema>;

export const NetworkTrafficSelectionSchema = z.object({
  available: z.boolean(),
  error: z.string(),
  mode: z.string(),
  name: z.string(),
});
export type NetworkTrafficSelection = z.infer<typeof NetworkTrafficSelectionSchema>;

export const PanelRestartSchema = z.object({
  nextPort: z.number().int(),
  nextTls: z.boolean(),
  port: z.number().int(),
  tls: z.boolean(),
});
export type PanelRestart = z.infer<typeof PanelRestartSchema>;

export const PanelUpdateStatusSchema = z.object({
  exitCode: z.number().int(),
  finishedAt: z.number().int(),
  runId: z.string(),
  state: z.string(),
});
export type PanelUpdateStatus = z.infer<typeof PanelUpdateStatusSchema>;
