import { PageMessage } from "../components/PageMessage";

/** Stands in for the screens of later stages, so the routes and the redirect to sign-in already work. */
export function ComingSoonPage({ title }: { title: string }) {
  return <PageMessage title={title} text="This screen is coming in a later stage." />;
}
