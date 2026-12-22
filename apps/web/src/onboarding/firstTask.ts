// The first workspace's name, from its folder.

/** The workspace's name from its folder's, as workspace.create takes one: lower case, anything else a dash, from its first letter, at most 32. */
export const workspaceNameOf = (folder: string): string =>
  folder
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^[^a-z]+/, '')
    .slice(0, 32)
    .replace(/-$/, '') || 'project';
