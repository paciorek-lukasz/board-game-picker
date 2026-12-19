import { Outlet } from "react-router";
import { useSession } from "./AuthProvider";
import { PageMessage } from "../components/PageMessage";

/**
 * Hides the admin screens from everybody else. The role comes from the session and may be up to 15
 * minutes old; the gateway decides every request (a 403 is shown by the screen itself).
 */
export function RequireAdmin() {
  const session = useSession();
  if (session.status === "signed-in" && session.profile.role !== "admin") {
    return <PageMessage title="No access" text="This part is only for admins." />;
  }
  return <Outlet />;
}
