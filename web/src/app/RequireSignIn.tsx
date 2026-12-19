import { Navigate, Outlet, useLocation } from "react-router";
import { useSession } from "./AuthProvider";
import { PageMessage } from "../components/PageMessage";

/** Sends a guest to /login and brings them back to the page they wanted after signing in. */
export function RequireSignIn() {
  const session = useSession();
  const location = useLocation();

  if (session.status === "restoring") return <PageMessage title="Loading…" />;
  if (session.status === "unavailable") {
    return (
      <PageMessage
        title="Could not check your session"
        text="The service is busy or unreachable. Reload the page in a moment."
      />
    );
  }
  if (session.status === "signed-out") {
    const wantedPath = location.pathname + location.search;
    return <Navigate to="/login" replace state={{ from: wantedPath }} />;
  }
  return <Outlet />;
}
