import { createContext, useContext } from "react";

import type { FolioConfig } from "./config";

export const ConfigContext = createContext<FolioConfig>({ apiBaseUrl: "", keycloakUrl: "http://localhost:8180", realm: "folio", clientId: "folio-web" });
export const useConfig = () => useContext(ConfigContext);
