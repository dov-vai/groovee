import { createRoot } from "react-dom/client";
import { IconContext } from "@phosphor-icons/react";
import MobileApp from "./MobileApp";
import "../style.css";

createRoot(document.getElementById("root")!).render(
  <IconContext.Provider value={{ size: "1.15em", weight: "regular" }}>
    <MobileApp />
  </IconContext.Provider>,
);
