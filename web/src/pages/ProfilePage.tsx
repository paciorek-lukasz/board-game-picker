import { useState, type FormEvent } from "react";
import { Link } from "react-router";
import { useChangeOwnProfile } from "../api/accountQueries";
import { describeError } from "../api/describeError";
import { useSession } from "../app/AuthProvider";
import { Alert, PrimaryButton, TextField } from "../components/formControls";
import { formatDate } from "../components/formatDate";
import { PageMessage } from "../components/PageMessage";

export function ProfilePage() {
  const session = useSession();
  if (session.status !== "signed-in") return <PageMessage title="Loading…" />;
  // the form starts from the profile as it is now; after a save the session holds the new one
  return <ProfileForm key={session.profile.id} />;
}

function ProfileForm() {
  const session = useSession();
  const change = useChangeOwnProfile();
  const profile = session.status === "signed-in" ? session.profile : undefined;
  const [displayName, setDisplayName] = useState(profile?.display_name ?? "");
  const [bio, setBio] = useState(profile?.bio ?? "");
  const [country, setCountry] = useState(profile?.country ?? "");
  const [saved, setSaved] = useState(false);
  const failure = change.error ? describeError(change.error) : undefined;
  if (!profile) return null;

  function submit(event: FormEvent) {
    event.preventDefault();
    setSaved(false);
    change.mutate(
      { display_name: displayName.trim(), bio: bio.trim(), country: country.trim() },
      { onSuccess: () => setSaved(true) },
    );
  }

  return (
    <div className="mx-auto max-w-xl px-4 pb-8">
      <h1 className="text-3xl font-black">Your profile</h1>
      <p className="mt-2 text-muted">
        @{profile.username} · joined {formatDate(profile.joined_at)}
        {profile.role === "admin" && " · admin"}
      </p>
      <p className="mt-1 text-sm">
        <Link to={`/users/${encodeURIComponent(profile.username)}`} className="text-link underline">
          See how others see it
        </Link>
      </p>

      <form onSubmit={submit} className="mt-6 space-y-4" noValidate>
        {failure && <Alert>{failure.message}</Alert>}
        {saved && (
          <p role="status" className="rounded-xl border border-line px-4 py-3 text-sm">
            Saved.
          </p>
        )}
        <TextField
          label="Display name"
          value={displayName}
          onChange={(event) => setDisplayName(event.target.value)}
          errorMessage={failure?.fieldMessages["display_name"]}
        />
        <TextField
          label="Country"
          value={country}
          onChange={(event) => setCountry(event.target.value)}
          errorMessage={failure?.fieldMessages["country"]}
        />
        <div>
          <label htmlFor="profile-bio" className="mb-1 block text-sm font-medium">
            About you
          </label>
          <textarea
            id="profile-bio"
            rows={5}
            value={bio}
            onChange={(event) => setBio(event.target.value)}
            aria-invalid={failure?.fieldMessages["bio"] ? true : undefined}
            aria-describedby={failure?.fieldMessages["bio"] ? "profile-bio-problem" : undefined}
            className="w-full rounded-xl border border-line bg-surface px-3 py-2.5 text-ink"
          />
          {failure?.fieldMessages["bio"] && (
            <p id="profile-bio-problem" className="mt-1 text-sm text-danger">
              {failure.fieldMessages["bio"]}
            </p>
          )}
        </div>
        <PrimaryButton type="submit" disabled={change.isPending}>
          {change.isPending ? "Saving…" : "Save"}
        </PrimaryButton>
      </form>
    </div>
  );
}
