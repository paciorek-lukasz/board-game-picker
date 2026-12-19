import { Component, type ReactNode } from "react";
import { PageMessage } from "./PageMessage";

/** Catches an unexpected error of one screen, so the rest of the page (the menu) keeps working. */
export class RouteErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch(error: unknown) {
    console.error("A screen failed to render", error);
  }

  render() {
    if (this.state.failed) {
      return <PageMessage title="Something went wrong" text="Reload the page to try again." />;
    }
    return this.props.children;
  }
}
