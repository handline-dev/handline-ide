import {
  alertRule,
  areas,
  asyncClickRule,
  copy,
  emptyCatchRule,
  keysRule,
  keptRule,
  react,
  READABILITY,
  refs,
  RELATIVE_CALL,
  test,
  unit,
} from '@handline/config/eslint';

// Colors come only from the theme roles in src/styles.css. Tailwind no longer has a palette, so a
// palette class silently draws nothing; these rules turn that and every other way in into an error.
const colorLiteral = String.raw`(#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|oklch|oklab|lab|lch|color)\()`;
const paletteClass = String.raw`\b(bg|text|border|ring|outline|fill|stroke|from|via|to|divide|shadow|accent|caret|decoration|placeholder)-(\[|(slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|black|white)\b)`;
// Any arbitrary value (w-[13px], text-[15px], rounded-[3px]) steps outside the tokens. State variants
// (data-[open]:, aria-[...]:) select, they set no value, so they stay allowed.
const arbitraryValue = String.raw`(^|\s|:)-?(?!(group-|peer-)?(data|aria|has|supports|not|in)-\[)[a-z][\w-]*-\[`;
// A page lives in a pane, so it sizes by the pane (an @container, then @sm: @md: ...), never the window (sm: md: ...).
const viewport = String.raw`(^|\s)(sm|md|lg|xl|2xl):`;
const viewportMessage = 'Size by the pane with container queries (@sm:, @md: ... under an @container), not the window.';
// The type scale has four sizes (text-xs, text-sm, text-base, text-lg): text-xl and up are not defined, so they draw nothing.
const undefinedTextSize = String.raw`(^|\s|:)text-(\d*xl)\b`;
const message = 'Use a design token from src/styles.css (color role, text-*, rounded-*) or a component in src/ui.';
// An element that opens a tab takes its click, drag and right-click from useOpenable (src/layout/openable.tsx), so every one of them
// opens the same ways. This catches the usual slip, openTab or startTabDrag called in an element's own handler.
const openable = 'Spread useOpenable(opens) from src/layout/openable.tsx on it instead.';
const onHandler = 'JSXAttribute[name.name=/^on(Click|AuxClick|KeyDown|DragStart|ContextMenu)$/]';
// useOpenTab outside src/layout opens with no gesture of its own: only an opener with no click (a command, a call's answer) may, and says why.
const openTabCall = {
  selector: "CallExpression[callee.name='useOpenTab']",
  message: 'Open through useOpenable (src/layout/openable.tsx); an opener with no click says why on an eslint-disable line.',
};
const openOutsideOpenable = [
  { selector: `${onHandler} CallExpression[callee.name='openTab']`, message: openable },
  { selector: `${onHandler} CallExpression[callee.name='startTabDrag']`, message: openable },
];
// Stored text shown on one line goes through previewText (usePreview in src/ui/refs.tsx), which also writes <@key> as names; these two alone leave them raw.
const rawPreview = {
  selector: 'CallExpression[callee.name=/^(withoutMarks|plainLine)$/]',
  message: 'Show stored text through usePreview (src/ui/refs.tsx) or Markdown, which write <@key> as names.',
};
// Town is a unit of its own (src/town/README.md): what it may import from the rest of the app.
const town = unit(import.meta.dirname, {
  folder: 'town',
  entry: 'mode.tsx',
  may: [
    // the shared layers
    'ui/',
    'layout/',
    'persist/',
    'format/',
    // the app's theme, which the town's day and evening follow
    'theme.ts',
    // the phone page's styles (phoneMain.tsx)
    'styles.css',
    // the work screens' tab bars it floats, and the panels and actions it embeds
    'Workspace.tsx',
    'NewWorkspace.tsx',
    'workspace/NameStep.tsx',
    'workspace/WorkspaceMenu.tsx',
    // a moving workspace's card reopens its move window
    'workspace/MoveTo.tsx',
    'NewAgent.tsx',
    'AgentMenu.tsx',
    'newTeam.ts',
    'chat/agent/SetGoing.tsx',
    'requests/rows.tsx',
    'requests/shared.tsx',
    // the asks to share a device, rows of the HQ's waits board
    'requests/ShareAskRows.tsx',
    'palette/Palette.tsx',
    'palette/store.ts',
    'settings/open.ts',
    'onboarding/GetStarted.tsx',
    'onboarding/firstTask.ts',
    'connection/clusters.tsx',
    'connection/ClusterWord.tsx',
    'connection/TellOffice.tsx',
    'sidebar/Row.tsx',
    // a workspace's building moved in the person's order as the sidebar moves its section
    'sidebar/workspaceDrag.ts',
    // a new agent's chat ready to type in, and the parts of the sidebar's agent card a person's card shows
    'chat/focusAsked.ts',
    'sidebar/Beside.tsx',
    'settings/DeviceControls.tsx',
    'settings/data/devices.ts',
    // the card a click on another person opens
    'settings/PersonWaits.tsx',
    'chat/agent/BackgroundItem.tsx',
    // an agent's web page, opened from the globe by its name as the chat's Open page opens it
    'tools/OpenPage.tsx',
    // a picture hung in an office opens in the chat's picture viewer, and a file saves as a chat's does
    'chat/MessageImages.tsx',
    // files let go on a person go with its next message, as if let go in its chat
    'chat/attachments.tsx',
  ],
});

// `part`: src/layout, src/town, or the rest of src; each takes its own import() fence from the town unit.
const rules = (part) => ({
  files: part === 'rest' ? ['src/**/*.{ts,tsx}'] : [`src/${part}/**/*.{ts,tsx}`],
  ...(part === 'rest' ? { ignores: ['src/layout/**', 'src/town/**'] } : {}),
  rules: {
    'no-restricted-syntax': [
      'error',
      RELATIVE_CALL,
      part === 'town' ? town.calls.inside : town.calls.outside,
      ...READABILITY,
      ...openOutsideOpenable,
      ...(part === 'layout' ? [] : [openTabCall]),
      rawPreview,
      // A pending call shows on its button as busy (Button's busy, or a Spinner in a raw button), not as swapped words.
      {
        selector: "ConditionalExpression[test.property.name='isPending'] > Literal.consequent[value=/…$/]",
        message: 'Show a pending call with the button busy (Button busy), not "…ing" words.',
      },
      // A moment is written short (app-core's agoOrDate, clockTime, day, clockOrDay), never as a long locale date and time.
      {
        selector: 'Property[key.name=/^(dateStyle|timeStyle)$/]',
        message: 'Write a moment short with @handline/app-core/shared (agoOrDate, clockTime, day, clockOrDay), not dateStyle or timeStyle.',
      },
      // An expand button keeps its place when what it opens grows: it spreads useKeepPlace's keep (src/ui/Disclosure.tsx). A role (a
      // combobox's list) is not content opened in place.
      {
        selector:
          "JSXOpeningElement:has(> JSXAttribute[name.name='aria-expanded']):not(:has(> JSXSpreadAttribute[argument.name='keep'])):not(:has(> JSXAttribute[name.name='role']))",
        message: 'An expand button spreads {...keep} from useKeepPlace, or is Disclosure (src/ui/Disclosure.tsx).',
      },
      ...[colorLiteral, paletteClass, arbitraryValue, undefinedTextSize].flatMap((re) => [
        { selector: `Literal[value=/${re}/]`, message },
        { selector: `TemplateElement[value.raw=/${re}/]`, message },
      ]),
      { selector: `Literal[value=/${viewport}/]`, message: viewportMessage },
      { selector: `TemplateElement[value.raw=/${viewport}/]`, message: viewportMessage },
    ],
  },
});

// A failure is a toast, a failed read LoadFailed, and a click that waits shows busy (packages/config/eslint/actions.js).
const actions = {
  files: ['src/**/*.{ts,tsx}'],
  plugins: { actions: { rules: { alert: alertRule, 'empty-catch': emptyCatchRule, 'async-click': asyncClickRule } } },
  rules: {
    'actions/alert': ['error', { allow: ['src/ui/LoadFailed.tsx', 'src/ui/toast.tsx', 'src/ui/Field.tsx', 'src/tools/WebFailed.tsx'] }],
    'actions/empty-catch': 'error',
    'actions/async-click': 'error',
  },
};

// The files that read keys themselves, past the shortcut table (packages/config/eslint/keys.js): the registry, and the text-input
// owners (composer, editors, terminal, viewer, small fields, splitters, the town's held walk keys) that keep their own Enter, Esc and
// arrows.
const KEY_OWNERS = [
  'src/ui/shortcut.ts',
  'src/ui/keyHints.ts',
  'src/WorkspaceFolders.tsx',
  'src/changes/CommentNotes.tsx',
  'src/chat/Chat.tsx',
  'src/chat/ClampedCommand.tsx',
  'src/chat/Composer.tsx',
  'src/chat/PermissionChoices.tsx',
  'src/chat/Suggest.tsx',
  'src/chat/agent/ContextRing.tsx',
  'src/chat/voice/HoldToTalk.tsx',
  'src/connection/clusters.tsx',
  'src/layout/openable.tsx',
  'src/layout/paneGrip.tsx',
  'src/models/EffortRow.tsx',
  'src/palette/Palette.tsx',
  'src/requests/Line.tsx',
  'src/settings/AgentSecrets.tsx',
  'src/ui/SecretValue.tsx',
  'src/settings/ClusterList.tsx',
  'src/settings/ProjectSetup.tsx',
  'src/settings/RegistryRow.tsx',
  'src/settings/RoleEditor.tsx',
  'src/sidebar/Groups.tsx',
  'src/sidebar/Unread.tsx',
  'src/tools/LeaseChip.tsx',
  'src/tools/PlanStrip.tsx',
  'src/tools/Review.tsx',
  'src/tools/ScreenFrameView.tsx',
  'src/tools/TaskEvents.tsx',
  'src/tools/TerminalTab.tsx',
  'src/tools/WebCanvas.tsx',
  'src/tools/WebFind.tsx',
  'src/tools/WebTab.tsx',
  'src/tools/pageShot.ts',
  'src/tools/screenInput.ts',
  'src/tools/webInput.ts',
  'src/town/ArrangePanel.tsx',
  'src/town/NearWindow.tsx',
  'src/town/Signs.tsx',
  'src/town/founder.tsx',
  'src/town/officeView.tsx',
  'src/town/useArrange.ts',
  'src/ui/Markdown.tsx',
  'src/ui/NamePicker.tsx',
  'src/ui/NumberStepper.tsx',
  'src/ui/SelectionBar.tsx',
  'src/ui/Splitter.tsx',
  'src/ui/keptScroll.ts',
  'src/ui/layers.tsx',
  'src/ui/modal.tsx',
  'src/ui/PromptDialog.tsx',
  'src/usage/AccountName.tsx',
  'src/usage/AccountParts.tsx',
  'src/usage/LoginSteps.tsx',
  'src/usage/Usage.tsx',
  'src/viewer/FileBytes.tsx',
  'src/viewer/ImageViewer.tsx',
  'src/viewer/Stage.tsx',
  'src/viewer/fileTarget.ts',
  'src/workspace/WorkspaceTitle.tsx',
];

const keys = {
  files: ['src/**/*.{ts,tsx}'],
  plugins: { keys: { rules: { own: keysRule } } },
  rules: { 'keys/own': ['error', { allow: KEY_OWNERS }] },
};

// app-core's entry per area (packages/app-core/package.json): the folders of each area, and the screens that truly span two.
const area = areas(import.meta.dirname, {
  folders: {
    chat: 'chat',
    'chat/agent': 'agents',
    'chat/voice': 'voice',
    sidebar: 'agents',
    tools: 'tasks',
    changes: 'tasks',
    editor: 'tasks',
    requests: 'requests',
    viewer: 'requests',
    usage: 'usage',
    settings: 'devices',
    connection: 'devices',
    town: 'look',
  },
  spans: {
    'AgentOpenIn.tsx': ['agents'],
    'ui/taskLook.tsx': ['tasks'],
    'ui/refusal.tsx': ['requests'],
    'requests/OpenRequests.tsx': ['tasks'],
    'palette/sections.tsx': ['chat'],
    'chat/Chat.tsx': ['agents'],
    'chat/ProposalCard.tsx': ['requests'],
    'chat/ProposalGroup.tsx': ['requests'],
    'chat/agent/AccountItem.tsx': ['usage'],
    'chat/agent/AccountSwitch.tsx': ['chat', 'usage'],
    'chat/agent/ModelChip.tsx': ['chat'],
    'chat/agent/MoveSwitch.tsx': ['usage'],
    'chat/agent/SetGoing.tsx': ['usage'],
    'chat/agent/SwitchPick.tsx': ['usage'],
    'sidebar/LoadList.tsx': ['devices'],
    'sidebar/StatusRow.tsx': ['usage'],
    'tools/TaskAlongside.tsx': ['chat'],
    'town/WaitsBoard.tsx': ['requests'],
  },
});

// What an input shows is kept with useKept when its tab is left (packages/config/eslint/actions.js).
const kept = {
  files: ['src/**/*.tsx'],
  plugins: { kept: { rules: { 'use-kept': keptRule } } },
  rules: { 'kept/use-kept': 'error' },
};

export default [
  ...react(import.meta.dirname),
  ...town.imports,
  area,
  rules('rest'),
  rules('town'),
  rules('layout'),
  copy,
  refs,
  actions,
  keys,
  kept,
  ...test,
];
