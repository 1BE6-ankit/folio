// Metro for the pnpm monorepo: watch the workspace, resolve @folio/shared's
// TypeScript sources through its "exports" map, and force ONE copy of React,
// React Native and TanStack Query (apps/web pins a different React patch).
const path = require("node:path");
const { getDefaultConfig } = require("expo/metro-config");
const { withNativeWind } = require("nativewind/metro");

const projectRoot = __dirname;
const workspaceRoot = path.resolve(projectRoot, "../..");
const config = getDefaultConfig(projectRoot);

config.watchFolders = [...new Set([...(config.watchFolders ?? []), workspaceRoot])];
config.resolver.nodeModulesPaths = [path.resolve(projectRoot, "node_modules"), path.resolve(workspaceRoot, "node_modules")];
config.resolver.unstable_enablePackageExports = true;

const SINGLETONS = ["react", "react-dom", "react-native", "@tanstack/react-query", "react-native-css-interop", "react-native-reanimated", "react-native-safe-area-context"];
const appAnchor = path.join(projectRoot, "package.json");
const upstream = config.resolver.resolveRequest;
config.resolver.resolveRequest = (context, moduleName, platform) => {
  const resolve = upstream ?? context.resolveRequest;
  const single = SINGLETONS.some((s) => moduleName === s || moduleName.startsWith(`${s}/`));
  return resolve(single ? { ...context, originModulePath: appAnchor } : context, moduleName, platform);
};

module.exports = withNativeWind(config, { input: "./global.css" });
