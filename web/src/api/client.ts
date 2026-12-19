import { createApiClient } from "./apiClient";
import { createBrowserExclusiveRunner } from "./exclusiveRunner";

/** The one client of the page. Tests build their own with createApiClient. */
export const apiClient = createApiClient({
  fetchFunction: (...fetchArguments) => fetch(...fetchArguments),
  runExclusively: createBrowserExclusiveRunner(),
});
