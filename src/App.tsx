import { Guide } from "./components/Guide";
import { System } from "@wailsio/runtime";
import { DesktopInput, Insight, Workspace } from "./components/Desktop";
import { InputPreview } from "./components/InputPreview";

export function App() {
  const role = new URLSearchParams(window.location.search).get("window");
  if (role === "guide") return <Guide />;
  if (role === "input") {
    if (import.meta.env.DEV && !System.IsDesktop()) return <InputPreview />;
    return <DesktopInput />;
  }
  if (role === "insight") return <Insight />;
  return <Workspace />;
}

export default App;
