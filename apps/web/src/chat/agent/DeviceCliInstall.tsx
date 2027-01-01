import { useRead, useWrite, type LoginNeed } from '@handline/app-data';
import { Download } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { toast } from '#src/ui/toast.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

export function DeviceCliInstall({ need }: { need: LoginNeed }) {
  const device = need.machine ?? '';
  const node = useRead('node.status', {}).data?.nodes.find((item) => item.id === device);
  const devices = useRead('devices.list', {}).data?.devices;
  const paired = devices?.find((item) => (node?.self ? item.master : item.id === node?.device));
  const supported = node?.cli_installs?.[need.vendor] === true && paired?.may?.includes('update') === true;
  const read = useRead('device.cli_update', { device, vendor: need.vendor }, { enabled: supported && !!device });
  const detail = read.data;
  const install = useWrite('device.install_cli');
  const press = useAction();
  const shown = useRef<number | null>(null);
  const observed = useRef<number | null>(null);
  const sameDevice = install.variables?.device === device && install.variables?.vendor === need.vendor;
  const accepted = sameDevice ? install.data?.action : undefined;
  const action =
    accepted && (detail?.action ? detail.action.id < accepted.id : read.dataUpdatedAt <= install.submittedAt) ? accepted : detail?.action;
  useEffect(() => {
    if (action?.state === 'running') observed.current = action.id;
    if (action?.state !== 'failed' || action.stage === 'updating' || shown.current === action.id) return;
    if (observed.current !== action.id && accepted?.id !== action.id) return;
    shown.current = action.id;
    const reason = [action.said, detail?.command, detail?.output].filter(Boolean).join('\n\n');
    toast(`Not installed: ${reason}`, { tone: 'warning', ms: null });
  }, [action, accepted, detail]);
  if (!supported) return null;
  const running = (sameDevice && install.isPending) || action?.state === 'running';
  const count = action?.progress?.of;
  const waiting = `Waiting for ${count === undefined ? '' : `${count} `}${count === 1 ? 'agent' : 'agents'} to finish`;
  if (running)
    return (
      <span className="flex min-h-7 items-center gap-2 text-xs text-muted">
        <Spinner />
        {action?.stage === 'waiting' ? waiting : action?.stage === 'updating' ? 'Updating…' : 'Installing…'}
      </span>
    );
  return (
    <Button
      variant="primary"
      icon={<Download />}
      onClick={() => void press.go(() => install.mutateAsync({ device, vendor: need.vendor, request_id: uuid() }))}
    >
      Install
    </Button>
  );
}
