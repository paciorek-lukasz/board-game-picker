import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useApiClient } from "../app/AuthProvider";
import { toAccountsQuery, type AccountFilters } from "../admin/accountFilters";
import type {
  Account,
  AccountsPage,
  OwnProfile,
  ProfileChange,
  PublicProfile,
  Role,
} from "./types";

export function useAccounts(filters: AccountFilters) {
  const client = useApiClient();
  return useQuery({
    queryKey: ["admin", "users", toAccountsQuery(filters)],
    queryFn: ({ signal }) =>
      client.request<AccountsPage>("/v1/admin/users", { query: toAccountsQuery(filters), signal }),
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useChangeRole(accountId: number) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (role: Role) =>
      client.request<{ user_id: number; role: Role }>(`/v1/admin/users/${accountId}/role`, {
        method: "PUT",
        body: { role },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["admin"] }),
  });
}

export function useSetAccountActive(accountId: number) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (isActive: boolean) =>
      client.request<Account>(`/v1/admin/users/${accountId}`, {
        method: "PATCH",
        body: { is_active: isActive },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["admin"] }),
  });
}

export function usePublicProfile(username: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: ["profile", "public", username],
    queryFn: ({ signal }) =>
      client.request<PublicProfile>(`/v1/users/${encodeURIComponent(username)}`, { signal }),
    retry: false,
  });
}

export function useChangeOwnProfile() {
  const client = useApiClient();
  return useMutation({
    mutationFn: (change: ProfileChange) =>
      client.request<OwnProfile>("/v1/me", { method: "PATCH", body: change }),
    onSuccess: (profile) => client.replaceProfile(profile),
  });
}
