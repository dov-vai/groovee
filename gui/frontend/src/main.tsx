import { createRoot } from "react-dom/client";
import { IconContext } from "@phosphor-icons/react";
import App from "./App";
import "./style.css";

// Icons size in em so the window zoom scales them with the text around them.
createRoot(document.getElementById("root")!).render(
  <IconContext.Provider value={{ size: "1.15em", weight: "regular" }}>
    <App />
  </IconContext.Provider>,
);
