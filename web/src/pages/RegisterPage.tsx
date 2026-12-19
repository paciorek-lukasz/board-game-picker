import { useState, type FormEvent } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router";
import { useMutation } from "@tanstack/react-query";
import { useApiClient, useSession } from "../app/AuthProvider";
import { Alert, PrimaryButton, TextField } from "../components/formControls";
import { describeSubmitFailure, useCountdown } from "./CredentialsPageParts";

export function RegisterPage() {
  const client = useApiClient();
  const session = useSession();
  const navigate = useNavigate();
  const location = useLocation();
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");

  const register = useMutation({
    mutationFn: () =>
      client.register({ username: username.trim(), password, display_name: displayName.trim() }),
    onSuccess: () => navigate("/", { replace: true }),
  });
  const failure = describeSubmitFailure(register.error);
  const secondsToWait = useCountdown(failure?.retryAfterSeconds);

  if (session.status === "signed-in" && !register.isPending) return <Navigate to="/" replace />;

  function submit(event: FormEvent) {
    event.preventDefault();
    register.mutate();
  }

  return (
    <div className="mx-auto max-w-md px-4 py-8">
      <h1 className="text-3xl font-black">Create an account</h1>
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
          label="Display name"
          autoComplete="name"
          value={displayName}
          onChange={(event) => setDisplayName(event.target.value)}
          errorMessage={failure?.fieldMessages["display_name"]}
          required
        />
        <TextField
          label="Password"
          type="password"
          autoComplete="new-password"
          hint="At least 8 characters."
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          errorMessage={failure?.fieldMessages["password"]}
          required
        />
        <PrimaryButton
          type="submit"
          disabled={register.isPending || secondsToWait > 0}
          className="w-full"
        >
          {register.isPending ? "Creating…" : "Create account"}
        </PrimaryButton>
      </form>
      <p className="mt-8 text-sm text-muted">
        Already have an account?{" "}
        <Link to="/login" state={location.state} className="text-link underline">
          Sign in
        </Link>
      </p>
    </div>
  );
}
