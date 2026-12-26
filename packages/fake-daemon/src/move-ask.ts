// agent.move: the owner's call moves the agent; an agent's call is kept as a proposal, and only the owner's approve moves it.
import { badRequest } from '#src/errors.ts';
import type { Call } from '#src/handlers.ts';

export function agentMove({ p, c, actor, script, agent }: Call): unknown {
  const s = agent();
  if (typeof p.account !== 'string' || !p.account) throw badRequest('account names an account', 'account');
  const account = p.account;
  const model = typeof p.model === 'string' ? { model: p.model.trim() } : {};
  const move = (by: typeof actor) => {
    // As the daemon: a move asked mid-turn is kept and runs when the turn ends.
    if (s.state === 'running') {
      s.fx.view = { ...s.fx.view, pending_move: { to: account, ...model, since: new Date().toISOString(), phase: 'scheduled' } };
      script.setState(s, s.state, by);
      return script.accepted('Kept until the turn ends.');
    }
    s.fx.account = account;
    script.setState(s, s.state, by);
    return script.accepted('Moved.');
  };
  if (c.caller.kind !== 'agent') return move(actor);
  const label = `Move ${s.fx.name} to ${account}${model.model ? ` on ${model.model}` : ''}`;
  const key = `${s.fx.name} ${account} ${model.model ?? ''}`;
  const prop = script.proposals.asked.ask({ method: 'agent.move', label, key, by: c.caller.key, make: move });
  return { accepted: false, proposal: prop.id, said: `Waiting for the owner: ${label}` };
}
