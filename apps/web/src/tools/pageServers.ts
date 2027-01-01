import { pageServersOf } from '@handline/app-core/shared';
import type { AgentView } from '@handline/client';

export type PageServer = NonNullable<AgentView['servers']>[number];
export { pageServersOf };
