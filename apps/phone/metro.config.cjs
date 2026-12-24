// The workspace packages are read as source; react and react-native resolve to this app's copies only, so the packages' own
// devDependency copies of react are never loaded twice.
const path = require('path');
const { getDefaultConfig } = require('expo/metro-config');

const root = path.resolve(__dirname, '../..');
const config = getDefaultConfig(__dirname);
config.watchFolders = [root];
config.resolver.assetExts = [...config.resolver.assetExts, 'html']; // the Town page is a bundled asset
config.resolver.nodeModulesPaths = [path.resolve(__dirname, 'node_modules'), path.resolve(root, 'node_modules')];
const single = new Set(['react', 'react-native', '@tanstack/react-query']);
const base = config.resolver.resolveRequest;
config.resolver.resolveRequest = (context, name, platform) => {
  const top = name.startsWith('@') ? name.split('/').slice(0, 2).join('/') : name.split('/')[0];
  if (single.has(top)) {
    return context.resolveRequest({ ...context, originModulePath: path.join(__dirname, 'index.ts') }, name, platform);
  }
  return (base ?? context.resolveRequest)(context, name, platform);
};
module.exports = config;
