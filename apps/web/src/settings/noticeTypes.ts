// The shell's notice settings and what it says about them, named from the shell's own methods.
import type { ShellApi } from '@handline/app-core/shared';

export type ShellNotices = Parameters<Parameters<NonNullable<ShellApi['onNotices']>>[0]>[0];
export type ShellNoticeSettings = Pick<
  ShellNotices,
  'notice_level' | 'notice_kinds' | 'notice_every' | 'notice_quiet_days' | 'notice_quiet_hours'
>;
