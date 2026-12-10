import React from "react";
import {createRoot} from "react-dom/client";
import "@fontsource/bricolage-grotesque/latin-600.css";
import "@fontsource/bricolage-grotesque/latin-700.css";
import "@fontsource/ibm-plex-sans/latin-400.css";
import "@fontsource/ibm-plex-sans/latin-500.css";
import "@fontsource/ibm-plex-sans/latin-600.css";
import "@fontsource/ibm-plex-mono/latin-400.css";
import App from "./App";
import {api} from "./api";
import {ErrorBoundary} from "./components/ErrorBoundary";
import Launcher from "./views/hub/Launcher";
import "./style.css";
import "./visual.css";
import "./styles.css";

async function mount() {
    let mode: "main" | "hub" = "main";
    try {
        mode = await api.Mode();
    } catch { /* The browser preview can run without Wails. */ }
    createRoot(document.getElementById("root")!).render(
        <React.StrictMode>
            <ErrorBoundary>{mode === "hub" ? <Launcher/> : <App/>}</ErrorBoundary>
        </React.StrictMode>,
    );
}

void mount();
