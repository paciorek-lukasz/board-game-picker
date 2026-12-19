import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { useQueryClient } from "@tanstack/react-query";
import { PRIVATE_QUERY_KEYS } from "../api/privateQueryKeys";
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
  const queryClient = useQueryClient();
  const signedInUserId = useRef<number | undefined>(undefined);

  useEffect(() => {
    void client.restoreSession();
  }, [client]);

  // Whoever was signed in before must leave nothing behind for whoever comes next.
  useEffect(() => {
    return client.subscribeToSession(() => {
      const state = client.getSessionState();
      const userId = state.status === "signed-in" ? state.profile.id : undefined;
      if (userId === signedInUserId.current) return;
      signedInUserId.current = userId;
      for (const key of PRIVATE_QUERY_KEYS) queryClient.removeQueries({ queryKey: [key] });
    });
  }, [client, queryClient]);
  return <ApiClientContext.Provider value={client}>{children}</ApiClientContext.Provider>;
}
