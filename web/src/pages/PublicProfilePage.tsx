import { useParams } from "react-router";
import { usePublicProfile } from "../api/accountQueries";
import { ApiError } from "../api/problem";
import { ErrorPanel } from "../components/ErrorPanel";
import { formatDate } from "../components/formatDate";
import { PageMessage } from "../components/PageMessage";

export function PublicProfilePage() {
  const { username = "" } = useParams();
  const profile = usePublicProfile(username);

  if (profile.isPending) return <PageMessage title="Loading…" />;
  if (profile.isError) {
    if (profile.error instanceof ApiError && profile.error.status === 404) {
      return (
        <PageMessage title="User not found" text="The account does not exist or was archived." />
      );
    }
    return (
      <div className="px-4 py-10">
        <ErrorPanel error={profile.error} onRetry={() => void profile.refetch()} />
      </div>
    );
  }

  const { display_name: displayName, bio, country, joined_at: joinedAt } = profile.data;
  return (
    <div className="mx-auto max-w-xl px-4 pb-8">
      <h1 className="text-3xl font-black">{displayName || profile.data.username}</h1>
      <p className="mt-2 text-muted">
        @{profile.data.username}
        {country && ` · ${country}`} · joined {formatDate(joinedAt)}
      </p>
      {bio ? (
        <p className="mt-6 text-lg leading-relaxed whitespace-pre-line">{bio}</p>
      ) : (
        <p className="mt-6 text-muted">This person has not written anything about themselves.</p>
      )}
    </div>
  );
}
