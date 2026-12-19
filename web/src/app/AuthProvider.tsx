import { createContext, useContext, useEffect, useSyncExternalStore, type ReactNode } from "react";
import { apiClient as defaultApiClient } from "../api/client";
import type { ApiClient, SessionState } from "../api/apiClient";

const ApiClientContext = createContext<ApiClient>(defaultApiClient);

export function useApiClient(): ApiClient {
  return useContext(ApiClientContext);
}

export function useSession(): SessionState {
  const client = useApiClient();
  return useSyncExternalStore(client.subscribeToSession, client.getSessionState);
}

/** Restores the session once, when the page loads: the access token does not survive a reload. */
export function AuthProvider({
  children,
  client = defaultApiClient,
}: {
  children: ReactNode;
  client?: ApiClient;
}) {
  useEffect(() => {
    void client.restoreSession();
  }, [client]);
  return <ApiClientContext.Provider value={client}>{children}</ApiClientContext.Provider>;
}
