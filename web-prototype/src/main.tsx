import { createRoot } from "react-dom/client";
import "./index.css";
import { PrototypeSwitcher, useRoute } from "./shared";
import VariantA from "./VariantA";
import VariantB from "./VariantB";
import VariantC from "./VariantC";

// PROTOTYPE: three structurally different shells for catalog / game / shelf, switched by ?variant=A|B|C
// (&screen=catalog|game|shelf &id=<game id>). Static data, read-only. Wipe me.
const names = { A: "Sidebar + cards", B: "Dense list + split view", C: "Visual tiles + bottom sheet" };

function App() {
  const { route, go } = useRoute();
  const View = { A: VariantA, B: VariantB, C: VariantC }[route.variant as "A"] ?? VariantA;
  return (<><View route={route} go={go} /><PrototypeSwitcher variants={names} current={route.variant in names ? route.variant : "A"} onPick={(variant) => go({ variant }, true)} /></>);
}
createRoot(document.getElementById("root")!).render(<App />);
