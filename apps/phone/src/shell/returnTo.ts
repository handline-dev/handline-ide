// Opening a chat, a task or a file whose screen is already under this one goes back to it. The stack would move that screen to the top
// instead, and iOS then leaves the one it was moved over dead to touch: nothing on it scrolls or presses.
import type { NavigationAction, NavigationState, Router } from '@react-navigation/native';

type Navigate = NavigationAction & { payload?: { name?: string } };

export const returnTo = <State extends NavigationState, Action extends NavigationAction>(
  original: Pick<Router<State, Action>, 'getStateForAction'>,
): Pick<Router<State, Action>, 'getStateForAction'> => ({
  getStateForAction: (state, action, options) => {
    const { name } = (action as Navigate).payload ?? {};
    const known = action.type === 'NAVIGATE' && !!name && !!options.routeGetIdList[name];
    return original.getStateForAction(state, known ? { ...action, payload: { ...action.payload, pop: true } } : action, options);
  },
});
