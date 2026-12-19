import { NavLink, Outlet, useLocation } from "react-router";
import { useMutation } from "@tanstack/react-query";
import { useApiClient, useSession } from "./AuthProvider";
import { ThemeToggle } from "../components/ThemeToggle";
import { RouteErrorBoundary } from "../components/RouteErrorBoundary";

const mainLinks = [
  { to: "/", label: "Discover", end: true, alsoActiveFor: "/games/" },
  { to: "/shelf", label: "Shelf", end: false },
  { to: "/recommendations", label: "For you", end: false },
  { to: "/tonight", label: "Tonight", end: false },
];

function navLinkClass(isActive: boolean, compact: boolean) {
  const shape = compact
    ? "rounded-full py-2.5 text-center text-xs"
    : "rounded-full px-4 py-1.5 text-sm";
  return `${shape} ${isActive ? "bg-ink font-semibold text-page" : "text-muted hover:text-ink"}`;
}

function AccountMenu() {
  const session = useSession();
  const client = useApiClient();
  const logOut = useMutation({ mutationFn: () => client.logOut() });

  if (session.status === "signed-in") {
    return (
      <div className="flex items-center gap-2">
        <NavLink
          to="/profile"
          aria-label="Your profile"
          className="flex items-center gap-2 text-sm text-muted hover:text-ink"
        >
          <span
            aria-hidden
            className="flex size-9 items-center justify-center rounded-full border border-line bg-surface font-bold text-ink uppercase"
          >
            {(session.profile.display_name || session.profile.username).charAt(0)}
          </span>
          <span className="hidden max-w-32 truncate sm:inline">
            {session.profile.display_name || session.profile.username}
          </span>
        </NavLink>
        <button
          type="button"
          onClick={() => logOut.mutate()}
          disabled={logOut.isPending}
          className="rounded-full border border-line px-3 py-1.5 text-sm hover:bg-surface"
        >
          Sign out
        </button>
      </div>
    );
  }
  if (session.status === "signed-out") {
    return (
      <NavLink
        to="/login"
        className="rounded-full bg-accent px-4 py-1.5 text-sm font-semibold text-on-accent"
      >
        Sign in
      </NavLink>
    );
  }
  return null;
}

export function Layout() {
  const location = useLocation();
  const session = useSession();
  // the menu of an admin has one more place; the gateway still decides every request
  const links =
    session.status === "signed-in" && session.profile.role === "admin"
      ? [...mainLinks, { to: "/admin/users", label: "Admin", end: false }]
      : mainLinks;
  // a game page belongs to Discover, so the menu keeps showing where the visitor came from
  const isInsideSection = (link: { alsoActiveFor?: string }) =>
    link.alsoActiveFor !== undefined && location.pathname.startsWith(link.alsoActiveFor);
  return (
    <div className="min-h-screen pb-20 md:pb-0">
      <header className="flex items-center justify-between gap-3 px-4 py-3 md:px-6 md:py-4">
        <NavLink to="/" className="text-xl font-black tracking-tight text-link">
          Board Game Picker
        </NavLink>
        <nav
          aria-label="Main"
          className="hidden gap-1 rounded-full border border-line bg-surface p-1 md:flex"
        >
          {links.map((link) => (
            <NavLink
              key={link.to}
              to={link.to}
              end={link.end}
              className={({ isActive }) => navLinkClass(isActive || isInsideSection(link), false)}
            >
              {link.label}
            </NavLink>
          ))}
        </nav>
        <div className="flex items-center gap-2">
          <ThemeToggle />
          <AccountMenu />
        </div>
      </header>

      <main id="main">
        <RouteErrorBoundary key={location.pathname}>
          <Outlet />
        </RouteErrorBoundary>
      </main>

      <nav
        aria-label="Main"
        className={`fixed inset-x-4 bottom-3 z-40 grid ${links.length > 4 ? "grid-cols-5" : "grid-cols-4"} rounded-full border border-line bg-surface p-1 shadow-xl md:hidden`}
      >
        {links.map((link) => (
          <NavLink
            key={link.to}
            to={link.to}
            end={link.end}
            className={({ isActive }) => navLinkClass(isActive || isInsideSection(link), true)}
          >
            {link.label}
          </NavLink>
        ))}
      </nav>
    </div>
  );
}
