// Deterministic env for tests (EXPO_PUBLIC_* are inlined at build time in the app).
process.env.EXPO_PUBLIC_API_BASE_URL = "http://api.test";
process.env.EXPO_PUBLIC_KEYCLOAK_URL = "http://kc.test";
