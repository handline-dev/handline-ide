// Stop first while retaining every home. Only dispose homes and the server run after all stops succeed.
export async function finishRun(devices, keep, stop, dropRun) {
  let failure;
  for (const device of devices) {
    try { await stop(device, true); } catch (error) { failure ??= error; keep = true; }
  }
  if (!keep) {
    for (const device of devices) {
      try { await stop(device, false); } catch (error) { failure ??= error; keep = true; break; }
    }
  }
  if (!keep) {
    try { await dropRun(); } catch (error) { failure = error; keep = true; }
  }
  return { keep, failure };
}
