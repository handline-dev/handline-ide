// The sessions of other people that a narrower Share would leave running on a machine, asked when the person turns it down.
import type { CallParams } from '@handline/client';
import { useStore } from '@handline/app-react';

export function useUnsharedPreview() {
  const { client } = useStore();
  return (params: CallParams<'node.unshared_preview'>) => client.call('node.unshared_preview', params);
}
