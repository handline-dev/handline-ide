// One of an agent's settings lists or editors, opened from its page.
import type { StaticScreenProps } from '@react-navigation/native';
import { AllowedList, EnvList, McpList, RulesList, SandboxList, SchedulesList } from '#src/agent/ReachParts.tsx';
import { ContextEditor, LessonList, MemoryList } from '#src/agent/ContextParts.tsx';
import { SecretsList } from '#src/agent/SecretsList.tsx';

export type Part = 'role' | 'base' | 'memory' | 'lessons' | 'schedules' | 'allowed' | 'sandbox' | 'mcp' | 'env' | 'secrets' | 'rules';

export const PART_TITLE: Record<Part, string> = {
  role: 'Role',
  base: 'Standing context',
  memory: 'Memory',
  lessons: 'What it learned',
  schedules: 'Schedules',
  allowed: 'Always allowed',
  sandbox: 'Sandbox',
  mcp: 'MCP servers',
  env: 'Environment',
  secrets: 'Secrets',
  rules: 'Rules',
};

export function AgentPart({ route }: StaticScreenProps<{ agent: string; part: Part }>) {
  const { agent, part } = route.params;
  switch (part) {
    case 'role':
    case 'base':
      return <ContextEditor agent={agent} part={part} />;
    case 'memory':
      return <MemoryList agent={agent} />;
    case 'lessons':
      return <LessonList agent={agent} />;
    case 'schedules':
      return <SchedulesList agent={agent} />;
    case 'allowed':
      return <AllowedList agent={agent} />;
    case 'sandbox':
      return <SandboxList agent={agent} />;
    case 'mcp':
      return <McpList agent={agent} />;
    case 'env':
      return <EnvList agent={agent} />;
    case 'secrets':
      return <SecretsList agent={agent} />;
    case 'rules':
      return <RulesList agent={agent} />;
  }
}
