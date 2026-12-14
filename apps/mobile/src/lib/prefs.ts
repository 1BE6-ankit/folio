import * as SecureStore from "expo-secure-store";

/** Small key/value preferences (theme) and the refresh token, in the OS keychain. */
export const prefs = {
  async get(key: string): Promise<string | null> {
    try {
      return await SecureStore.getItemAsync(key);
    } catch {
      return null;
    }
  },
  async set(key: string, value: string | null): Promise<void> {
    try {
      if (value === null) await SecureStore.deleteItemAsync(key);
      else await SecureStore.setItemAsync(key, value);
    } catch {
      // keychain unavailable: preference lives for this session only
    }
  },
};
