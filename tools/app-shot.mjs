// How tools/app.mjs takes a picture of the test app's window: at one pixel per CSS pixel, since an agent reading a device-pixel picture
// pays several times the tokens for little more it can see; devicePixels keeps the screen's own pixels, for small text.
export async function captureShot(call, devicePixels) {
  const { cssVisualViewport: v } = await call('Page.getLayoutMetrics');
  let scale = 1;
  if (!devicePixels) {
    const r = await call('Runtime.evaluate', { expression: 'devicePixelRatio', returnByValue: true });
    if (r.result?.value > 0) scale = 1 / r.result.value;
  }
  const clip = { x: v.pageX, y: v.pageY, width: v.clientWidth, height: v.clientHeight, scale };
  return call('Page.captureScreenshot', { format: 'png', clip });
}
