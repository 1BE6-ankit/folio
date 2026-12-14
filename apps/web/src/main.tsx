import "./styles/index.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { ApiRoot } from "./app/App";
import { AuthProvider, createUserManager } from "./app/auth";
import { loadConfig } from "./app/config";
import { ConfigContext } from "./app/configContext";
import { Landing } from "./app/Landing";
import { ThemeProvider } from "./app/theme";

async function boot() {
  const config = await loadConfig();
  const userManager = createUserManager(config);
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <ConfigContext.Provider value={config}>
      <ThemeProvider>
        <AuthProvider userManager={userManager} signedOut={(signIn) => <Landing onSignIn={signIn} />}>
          <ApiRoot config={config} />
        </AuthProvider>
      </ThemeProvider>
      </ConfigContext.Provider>
    </StrictMode>,
  );
}

void boot();
