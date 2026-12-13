import { useState } from "react";
import { InputWindow } from "./InputWindow";
import { recentTexts } from "./recents";

export function InputPreview() {
  const [recent, setRecent] = useState([
    "Please check this function for performance issues.",
    "请检查这个函数是否存在性能问题。",
    "Check the logs for errors.",
    "take something for granted",
  ]);
  const [insight, setInsight] = useState("");
  return (
    <main className="lexo-preview">
      <InputWindow recent={recent}
        generate={async () => [
          "Please check this function for performance issues.",
          "Review this function for potential bottlenecks.",
        ]}
        inspect={setInsight}
        insert={async () => {}}
        close={(draft, output) => setRecent(recentTexts(recent, draft, output))}
      />
      {insight && <aside style={{ position: "fixed", top: 16, right: 16, background: "white", padding: 16 }}>
        {insight}
      </aside>}
    </main>
  );
}
