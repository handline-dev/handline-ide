// electron-builder's afterSign hook: an app electron-builder left unsigned (no Developer ID, identity null) is signed ad hoc, which Apple Silicon
// needs before it will run the app at all.
import { execFileSync } from 'node:child_process';
import path from 'node:path';

export default function adHocSign(context) {
  if (context.packager.platformSpecificBuildOptions.identity !== null) return;
  const app = path.join(context.appOutDir, `${context.packager.appInfo.productFilename}.app`);
  for (const bin of ['handlined', 'hl', 'tmux']) {
    execFileSync('codesign', ['--force', '--sign', '-', path.join(app, 'Contents', 'Resources', 'bin', bin)], { stdio: 'inherit' });
  }
  const agent = path.join(app, 'Contents', 'Resources', 'bin', 'Handline Agent.app');
  execFileSync('codesign', ['--force', '--sign', '-', '--identifier', 'dev.handline.agent', agent], { stdio: 'inherit' });
  const computerUse = path.join(app, 'Contents', 'Resources', 'bin', 'Handline Computer Use.app');
  execFileSync('codesign', ['--force', '--sign', '-', '--identifier', 'dev.handline.app.computer-use', computerUse], { stdio: 'inherit' });
  execFileSync('codesign', ['--force', '--deep', '--sign', '-', app], { stdio: 'inherit' });
}
