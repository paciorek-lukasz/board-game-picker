import { useState, type FormEvent } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router";
import { useMutation } from "@tanstack/react-query";
import { useApiClient, useSession } from "../app/AuthProvider";
import { Alert, PrimaryButton, SecondaryButton, TextField } from "../components/formControls";
import { describeSubmitFailure, useCountdown } from "./CredentialsPageParts";
import { demoAccounts } from "./demoAccounts";

function pathToReturnTo(locationState: unknown): string {
  const from = (locationState as { from?: unknown } | null)?.from;
  return typeof from === "string" && from.startsWith("/") && !from.startsWith("//") ? from : "/";
}

export function LoginPage() {
  const client = useApiClient();
  const session = useSession();
  const navigate = useNavigate();
  const location = useLocation();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");

  const signIn = useMutation({
    mutationFn: (credentials: { username: string; password: string }) => client.logIn(credentials),
    onSuccess: () => navigate(pathToReturnTo(location.state), { replace: true }),
  });
  const failure = describeSubmitFailure(signIn.error);
  const secondsToWait = useCountdown(failure?.retryAfterSeconds);

  if (session.status === "signed-in" && !signIn.isPending) {
    return <Navigate to={pathToReturnTo(location.state)} replace />;
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    signIn.mutate({ username: username.trim(), password });
  }

  return (
    <div className="mx-auto max-w-md px-4 py-8">
      <h1 className="text-3xl font-black">Sign in</h1>
      <form onSubmit={submit} className="mt-6 space-y-4" noValidate>
        {failure && (
          <Alert>
            {failure.message}
            {secondsToWait > 0 && ` Try again in ${secondsToWait} s.`}
          </Alert>
        )}
        <TextField
          label="Username"
          autoComplete="username"
          value={username}
          onChange={(event) => setUsername(event.target.value)}
          errorMessage={failure?.fieldMessages["username"]}
          required
        />
        <TextField
          label="Password"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          errorMessage={failure?.fieldMessages["password"]}
          required
        />
        <PrimaryButton
          type="submit"
          disabled={signIn.isPending || secondsToWait > 0}
          className="w-full"
        >
          {signIn.isPending ? "Signing in…" : "Sign in"}
        </PrimaryButton>
      </form>

      {demoAccounts.length > 0 && (
        <section className="mt-8" aria-labelledby="demo-heading">
          <h2 id="demo-heading" className="text-sm font-semibold text-muted">
            Just looking around? Try a demo account
          </h2>
          <div className="mt-3 flex flex-wrap gap-2">
            {demoAccounts.map((account) => (
              <SecondaryButton
                key={account.username}
                type="button"
                disabled={signIn.isPending || secondsToWait > 0}
                onClick={() => signIn.mutate(account)}
              >
                {account.username}
              </SecondaryButton>
            ))}
          </div>
        </section>
      )}

      <p className="mt-8 text-sm text-muted">
        No account yet?{" "}
        <Link to="/register" state={location.state} className="text-link underline">
          Create one
        </Link>
      </p>
    </div>
  );
}
