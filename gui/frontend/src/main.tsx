import { createRoot } from "react-dom/client";
import { IconContext } from "@phosphor-icons/react";
import App from "./App";
import "./style.css";

// Every icon inherits the shared .ico sizing/colour (see style.css) from this
// context, so components just drop <FooIcon /> in place.
createRoot(document.getElementById("root")!).render(
  <IconContext.Provider value={{ className: "ico", weight: "regular" }}>
    <App />
  </IconContext.Provider>,
);
