// An Expo config plugin: the iPhone app's third-party notices, made from the packages and Go modules it carries (tools/notices.mjs), go in as a
// Settings bundle, which iOS lists in its Settings app under Handline, Licenses.
const { execFileSync } = require('node:child_process');
const path = require('node:path');
const { IOSConfig, withXcodeProject } = require('expo/config-plugins');

module.exports = function thirdPartyNotices(config) {
  return withXcodeProject(config, (cfg) => {
    const ios = cfg.modRequest.platformProjectRoot;
    const generator = path.resolve(__dirname, '../../../tools/notices.mjs');
    execFileSync('node', [generator, 'phone', path.join(ios, 'Handline', 'Settings.bundle')], { stdio: 'inherit' });
    IOSConfig.XcodeUtils.addResourceFileToGroup({
      filepath: 'Handline/Settings.bundle',
      groupName: 'Handline',
      project: cfg.modResults,
      isBuildFile: true,
    });
    return cfg;
  });
};
