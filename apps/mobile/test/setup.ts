
// Zero-warning gate (same as apps/web): any console.error / console.warn fails the test.
let logs: string[] = [];
beforeEach(() => {
  logs = [];
  for (const kind of ["error", "warn"] as const) {
    jest.spyOn(console, kind).mockImplementation((...args: unknown[]) => {
      logs.push(`console.${kind}: ${args.map((a) => (a instanceof Error ? a.message : String(a))).join(" ")}`);
    });
  }
});
afterEach(() => {
  jest.restoreAllMocks();
  expect(logs).toEqual([]);
});

jest.mock("expo-haptics", () => ({
  notificationAsync: jest.fn(() => Promise.resolve()),
  selectionAsync: jest.fn(() => Promise.resolve()),
  impactAsync: jest.fn(() => Promise.resolve()),
  NotificationFeedbackType: { Success: "success", Warning: "warning", Error: "error" },
  ImpactFeedbackStyle: { Light: "light" },
}));

const mockStore = new Map<string, string>();
jest.mock("expo-secure-store", () => ({
  getItemAsync: jest.fn(async (k: string) => mockStore.get(k) ?? null),
  setItemAsync: jest.fn(async (k: string, v: string) => void mockStore.set(k, v)),
  deleteItemAsync: jest.fn(async (k: string) => void mockStore.delete(k)),
}));

jest.mock("expo-localization", () => ({ getLocales: () => [{ decimalSeparator: ".", languageTag: "en-US" }] }));

// Reanimated 4 / worklets need native runtimes; tests use a small typed double.
// eslint-disable-next-line @typescript-eslint/no-require-imports
jest.mock("react-native-reanimated", () => require("./mocks/reanimated"));
// eslint-disable-next-line @typescript-eslint/no-require-imports
jest.mock("react-native-worklets", () => require("./mocks/worklets"));

jest.mock("expo-image-manipulator", () => ({
  SaveFormat: { JPEG: "jpeg" },
  ImageManipulator: {
    manipulate: (uri: string) => ({
      resize() {
        return this;
      },
      renderAsync: async () => ({ saveAsync: async () => ({ uri: uri.replace(/\.\w+$/, ".jpg"), width: 1200, height: 1600 }) }),
    }),
  },
}));
jest.mock("expo-image-picker", () => ({ launchImageLibraryAsync: jest.fn(async () => ({ canceled: true, assets: [] })) }));
jest.mock("expo-document-picker", () => ({ getDocumentAsync: jest.fn(async () => ({ canceled: true, assets: [] })) }));
jest.mock("expo-web-browser", () => ({ maybeCompleteAuthSession: jest.fn(), openBrowserAsync: jest.fn(async () => ({})), openAuthSessionAsync: jest.fn() }));

jest.mock("expo-router", () => {
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  const React = require("react");
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  const m = require("./router-mock");
  return {
    useRouter: () => m.mockRouter,
    useLocalSearchParams: () => m.mockParams,
    useFocusEffect: (cb: () => void) => React.useEffect(() => cb(), [cb]),
    Redirect: () => null,
  };
});
