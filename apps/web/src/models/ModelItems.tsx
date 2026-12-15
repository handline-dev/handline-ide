// The models of a model menu, the same in a chat, on a task and in Settings: each tool's short list, the rest behind More models.
import { modelParts, type ToolGroup, type ToolModel } from '@handline/app-core/shared';
import { Fragment } from 'react';
import { MenuItem, SubMenu } from '#src/ui/Menu.tsx';
import { MenuRule } from '#src/chat/agent/menuParts.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';

/** `current`: the id of the model in use. A tool is named only where more than one shows. */
export function ModelItems({ groups, current, onPick }: { groups: ToolGroup[]; current?: string; onPick: (m: ToolModel) => void }) {
  const named = groups.length > 1;
  const row = (m: ToolModel) => {
    const { name, version } = modelParts(m.id, m);
    return (
      <MenuItem key={m.id} checked={m.id === current} onClick={() => m.id !== current && onPick(m)}>
        {name}
        {version && <span className="text-muted"> {version}</span>}
      </MenuItem>
    );
  };
  const list = (part: 'short' | 'more') =>
    groups
      .filter((g) => g[part].length)
      .map((g, i) => (
        <Fragment key={g.tool}>
          {i > 0 && <MenuRule />}
          {named && <ToolHeading group={g} />}
          {g[part].map(row)}
        </Fragment>
      ));
  const more = groups.flatMap((g) => g.more);
  return (
    <>
      {list('short')}
      {more.length > 0 && (
        <>
          {named && <MenuRule />}
          <SubMenu label="More models" checked={more.some((m) => m.id === current)}>
            {list('more')}
          </SubMenu>
        </>
      )}
    </>
  );
}

function ToolHeading({ group }: { group: ToolGroup }) {
  return (
    <div className="flex items-center gap-2 px-2 pt-1 pb-0.5 text-xs text-muted">
      <ToolLogo tool={group.tool} size={14} />
      {group.title}
    </div>
  );
}
