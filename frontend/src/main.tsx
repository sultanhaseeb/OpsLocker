import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./style.css";
import { apply } from "./theme";

apply();
createRoot(document.getElementById("root")!).render(<App />);
