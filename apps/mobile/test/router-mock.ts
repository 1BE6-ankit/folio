
/** expo-router stand-in for screen tests: records navigation. */
export const mockRouter = { push: jest.fn(), replace: jest.fn(), back: jest.fn(), dismissTo: jest.fn(), setParams: jest.fn(), navigate: jest.fn() };
export const mockParams: Record<string, string | undefined> = {};
